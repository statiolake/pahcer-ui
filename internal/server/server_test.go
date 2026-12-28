package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

const sampleConfig = `[problem]
problem_name = "sample"
objective = "Max"
[test]
start_seed = 0
end_seed = 2
`

const sampleResult = `{"start_time":"2026-01-02T03:04:05+00:00","case_count":2,"comment":"first","tag_name":null,
"cases":[{"seed":0,"score":10,"relative_score":100,"execution_time":0.5,"error_message":""},
{"seed":1,"score":0,"relative_score":0,"execution_time":0.5,"error_message":"WA"}]}`

func write(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sampleWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "pahcer_config.toml", sampleConfig)
	write(t, root, "pahcer/json/result_e1.json", sampleResult)
	write(t, root, "tools/in/0000.txt", "3 4\nbody")
	write(t, root, ".pahcer-ui/results/result_e1/out/0000.txt", "</script>answer")
	write(t, root, ".pahcer-ui/visualizer/vis.html", `<html><head></head><body><script src="./vis.js"></script></body></html>`)
	write(t, root, ".pahcer-ui/visualizer/vis_bg.wasm", "wasm")
	return root
}

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func connect(t *testing.T, root string) *client {
	t.Helper()
	server, err := Start(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &client{t: t, http: &http.Client{Jar: jar}}
	response, err := c.http.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	entry, _ := url.Parse(server.URL)
	c.base = "http://" + entry.Host
	return c
}

func (c *client) request(method, path, body string) (int, string, http.Header) {
	c.t.Helper()
	request, err := http.NewRequest(method, c.base+path, strings.NewReader(body))
	if err != nil {
		c.t.Fatal(err)
	}
	response, err := c.http.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return response.StatusCode, string(content), response.Header
}

func (c *client) ok(method, path, body string, result any) {
	c.t.Helper()
	status, content, _ := c.request(method, path, body)
	if status != http.StatusOK {
		c.t.Fatalf("%s %s: %d %s", method, path, status, content)
	}
	if result != nil {
		if err := json.Unmarshal([]byte(content), result); err != nil {
			c.t.Fatalf("%s %s: %v: %s", method, path, err, content)
		}
	}
}

func TestAccessControl(t *testing.T) {
	server, err := Start(sampleWorkspace(t))
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	entry, _ := url.Parse(server.URL)
	base := "http://" + entry.Host

	response, err := http.Get(base + "/api/tree")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Errorf("no token: %d", response.StatusCode)
	}

	request, _ := http.NewRequest("GET", server.URL, nil)
	request.Host = "evil.example"
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Errorf("foreign host: %d", response.StatusCode)
	}
}

func TestTwoServersKeepSeparateCookies(t *testing.T) {
	jar, _ := cookiejar.New(nil)
	http := &http.Client{Jar: jar}
	first, err := Start(sampleWorkspace(t))
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Start(sampleWorkspace(t))
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	for _, server := range []*Server{first, second} {
		response, err := http.Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
	}
	entry, _ := url.Parse(first.URL)
	response, err := http.Get("http://" + entry.Host + "/api/tree")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Errorf("first server after second login: %d", response.StatusCode)
	}
}

func TestReadAPIs(t *testing.T) {
	c := connect(t, sampleWorkspace(t))

	var tree application.TreeData
	c.ok("GET", "/api/tree", "", &tree)
	if len(tree.Executions) != 1 || tree.BestScores[0] != 10 || tree.Objective != "max" {
		t.Errorf("tree = %+v", tree)
	}

	var cases application.TreeExecutionCases
	c.ok("GET", "/api/executions/e1/cases?sort=seedDesc", "", &cases)
	if cases.Cases[0].TestCase.Seed != 1 || !cases.Cases[1].TestCase.FoundOutput {
		t.Errorf("cases = %+v", cases.Cases)
	}

	var seeds []application.TreeSeedStats
	c.ok("GET", "/api/seeds", "", &seeds)
	if len(seeds) != 2 {
		t.Errorf("seeds = %+v", seeds)
	}

	var runs []application.TreeSeedExecution
	c.ok("GET", "/api/seeds/0/executions?sort=executionAsc", "", &runs)
	if len(runs) != 1 {
		t.Errorf("runs = %+v", runs)
	}

	var file domain.Excerpt
	c.ok("GET", "/api/case-file?kind=input&seed=0", "", &file)
	if file.Head != "3 4\nbody" || file.OmittedBytes != 0 {
		t.Errorf("file = %v", file)
	}
	if status, _, _ := c.request("GET", "/api/case-file?kind=output&seed=0", ""); status != http.StatusBadRequest {
		t.Errorf("output without execution: %d", status)
	}
}

func TestLargeCaseFileIsExcerptedAndServedWhole(t *testing.T) {
	root := sampleWorkspace(t)
	whole := "first\n" + strings.Repeat("<b>noise</b>\n", domain.ExcerptSideBytes/4) + "last\n"
	write(t, root, ".pahcer-ui/results/result_e1/err/0000.txt", whole)
	c := connect(t, root)

	status, content, _ := c.request("GET", "/api/case-file?kind=error&seed=0&executionId=e1", "")
	var file domain.Excerpt
	if err := json.Unmarshal([]byte(content), &file); status != http.StatusOK || err != nil {
		t.Fatalf("%d %v", status, err)
	}
	if !strings.HasPrefix(file.Head, "first\n") || !strings.HasSuffix(file.Tail, "last\n") || len(file.Head)+len(file.Tail)+int(file.OmittedBytes) != len(whole) {
		t.Errorf("excerpt = %d %d %d of %d", len(file.Head), len(file.Tail), file.OmittedBytes, len(whole))
	}

	status, raw, header := c.request("GET", "/api/case-file/raw?kind=error&seed=0&executionId=e1", "")
	if status != http.StatusOK || raw != whole || header.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("raw: %d, %d bytes, %s", status, len(raw), header.Get("Content-Type"))
	}
	if status, _, _ := c.request("GET", "/api/case-file/raw?kind=error&seed=0", ""); status != http.StatusBadRequest {
		t.Errorf("raw without execution: %d", status)
	}
	if status, _, _ := c.request("GET", "/api/case-file/raw?kind=error&seed=1&executionId=e1", ""); status != http.StatusNotFound {
		t.Errorf("missing raw: %d", status)
	}
}

func TestComparisonAPIs(t *testing.T) {
	c := connect(t, sampleWorkspace(t))
	var data application.ComparisonData
	c.ok("GET", "/api/comparison?executionIds=e1", "", &data)
	if data.Config.YAxis != "avg(absScore)" {
		t.Errorf("config = %+v", data.Config)
	}

	var view application.ComparisonView
	c.ok("POST", "/api/comparison/view", `{"executionIds":["e1"],"options":{"featureString":"N","xAxis":"seed","yAxis":"absScore","skipFailed":true,"filter":"","bestRankingInclude":"","bestRankingExclude":""}}`, &view)
	if len(view.Chart.Datasets[0].Data) != 1 || view.Stats[0].TotalScore != 10 {
		t.Errorf("view = %+v", view)
	}

	c.ok("POST", "/api/comparison/config", `{"xAxis":"N"}`, nil)
	c.ok("GET", "/api/comparison?executionIds=e1", "", &data)
	if data.Config.XAxis != "N" || data.Config.ChartType != "line" {
		t.Errorf("saved = %+v", data.Config)
	}
}

func TestComment(t *testing.T) {
	root := sampleWorkspace(t)
	c := connect(t, root)
	c.ok("POST", "/api/executions/e1/comment", `{"comment":"hello"}`, nil)
	content, err := os.ReadFile(filepath.Join(root, "pahcer/json/result_e1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(content, &result); err != nil {
		t.Fatal(err)
	}
	if result["comment"] != "hello" || result["case_count"] != 2.0 {
		t.Errorf("result = %v", result)
	}
	if status, _, _ := c.request("POST", "/api/executions/nope/comment", `{}`); status != http.StatusNotFound {
		t.Errorf("missing: %d", status)
	}
}

func TestPreferences(t *testing.T) {
	c := connect(t, sampleWorkspace(t))
	var updated map[string]any
	c.ok("PATCH", "/api/preferences", `{"groupingMode":"bySeed","visualizerZoomLevel":9}`, &updated)
	if updated["groupingMode"] != "bySeed" || updated["visualizerZoomLevel"] != 3.0 || updated["seedSortOrder"] != "executionAsc" {
		t.Errorf("updated = %v", updated)
	}
}

func TestErrorsAreReported(t *testing.T) {
	root := sampleWorkspace(t)
	c := connect(t, root)
	write(t, root, "pahcer/json/result_broken.json", "{not json")
	var tree application.TreeData
	c.ok("GET", "/api/tree", "", &tree)
	if len(tree.Executions) != 2 || tree.Executions[0].Problem+tree.Executions[1].Problem == "" {
		t.Errorf("tree = %+v", tree.Executions)
	}
	write(t, root, "pahcer_config.toml", "")
	status, content, _ := c.request("GET", "/api/tree", "")
	if status != http.StatusInternalServerError || !strings.Contains(content, "pahcer_config.toml") {
		t.Errorf("%d %s", status, content)
	}
}

func TestVisualizer(t *testing.T) {
	c := connect(t, sampleWorkspace(t))
	var cached map[string]string
	c.ok("GET", "/api/visualizer/status", "", &cached)
	if cached["htmlFileName"] != "vis.html" {
		t.Errorf("status = %v", cached)
	}

	status, page, _ := c.request("GET", "/api/visualizer/frame?seed=0&executionId=e1", "")
	if status != http.StatusOK {
		t.Fatalf("frame: %d %s", status, page)
	}
	if !strings.Contains(page, `src="/visualizer-resource/vis.js"`) {
		t.Errorf("resource not rewritten: %s", page)
	}
	if strings.Contains(page, "</script>answer") || strings.Count(page, "__SEED__") != 0 {
		t.Errorf("case not safely injected")
	}

	status, _, header := c.request("GET", "/visualizer-resource/vis_bg.wasm", "")
	if status != http.StatusOK || header.Get("Content-Type") != "application/wasm" {
		t.Errorf("wasm: %d %s", status, header.Get("Content-Type"))
	}
	if status, _, _ := c.request("GET", "/visualizer-resource/..%2Fconfig.json", ""); status != http.StatusNotFound {
		t.Errorf("traversal: %d", status)
	}
}
