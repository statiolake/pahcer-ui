// Package server serves one workspace's UI and API on a loopback port.
package server

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
	"github.com/statiolake/vscode-pahcer-ui/internal/nativeadapter"
)

// The renderer bundle, built from packages/standalone/src/renderer by
// `npm run standalone:build`. It is committed so `go install` needs no Node.
//
//go:embed assets/app.js
var appJS []byte

const indexHTML = `<!doctype html>
<html lang="ja">
<head>
<meta charset="utf-8">
<meta name="color-scheme" content="light dark">
<title>Pahcer UI</title>
<style>html { background: #fff; } @media (prefers-color-scheme: dark) { html { background: #17181b; } }</style>
</head>
<body><div id="root"></div><script src="/app.js"></script></body>
</html>`

// Server is a running workspace server.
type Server struct {
	// URL is the entry point, including the one-time token that authorizes a client.
	URL  string
	http *http.Server
}

// Close stops the server and drops its connections.
func (s *Server) Close() error { return s.http.Close() }

type handler struct {
	root       string
	token      string
	host       string
	cookie     string
	preference nativeadapter.PreferencesStore
	files      nativeadapter.CaseFiles
	visualizer nativeadapter.Visualizer
	config     nativeadapter.PahcerConfigRepository
	pahcer     nativeadapter.Pahcer
	executions nativeadapter.ExecutionRepository
	tree       application.Tree
	comparison application.Comparison
	run        application.Run
	initialize application.Initialize
	source     application.Source
	diff       application.Diff
}

// Start serves the workspace until Close.
func Start(root string) (*Server, error) {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	host := listener.Addr().String()
	_, port, err := net.SplitHostPort(host)
	if err != nil {
		return nil, err
	}

	h := newHandler(root)
	h.token = hex.EncodeToString(secret)
	h.host = host
	// Cookies ignore the port, so each workspace's server needs its own name.
	h.cookie = "pahcer_ui_token_" + port

	server := &http.Server{Handler: h.routes()}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			log.Printf("workspace server %s: %v", root, err)
		}
	}()
	return &Server{URL: "http://" + host + "/?token=" + h.token, http: server}, nil
}

func newHandler(root string) *handler {
	executions := nativeadapter.ExecutionRepository{Root: root}
	testCases := nativeadapter.TestCaseRepository{Root: root}
	summaries := nativeadapter.TestCaseSummaryQuery{Root: root}
	config := nativeadapter.PahcerConfigRepository{Root: root}
	files := nativeadapter.CaseFiles{Root: root}
	pahcer := nativeadapter.Pahcer{Root: root}
	git := nativeadapter.Git{Root: root}
	preference := nativeadapter.PreferencesStore{Root: root}
	return &handler{
		root:       root,
		preference: preference,
		files:      files,
		visualizer: nativeadapter.Visualizer{Root: root},
		config:     config,
		pahcer:     pahcer,
		executions: executions,
		tree:       application.Tree{Executions: executions, TestCases: testCases, Summaries: summaries, Config: config},
		comparison: application.Comparison{Executions: executions, TestCases: testCases, Summaries: summaries, Configs: nativeadapter.ComparisonConfigRepository{Root: root}, Config: config},
		run:        application.Run{Pahcer: pahcer, Git: git, Setting: preference, Files: files, Executions: executions, TestCases: testCases, Config: config, Running: new(atomic.Bool)},
		initialize: application.Initialize{Tester: nativeadapter.TesterDownloader{Root: root}, GitIgnore: nativeadapter.GitIgnore{Root: root}, Pahcer: pahcer, Config: config, WorkspaceName: filepath.Base(root)},
		source:     application.Source{Executions: executions, Git: git},
		diff:       application.Diff{Executions: executions, Git: git},
	}
}

// api adapts a handler returning a JSON value; every failure reaches the UI the
// same way, as {"error": message}.
func api(fn func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		value, err := fn(r)
		if err != nil {
			status := http.StatusInternalServerError
			var known *httpError
			if errors.As(err, &known) {
				status = known.status
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, value)
	}
}

type httpError struct {
	status  int
	message string
}

func (e *httpError) Error() string { return e.message }

func badRequest(format string, args ...any) error {
	return &httpError{http.StatusBadRequest, fmt.Sprintf(format, args...)}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	content, err := json.Marshal(value)
	if err != nil {
		status, content = http.StatusInternalServerError, []byte(`{"error":"`+strings.ReplaceAll(err.Error(), `"`, `'`)+`"}`)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write(content)
}

func decode[T any](r *http.Request) (T, error) {
	var value T
	err := json.NewDecoder(r.Body).Decode(&value)
	if errors.Is(err, io.EOF) {
		return value, nil
	}
	if err != nil {
		return value, badRequest("リクエストが不正です: %v", err)
	}
	return value, nil
}

func (h *handler) routes() http.Handler {
	mux := h.dataRoutes()
	page := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, indexHTML)
	}
	mux.HandleFunc("GET /{$}", page)
	mux.HandleFunc("GET /executions/", page)
	mux.HandleFunc("GET /comparison/", page)
	mux.HandleFunc("GET /diff/", page)
	mux.HandleFunc("GET /app.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(appJS)
	})
	return h.guard(mux)
}

// dataRoutes はデータを扱う API。画面をどこから届けるかにはよらない。
func (h *handler) dataRoutes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", api(h.status))
	mux.HandleFunc("PATCH /api/preferences", api(h.updatePreferences))
	mux.HandleFunc("POST /api/initialize", api(h.handleInitialize))
	mux.HandleFunc("POST /api/run", api(h.handleRun))
	mux.HandleFunc("GET /api/tree", api(func(*http.Request) (any, error) { return h.tree.Load() }))
	mux.HandleFunc("GET /api/executions/{id}/cases", api(func(r *http.Request) (any, error) {
		return h.tree.LoadCases(r.PathValue("id"), domain.CaseSortOrder(orDefault(r.URL.Query().Get("sort"), "seedAsc")))
	}))
	mux.HandleFunc("POST /api/executions/{id}/comment", h.updateComment)
	mux.HandleFunc("GET /api/seeds", api(func(*http.Request) (any, error) { return h.tree.LoadSeeds() }))
	mux.HandleFunc("GET /api/seeds/{seed}/executions", api(func(r *http.Request) (any, error) {
		seed, err := strconv.Atoi(r.PathValue("seed"))
		if err != nil {
			return nil, badRequest("seed が不正です: %s", r.PathValue("seed"))
		}
		return h.tree.LoadSeedExecutions(seed, domain.SeedRunSortOrder(orDefault(r.URL.Query().Get("sort"), "executionAsc")))
	}))
	mux.HandleFunc("GET /api/comparison", api(func(r *http.Request) (any, error) {
		return h.comparison.Load(executionIDs(r))
	}))
	mux.HandleFunc("POST /api/comparison/view", api(h.comparisonView))
	mux.HandleFunc("POST /api/comparison/config", api(func(r *http.Request) (any, error) {
		config := application.DefaultComparisonConfig()
		if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
			return nil, badRequest("リクエストが不正です: %v", err)
		}
		return map[string]bool{"ok": true}, h.comparison.SaveConfig(config)
	}))
	mux.HandleFunc("GET /api/case-file", api(h.caseFile))
	mux.HandleFunc("GET /api/case-file/raw", h.rawCaseFile)
	mux.HandleFunc("GET /api/source/{id}/prepare", api(func(r *http.Request) (any, error) {
		return h.source.Prepare(r.PathValue("id"))
	}))
	mux.HandleFunc("GET /api/source/{id}/content", api(func(r *http.Request) (any, error) {
		file := r.URL.Query().Get("file")
		content, err := h.source.LoadContent(r.PathValue("id"), file)
		if err != nil {
			return nil, err
		}
		if content == nil {
			return map[string]string{"file": file, "content": ""}, nil
		}
		return map[string]string{"file": file, "content": *content}, nil
	}))
	mux.HandleFunc("GET /api/diff", api(func(r *http.Request) (any, error) { return h.diff.Load(executionIDs(r)) }))
	mux.HandleFunc("GET /api/visualizer/status", api(func(*http.Request) (any, error) {
		name, err := h.visualizer.CachedHTML()
		return map[string]string{"htmlFileName": name}, err
	}))
	mux.HandleFunc("GET /api/visualizer/data", api(h.visualizerData))
	mux.HandleFunc("POST /api/visualizer/download", api(func(r *http.Request) (any, error) {
		body, err := decode[struct {
			URL string `json:"url"`
		}](r)
		if err != nil {
			return nil, err
		}
		name, err := h.visualizer.Download(body.URL)
		return map[string]string{"htmlFileName": name}, err
	}))
	mux.HandleFunc("GET /api/visualizer/frame", h.visualizerFrame)
	mux.HandleFunc("GET /visualizer-resource/{name}", h.visualizerResource)
	return mux
}

// guard admits only requests addressed to our loopback host (no DNS rebinding)
// that carry the token (no other local page). The token arrives once in the
// URL and is exchanged for a cookie. A panic becomes an error response.
func (h *handler) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("panic: %s %s: %v", r.Method, r.URL.Path, recovered)
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("内部エラー: %v", recovered)})
			}
		}()
		if r.Host != h.host {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden"})
			return
		}
		query := r.URL.Query()
		if query.Get("token") == h.token {
			query.Del("token")
			http.SetCookie(w, &http.Cookie{Name: h.cookie, Value: h.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			target := r.URL.Path
			if encoded := query.Encode(); encoded != "" {
				target += "?" + encoded
			}
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, target, http.StatusFound)
			return
		}
		cookie, err := r.Cookie(h.cookie)
		if err != nil || cookie.Value != h.token {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func executionIDs(r *http.Request) []string {
	ids := []string{}
	for _, id := range strings.Split(r.URL.Query().Get("executionIds"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func (h *handler) status(*http.Request) (any, error) {
	status, err := application.CheckStatus(h.pahcer, h.config)
	if err != nil {
		return nil, err
	}
	name, err := h.initialize.DefaultProjectName()
	if err != nil {
		return nil, err
	}
	preferences, err := h.preference.Load()
	if err != nil {
		return nil, err
	}
	undecided := false
	if status == application.StatusReady {
		if undecided, err = h.run.GitIntegrationUndecided(); err != nil {
			return nil, err
		}
	}
	return map[string]any{
		// The UI asks before a run, so the run itself never has to.
		"gitIntegrationUndecided": undecided,
		"status":                  status,
		"defaultProjectName":      name,
		"preferences":             preferences,
		"workspaceRoot":           h.root,
		// Lets the UI hand a browser an authorized link to a page.
		"authToken": h.token,
	}, nil
}

func (h *handler) updatePreferences(r *http.Request) (any, error) {
	patch, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	return h.preference.Update(patch)
}

func (h *handler) handleInitialize(r *http.Request) (any, error) {
	body, err := decode[struct {
		application.InitRequest
		TesterURL              string `json:"testerUrl"`
		UseDetectedInteractive bool   `json:"useDetectedInteractive"`
	}](r)
	if err != nil {
		return nil, err
	}
	if body.ProblemName == "" {
		body.ProblemName = filepath.Base(h.root)
	}
	err = h.initialize.Handle(application.InitializeRequest{
		InitRequest:        body.InitRequest,
		TesterURL:          body.TesterURL,
		ConfirmUseDetected: func(bool, bool) (bool, error) { return body.UseDetectedInteractive, nil },
	})
	return map[string]bool{"ok": true}, err
}

func (h *handler) handleRun(r *http.Request) (any, error) {
	body, err := decode[struct {
		StartSeed        *int `json:"startSeed"`
		EndSeed          *int `json:"endSeed"`
		FreezeBestScores bool `json:"freezeBestScores"`
	}](r)
	if err != nil {
		return nil, err
	}
	return h.run.Handle(application.RunRequest{
		StartSeed:        body.StartSeed,
		EndSeed:          body.EndSeed,
		FreezeBestScores: body.FreezeBestScores,
		ConfirmGitIntegration: func() (bool, error) {
			return false, &httpError{http.StatusConflict, "Git 連携を使うかどうかを先に設定してください"}
		},
	})
}

func (h *handler) updateComment(w http.ResponseWriter, r *http.Request) {
	body, err := decode[struct {
		Comment string `json:"comment"`
	}](r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ok, err := application.UpdateComment(h.executions, r.PathValue("id"), body.Comment)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "実行結果が見つかりません: " + r.PathValue("id")})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *handler) comparisonView(r *http.Request) (any, error) {
	body, err := decode[struct {
		ExecutionIDs []string                          `json:"executionIds"`
		Options      application.ComparisonViewOptions `json:"options"`
	}](r)
	if err != nil {
		return nil, err
	}
	data, err := h.comparison.Load(body.ExecutionIDs)
	if err != nil || data == nil {
		return nil, err
	}
	return application.BuildComparisonView(*data, body.Options), nil
}

// caseFileTarget はリクエストが指すケースのファイルを読み取る。
func caseFileTarget(r *http.Request) (kind application.CaseFileKind, executionID string, seed int, err error) {
	query := r.URL.Query()
	if seed, err = strconv.Atoi(query.Get("seed")); err != nil {
		return "", "", 0, badRequest("seed が不正です: %s", query.Get("seed"))
	}
	kind = application.CaseFileKind(orDefault(query.Get("kind"), string(application.CaseFileInput)))
	executionID = query.Get("executionId")
	switch kind {
	case application.CaseFileInput:
	case application.CaseFileOutput, application.CaseFileError:
		if executionID == "" {
			return "", "", 0, badRequest("ファイルを特定できませんでした")
		}
	default:
		return "", "", 0, badRequest("kind が不正です: %s", kind)
	}
	return kind, executionID, seed, nil
}

// caseFile は画面に出す抜粋を返す。全体は rawCaseFile が送る。
func (h *handler) caseFile(r *http.Request) (any, error) {
	kind, executionID, seed, err := caseFileTarget(r)
	if err != nil {
		return nil, err
	}
	excerpt, err := h.files.ReadExcerpt(kind, executionID, seed)
	if err != nil {
		return nil, err
	}
	return struct {
		Path string `json:"path"`
		domain.Excerpt
	}{h.files.Path(kind, executionID, seed), excerpt}, nil
}

// rawCaseFile はファイル全体を、メモリに載せずにそのまま流す。
func (h *handler) rawCaseFile(w http.ResponseWriter, r *http.Request) {
	kind, executionID, seed, err := caseFileTarget(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, h.files.Path(kind, executionID, seed))
}

func (h *handler) visualizerData(r *http.Request) (any, error) {
	query := r.URL.Query()
	seed, err := strconv.Atoi(query.Get("seed"))
	executionID := query.Get("executionId")
	if err != nil || seed < 0 || executionID == "" {
		return nil, badRequest("seed と executionId が必要です")
	}
	data, err := application.LoadVisualizerCase(h.files, h.executions, seed, executionID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"seed": seed, "executionId": executionID, "input": data.Input, "output": data.Output}, nil
}

func (h *handler) visualizerFrame(w http.ResponseWriter, r *http.Request) {
	fail := func(status int, err error) { writeJSON(w, status, map[string]string{"error": err.Error()}) }
	query := r.URL.Query()
	seed, err := strconv.Atoi(query.Get("seed"))
	if err != nil {
		fail(http.StatusBadRequest, badRequest("seed が不正です: %s", query.Get("seed")))
		return
	}
	name := query.Get("htmlFileName")
	if name == "" {
		if name, err = h.visualizer.CachedHTML(); err != nil {
			fail(http.StatusInternalServerError, err)
			return
		}
	}
	if name == "" {
		fail(http.StatusNotFound, errors.New("ビジュアライザ HTML がありません"))
		return
	}
	data, err := application.LoadVisualizerCase(h.files, h.executions, seed, query.Get("executionId"))
	if err != nil {
		fail(http.StatusInternalServerError, err)
		return
	}
	preferences, err := h.preference.Load()
	if err != nil {
		fail(http.StatusInternalServerError, err)
		return
	}
	html, err := h.visualizer.ReadHTML(name)
	if err != nil {
		fail(http.StatusInternalServerError, err)
		return
	}
	page, err := buildVisualizerPage(html, seed, data, preferences.VisualizerZoomLevel)
	if err != nil {
		fail(http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, page)
}

func (h *handler) visualizerResource(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	content, err := h.visualizer.ReadResource(name)
	if errors.Is(err, fs.ErrNotExist) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Not found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", resourceContentType(name))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(content)
}

// resourceContentType is explicit for what browsers are strict about: modules
// and WebAssembly fail to load under the wrong type.
func resourceContentType(name string) string {
	extension := strings.ToLower(filepath.Ext(name))
	switch extension {
	case ".wasm":
		return "application/wasm"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	}
	if contentType := mime.TypeByExtension(extension); contentType != "" {
		return contentType
	}
	return "application/octet-stream"
}
