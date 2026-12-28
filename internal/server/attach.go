package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/nativeadapter"
)

// AttachProtocol は Attach の取り決めの版。
const AttachProtocol = 1

// attachRequest は 1 行に 1 つ届く。Root はコンテストのフォルダで、開いている
// フォルダからの相対パス ("." はそのもの)。
type attachRequest struct {
	ID     int             `json:"id"`
	Root   string          `json:"root"`
	Method string          `json:"method"`
	Path   string          `json:"path"`
	Body   json.RawMessage `json:"body"`
}

type attachMessage struct {
	Type     string `json:"type"`
	Protocol int    `json:"protocol,omitempty"`
	ID       int    `json:"id,omitempty"`
	Status   int    `json:"status,omitempty"`
	Body     any    `json:"body,omitempty"`
	Root     string `json:"root,omitempty"`
	Name     string `json:"name,omitempty"`
	Data     any    `json:"data,omitempty"`
}

// attachment は、1 つのフォルダとその下のコンテストを、親のプロセスに見せる。
type attachment struct {
	folder string

	writing sync.Mutex
	out     *json.Encoder

	mutex    sync.Mutex
	contests map[string]*attachedContest
	closed   chan struct{}
}

type attachedContest struct {
	routes http.Handler
	live   *live
}

// Attach は、画面と同じ API を in と out の JSON の行でやり取りする。ポートを
// 開かないので、別のマシンやコンテナの中でも、親が標準入出力をつなぐだけで
// 使える。in が閉じても、走っている実行は終わるまで続け、それから返る。画面を閉じた
// だけで長い実行を失わないため。stop が閉じると、実行も止める。
func Attach(folder string, in io.Reader, out io.Writer, stop <-chan struct{}) error {
	folder, err := filepath.Abs(folder)
	if err != nil {
		return err
	}
	if info, err := os.Stat(folder); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s はフォルダではありません", folder)
	}
	a := &attachment{folder: folder, out: json.NewEncoder(out), contests: map[string]*attachedContest{}, closed: make(chan struct{})}
	a.out.SetEscapeHTML(false)
	a.write(attachMessage{Type: "attached", Protocol: AttachProtocol})
	go func() {
		<-stop
		a.stopRuns()
	}()

	var answering sync.WaitGroup
	reader := bufio.NewReader(in)
	for {
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			// 時間のかかる要求の間も、ほかの要求に答える。
			answering.Go(func() { a.answer(line) })
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
	}
	close(a.closed)
	a.mutex.Lock()
	contests := slices.Collect(maps.Values(a.contests))
	a.mutex.Unlock()
	for _, contest := range contests {
		contest.live.wait()
	}
	answering.Wait()
	return nil
}

func (a *attachment) stopRuns() {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	for _, contest := range a.contests {
		contest.live.requestStop()
	}
}

func (a *attachment) write(message attachMessage) {
	a.writing.Lock()
	defer a.writing.Unlock()
	if err := a.out.Encode(message); err != nil {
		log.Printf("attach: %v", err)
	}
}

func (a *attachment) answer(line []byte) {
	var request attachRequest
	if err := json.Unmarshal(line, &request); err != nil {
		log.Printf("attach: 読めない要求です: %v", err)
		return
	}
	response := &recordedResponse{header: http.Header{}, status: http.StatusOK}
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic: %s %s: %v", request.Method, request.Path, recovered)
				response.status = http.StatusInternalServerError
				response.body.Reset()
				json.NewEncoder(&response.body).Encode(map[string]string{"error": fmt.Sprintf("内部エラー: %v", recovered)})
			}
		}()
		a.serve(response, request)
	}()
	message := attachMessage{Type: "response", ID: request.ID, Status: response.status}
	if strings.HasPrefix(response.header.Get("Content-Type"), "application/json") || response.status == http.StatusInternalServerError {
		message.Body = json.RawMessage(response.body.Bytes())
	} else {
		message.Body = response.body.String()
	}
	a.write(message)
}

func (a *attachment) serve(w http.ResponseWriter, request attachRequest) {
	r, err := http.NewRequest(request.Method, request.Path, bytes.NewReader(request.Body))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	switch request.Method + " " + request.Path {
	case "GET /contests":
		api(func(*http.Request) (any, error) { return a.list() })(w, r)
		return
	case "POST /contests":
		// 初期化する前のフォルダを用意する。
		api(func(*http.Request) (any, error) {
			if !filepath.IsLocal(request.Root) {
				return nil, badRequest("開いているフォルダの外です: %s", request.Root)
			}
			return map[string]bool{"ok": true}, os.MkdirAll(filepath.Join(a.folder, request.Root), 0o755)
		})(w, r)
		return
	}
	contest, err := a.contest(request.Root)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	contest.routes.ServeHTTP(w, r)
}

// Contest は、フォルダの中に見つかったコンテスト。
type Contest struct {
	// Root は開いているフォルダからの相対パス。
	Root        string `json:"root"`
	ProblemName string `json:"problemName"`
	// Running は、いま実行しているかどうか。
	Running bool `json:"running"`
}

func (a *attachment) list() (any, error) {
	roots, err := nativeadapter.FindContests(a.folder)
	if err != nil {
		return nil, err
	}
	pahcer := nativeadapter.Pahcer{Root: a.folder}
	installed, err := pahcer.IsInstalled()
	if err != nil {
		return nil, err
	}
	contests := make([]Contest, 0, len(roots))
	for _, root := range roots {
		contest := Contest{Root: root, ProblemName: filepath.Base(filepath.Join(a.folder, root))}
		// 設定が壊れていれば、開いたときにその理由を見せる。一覧は出す。
		if config, err := (nativeadapter.PahcerConfigRepository{Root: filepath.Join(a.folder, root)}).FindNormal(); err == nil && config != nil {
			contest.ProblemName = config.ProblemName
		}
		a.mutex.Lock()
		if opened := a.contests[root]; opened != nil {
			contest.Running = opened.live.current().Running
		}
		a.mutex.Unlock()
		contests = append(contests, contest)
	}
	return map[string]any{"installed": installed, "folder": a.folder, "contests": contests}, nil
}

// contest は、そのフォルダの API を用意する。フォルダの外は開かない。
func (a *attachment) contest(root string) (*attachedContest, error) {
	if !filepath.IsLocal(root) {
		return nil, fmt.Errorf("開いているフォルダの外です: %s", root)
	}
	root = filepath.Clean(root)
	a.mutex.Lock()
	defer a.mutex.Unlock()
	if contest := a.contests[root]; contest != nil {
		return contest, nil
	}
	h := newHandler(filepath.Join(a.folder, root))
	overview := application.Overview{Tree: h.tree}
	running := &live{h: h, overview: overview, notify: func(state LiveState) {
		a.write(attachMessage{Type: "event", Name: "live", Root: root, Data: state})
	}}
	mux := h.dataRoutes()
	running.routes(mux)
	mux.HandleFunc("GET /api/overview", api(func(*http.Request) (any, error) { return overview.Load() }))
	mux.HandleFunc("GET /api/overview/{id}", api(func(r *http.Request) (any, error) {
		detail, err := overview.LoadRun(r.PathValue("id"), orDefault(r.URL.Query().Get("base"), application.RunBasePrevious))
		if err == nil && detail == nil {
			err = &httpError{http.StatusNotFound, "実行結果が見つかりません: " + r.PathValue("id")}
		}
		return detail, err
	}))
	mux.HandleFunc("GET /api/diff/texts", api(func(r *http.Request) (any, error) {
		return h.diff.LoadTexts(executionIDs(r), r.URL.Query().Get("file"))
	}))
	mux.HandleFunc("GET /api/comparison/config", api(func(*http.Request) (any, error) {
		return nativeadapter.ComparisonConfigRepository{Root: h.root}.Find()
	}))
	mux.HandleFunc("POST /api/visualizer/embed", api(func(*http.Request) (any, error) {
		page, err := h.embedVisualizer()
		return map[string]string{"page": page}, err
	}))
	contest := &attachedContest{routes: mux, live: running}
	a.contests[root] = contest
	go a.watch(root, h, running)
	return contest, nil
}

const watchInterval = 2 * time.Second

// watch は、ターミナルから pahcer を直接実行したときなど、ほかから変わったことを
// 知らせる。見るのは結果のフォルダと設定の更新時刻だけなので、実行がいくつ
// あっても、手元でないマシンの上でも軽い。
func (a *attachment) watch(root string, h *handler, running *live) {
	stamp := func() string {
		stamp := ""
		for _, name := range []string{filepath.Join("pahcer", "json"), "pahcer_config.toml"} {
			if info, err := os.Stat(filepath.Join(h.root, name)); err == nil {
				stamp += info.ModTime().String()
			}
			stamp += "\n"
		}
		return stamp
	}
	last := stamp()
	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-a.closed:
			return
		case <-ticker.C:
		}
		if state, err := running.follow(); err != nil {
			log.Printf("attach: %v", err)
		} else if state != nil {
			a.write(attachMessage{Type: "event", Name: "live", Root: root, Data: *state})
		}
		// 自分の実行が終わったことは live が知らせる。
		if running.current().Running {
			continue
		}
		if now := stamp(); now != last {
			last = now
			a.write(attachMessage{Type: "event", Name: "changed", Root: root})
		}
	}
}

// embedVisualizer は枠の中に置くページを作り、.pahcer-ui/visualizer の中での名前を
// 返す。ビジュアライザがまだなければ空を返す。
func (h *handler) embedVisualizer() (string, error) {
	name, err := h.visualizer.CachedHTML()
	if err != nil || name == "" {
		return "", err
	}
	html, err := h.visualizer.ReadHTML(name)
	if err != nil {
		return "", err
	}
	page := injectIntoHead(rewriteResources(html, func(name string) string {
		return "./" + url.PathEscape(name)
	}), "<script>"+embeddedScript+"</script>")
	return nativeadapter.EmbeddedVisualizerName, h.visualizer.WriteEmbedded(page)
}

// recordedResponse は応答を 1 つのメッセージにまとめるために取っておく。
type recordedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recordedResponse) Header() http.Header               { return r.header }
func (r *recordedResponse) WriteHeader(status int)            { r.status = status }
func (r *recordedResponse) Write(content []byte) (int, error) { return r.body.Write(content) }
