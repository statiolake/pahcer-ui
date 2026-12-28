package server

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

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
}

type attachedContest struct {
	routes http.Handler
	live   *live
}

// Attach は、画面と同じ API を in と out の JSON の行でやり取りする。ポートを
// 開かないので、別のマシンやコンテナの中でも、親が標準入出力をつなぐだけで
// 使える。in が閉じると、走っている実行を止めてから返る。
func Attach(folder string, in io.Reader, out io.Writer) error {
	folder, err := filepath.Abs(folder)
	if err != nil {
		return err
	}
	if info, err := os.Stat(folder); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s はフォルダではありません", folder)
	}
	a := &attachment{folder: folder, out: json.NewEncoder(out), contests: map[string]*attachedContest{}}
	a.out.SetEscapeHTML(false)
	a.write(attachMessage{Type: "attached", Protocol: AttachProtocol})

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
	a.mutex.Lock()
	contests := a.contests
	a.contests = nil
	a.mutex.Unlock()
	for _, contest := range contests {
		contest.live.finish()
	}
	answering.Wait()
	return nil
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
	if request.Method == http.MethodGet && request.Path == "/contests" {
		api(func(*http.Request) (any, error) { return a.list() })(w, r)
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
	if a.contests == nil {
		return nil, errors.New("終了しています")
	}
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
	return contest, nil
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
