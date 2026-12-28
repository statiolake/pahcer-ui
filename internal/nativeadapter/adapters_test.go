package nativeadapter

import (
	"archive/zip"
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
	"github.com/statiolake/vscode-pahcer-ui/internal/domain"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConfigTemporaryCopyKeepsOtherSettings(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pahcer_config.toml"), "problem_name = \"p\"\nobjective = \"Min\"\nstart_seed = 0\nend_seed = 10\nthreads = 3\n")
	repository := PahcerConfigRepository{Root: root}
	config, err := repository.FindNormal()
	if err != nil || config == nil || config.Objective != domain.ObjectiveMin || config.EndSeed != 10 {
		t.Fatalf("config = %+v, %v", config, err)
	}
	start := 2
	narrowed, err := config.WithSeedRange(&start, nil)
	if err != nil {
		t.Fatal(err)
	}
	file, err := repository.SaveTemporary(narrowed)
	if err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(file)
	if !strings.Contains(string(content), "start_seed = 2") || !strings.Contains(string(content), "threads = 3") {
		t.Errorf("content = %s", content)
	}
	if err := repository.DeleteTemporary(); err != nil {
		t.Fatal(err)
	}
	if err := repository.DeleteTemporary(); err != nil {
		t.Errorf("second delete: %v", err)
	}
}

func TestBrokenConfigIsAnError(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pahcer_config.toml"), "nothing useful")
	if _, err := (PahcerConfigRepository{Root: root}).FindNormal(); err == nil {
		t.Error("broken config accepted")
	}
}

func TestCaseFilesArchiveAndRemove(t *testing.T) {
	root := t.TempDir()
	files := CaseFiles{Root: root}
	writeFile(t, filepath.Join(root, "tools/out/0001.txt"), "out")
	writeFile(t, filepath.Join(root, "tools/err/0001.txt"), "err")
	if err := files.ArchiveOutputs("e"); err != nil {
		t.Fatal(err)
	}
	if got, err := files.ReadArchived(application.CaseFileError, "e", 1); got != "err" || err != nil {
		t.Errorf("archived = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(root, "tools/out/0001.txt")); !os.IsNotExist(err) {
		t.Errorf("outputs remain: %v", err)
	}
	if got, err := files.ReadArchived(application.CaseFileOutput, "e", 9); got != "" || err != nil {
		t.Errorf("missing = %q, %v", got, err)
	}
}

func TestArchiveNeverOverwrites(t *testing.T) {
	root := t.TempDir()
	files := CaseFiles{Root: root}
	writeFile(t, filepath.Join(root, "tools/out/0001.txt"), "new")
	writeFile(t, filepath.Join(resultDir(root, "e"), "out/0000.txt"), "old")
	if err := files.ArchiveOutputs("e"); err == nil {
		t.Fatal("overwrote an archive")
	}
	if got, _ := os.ReadFile(filepath.Join(root, "tools/out/0001.txt")); string(got) != "new" {
		t.Errorf("output lost: %q", got)
	}
	if got, _ := files.ReadArchived(application.CaseFileOutput, "e", 0); got != "old" {
		t.Errorf("archive changed: %q", got)
	}
}

func TestArchiveFollowsLinkedOutputDirectory(t *testing.T) {
	root, elsewhere := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(elsewhere, "0001.txt"), "out")
	if err := os.MkdirAll(filepath.Join(root, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(root, "tools/out")); err != nil {
		t.Skip(err)
	}
	files := CaseFiles{Root: root}
	if err := files.ArchiveOutputs("e"); err != nil {
		t.Fatal(err)
	}
	if got, _ := files.ReadArchived(application.CaseFileOutput, "e", 1); got != "out" {
		t.Errorf("archived = %q", got)
	}
	if info, err := os.Lstat(filepath.Join(root, "tools/out")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("link replaced: %v, %v", info, err)
	}
}

// 抜粋は、全体を読んだときと同じ変数を返し、大きなファイルでも一定量しか読まない。
func TestCopyEntryCopiesDirectories(t *testing.T) {
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "to")
	writeFile(t, filepath.Join(from, "a.txt"), "a")
	writeFile(t, filepath.Join(from, "sub", "b.txt"), "b")
	if err := copyEntry(from, to, true); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(to, "sub", "b.txt")); string(content) != "b" || err != nil {
		t.Errorf("content = %q, %v", content, err)
	}
}

func TestReadExcerpt(t *testing.T) {
	files := CaseFiles{Root: t.TempDir()}
	path := files.Path(application.CaseFileError, "e", 1)
	read := func() domain.Excerpt {
		t.Helper()
		e, err := files.ReadExcerpt(application.CaseFileError, "e", 1)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	if e := read(); e != (domain.Excerpt{}) {
		t.Errorf("missing = %+v", e)
	}
	limit := 2 * domain.ExcerptSideBytes
	exact := strings.Repeat("x", limit)
	writeFile(t, path, exact)
	if e := read(); e.Head != exact || e.Tail != "" || e.OmittedBytes != 0 {
		t.Errorf("exact limit is cut: %d %d %d", len(e.Head), len(e.Tail), e.OmittedBytes)
	}
	writeFile(t, path, "$first = 1\n"+strings.Repeat("noise\n", limit)+"$last = 2\n")
	e := read()
	if len(e.Head) != domain.ExcerptSideBytes || len(e.Tail) != domain.ExcerptSideBytes || e.OmittedBytes == 0 {
		t.Errorf("large: %d %d %d", len(e.Head), len(e.Tail), e.OmittedBytes)
	}
	if got := domain.ParseStderrVariables(e); got["first"] != 1 || got["last"] != 2 {
		t.Errorf("variables = %v", got)
	}
}

func TestTestCaseAnalysisRoundTripAndLegacy(t *testing.T) {
	root := t.TempDir()
	writeFile(t, resultPath(root, "e"), `{"start_time":"2026-01-01 00:00:00","comment":"","tag_name":null,"cases":[
		{"seed":1,"score":5,"execution_time":1,"error_message":""},{"seed":2,"score":6,"execution_time":1,"error_message":""}]}`)
	writeFile(t, filepath.Join(resultDir(root, "e"), "meta.json"), `{"commitHash":"old","analysis":{"2":{"firstInputLine":"legacy"}}}`)
	repository := TestCaseRepository{Root: root}
	if err := repository.Upsert(domain.TestCase{ExecutionID: "e", Seed: 1, FirstInputLine: "new", StderrVars: map[string]float64{"x": 1}}); err != nil {
		t.Fatal(err)
	}
	cases, err := repository.FindByExecutionID("e")
	if err != nil {
		t.Fatal(err)
	}
	if cases[0].FirstInputLine != "new" || cases[0].StderrVars["x"] != 1 || cases[1].FirstInputLine != "legacy" {
		t.Errorf("cases = %+v", cases)
	}
	execution, err := ExecutionRepository{Root: root}.FindByID("e")
	if err != nil || execution.CommitHash != "old" {
		t.Errorf("execution = %+v, %v", execution, err)
	}
	if found, err := repository.FindByID("e", 3); found != nil || err != nil {
		t.Errorf("missing = %+v, %v", found, err)
	}
}

func TestBrokenLegacyMetadataHidesOnlyItself(t *testing.T) {
	root := t.TempDir()
	writeFile(t, resultPath(root, "e"), `{"start_time":"2026-01-01 00:00:00","comment":"","tag_name":null,"cases":[
		{"seed":1,"score":5,"execution_time":1,"error_message":""}]}`)
	for content, commitHash := range map[string]string{
		`{"commitHash":"old","anal`:            "",
		`{"commitHash":"old","analysis":[1]}`:  "old",
		`{"commitHash":"old","analysis":null}`: "old",
	} {
		writeFile(t, filepath.Join(resultDir(root, "e"), "meta.json"), content)
		execution, err := ExecutionRepository{Root: root}.FindByID("e")
		if err != nil || execution.CommitHash != commitHash {
			t.Errorf("%s: execution = %+v, %v", content, execution, err)
		}
		if cases, err := (TestCaseRepository{Root: root}).FindByExecutionID("e"); err != nil || len(cases) != 1 {
			t.Errorf("%s: cases = %+v, %v", content, cases, err)
		}
	}
}

func TestUpsertKeepsNumbersAsWritten(t *testing.T) {
	root := t.TempDir()
	writeFile(t, resultPath(root, "e"), `{"start_time":"2026-01-01 00:00:00","comment":"","total_score":12345678901234567891,"cases":[]}`)
	if err := (ExecutionRepository{Root: root}).Upsert(domain.Execution{ID: "e", Comment: "c"}); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(resultPath(root, "e"))
	if err != nil || !strings.Contains(string(content), "12345678901234567891") || !strings.Contains(string(content), `"comment": "c"`) {
		t.Errorf("content = %s, %v", content, err)
	}
}

func newRepository(t *testing.T) Git {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	g := Git{Root: t.TempDir()}
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "test@example.com"}, {"config", "user.name", "test"}} {
		if _, err := g.git(args...); err != nil {
			t.Fatal(err)
		}
	}
	return g
}

func TestCommitAllMakesTheFirstCommit(t *testing.T) {
	g := newRepository(t)
	if _, err := g.CommitAll("empty"); err == nil {
		t.Error("a repository without commits or files has no hash to return")
	}
	writeFile(t, filepath.Join(g.Root, "main.rs"), "one\n")
	hash, err := g.CommitAll("first")
	if err != nil || len(hash) < 40 {
		t.Errorf("hash = %q, %v", hash, err)
	}
}

func TestGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	g := Git{Root: root}
	if ok, _ := g.IsRepository(); ok {
		// The temp dir may sit inside a repository on unusual setups.
		t.Skip("temp dir is inside a repository")
	}
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "test@example.com"}, {"config", "user.name", "test"}} {
		if _, err := g.git(args...); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(root, "main.rs"), "one\n")
	writeFile(t, filepath.Join(root, "tools/x.rs"), "x\n")
	writeFile(t, filepath.Join(root, "data.txt"), "x\n")
	if _, err := g.git("add", "."); err != nil {
		t.Fatal(err)
	}
	if _, err := g.git("commit", "-qm", "init"); err != nil {
		t.Fatal(err)
	}
	first, err := g.CommitAll("nothing new")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "main.rs"), "two\n")
	second, err := g.CommitAll("change")
	if err != nil || second == first {
		t.Fatalf("second = %s, %v", second, err)
	}
	files, err := g.FilesAt(first)
	if err != nil || len(files) != 3 {
		t.Errorf("files = %v, %v", files, err)
	}
	if content, err := g.FileContentAt(first, "main.rs"); content != "one\n" || err != nil {
		t.Errorf("content = %q, %v", content, err)
	}
	changed, err := g.ChangedTextFiles(first, second)
	if err != nil || len(changed) != 1 || changed[0] != "main.rs" {
		t.Errorf("changed = %v, %v", changed, err)
	}
	if patch, err := g.Patch(first, second, "main.rs"); err != nil || !strings.Contains(patch, "+two") {
		t.Errorf("patch = %q, %v", patch, err)
	}
}

// コンテストのフォルダは、もっと大きなリポジトリの一部でもよい。
func TestGitBelowTheRepositoryRoot(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repository := t.TempDir()
	outer, g := Git{Root: repository}, Git{Root: filepath.Join(repository, "ahc001")}
	writeFile(t, filepath.Join(repository, "ahc001/src/main.rs"), "one\n")
	writeFile(t, filepath.Join(repository, "other/main.rs"), "one\n")
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "test@example.com"}, {"config", "user.name", "test"}, {"add", "."}, {"commit", "-qm", "init"}} {
		if _, err := outer.git(args...); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(repository, "other/main.rs"), "two\n")
	if _, err := outer.git("add", "other"); err != nil {
		t.Fatal(err)
	}
	first, err := g.CommitAll("nothing new here")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repository, "ahc001/src/main.rs"), "two\n")
	second, err := g.CommitAll("change")
	if err != nil || second == first {
		t.Fatalf("second = %s, %v", second, err)
	}
	changed, err := g.ChangedTextFiles(first, second)
	if err != nil || len(changed) != 1 || changed[0] != "src/main.rs" {
		t.Errorf("外の変更はコミットに入らない: %v, %v", changed, err)
	}
	if content, err := g.FileContentAt(second, "src/main.rs"); content != "two\n" || err != nil {
		t.Errorf("content = %q, %v", content, err)
	}
	if patch, err := g.Patch(first, second, "src/main.rs"); err != nil || !strings.Contains(patch, "+two") {
		t.Errorf("patch = %q, %v", patch, err)
	}
	if staged, err := outer.git("diff", "--cached", "--name-only"); err != nil || strings.TrimSpace(staged) != "other/main.rs" {
		t.Errorf("外で用意した変更はそのまま残る: %q, %v", staged, err)
	}
}

func TestPahcerRunFailureIncludesStderr(t *testing.T) {
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "pahcer"), "#!/bin/sh\necho broken >&2\nexit 3\n")
	if err := os.Chmod(filepath.Join(bin, "pahcer"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	err := Pahcer{Root: t.TempDir()}.Run("", false)
	if err == nil || !strings.Contains(err.Error(), "broken") {
		t.Errorf("err = %v", err)
	}
	if _, err := (Pahcer{Root: t.TempDir()}).IsInstalled(); err == nil {
		t.Error("a failing pahcer should be an error, not 'not installed'")
	}
	t.Setenv("PATH", t.TempDir())
	if installed, err := (Pahcer{Root: t.TempDir()}).IsInstalled(); installed || err != nil {
		t.Errorf("installed = %v, %v", installed, err)
	}
}

func TestGitIgnoreAddsOnce(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".gitignore"), "a")
	ignore := GitIgnore{Root: root}
	for range 2 {
		if err := ignore.AddEntry("tools/target"); err != nil {
			t.Fatal(err)
		}
	}
	content, _ := os.ReadFile(filepath.Join(root, ".gitignore"))
	if string(content) != "a\ntools/target\n" {
		t.Errorf("content = %q", content)
	}
}

func TestTesterDownload(t *testing.T) {
	archive := func(names ...string) []byte {
		var buffer bytes.Buffer
		w := zip.NewWriter(&buffer)
		for _, name := range names {
			f, err := w.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			f.Write([]byte("x"))
		}
		w.Close()
		return buffer.Bytes()
	}
	serve := func(content []byte) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(content) }))
		t.Cleanup(s.Close)
		return s
	}

	root := t.TempDir()
	interactive, err := TesterDownloader{Root: root}.Download(serve(archive("tools/src/bin/tester.rs")).URL)
	if err != nil || !interactive {
		t.Errorf("interactive = %v, %v", interactive, err)
	}
	interactive, err = TesterDownloader{Root: t.TempDir()}.Download(serve(archive("tools/src/bin/gen.rs")).URL)
	if err != nil || interactive {
		t.Errorf("batch = %v, %v", interactive, err)
	}
	if _, err := (TesterDownloader{Root: t.TempDir()}).Download(serve(archive("../evil")).URL); err == nil {
		t.Error("zip slip accepted")
	}
	if _, err := (TesterDownloader{Root: t.TempDir()}).Download(serve(archive(`..\evil`)).URL); err == nil {
		t.Error("Windows zip slip accepted")
	}
}

func TestVisualizerDownload(t *testing.T) {
	requests := map[string]int{}
	files := map[string]string{
		"/x/vis.html":    `<script type="module">import init from "./vis.js"</script><link href="./style.css"><img src="https://other.example/a.png"><script src="./missing.js"></script><img src="./forbidden.png">`,
		"/x/vis.js":      `import a from "./dep.js"`,
		"/x/dep.js":      `// leaf`,
		"/x/vis_bg.wasm": "wasm",
		"/x/style.css":   "css",
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests[r.URL.Path]++
		content, ok := files[r.URL.Path]
		if r.URL.Path == "/x/forbidden.png" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(content))
	}))
	defer s.Close()

	v := Visualizer{Root: t.TempDir()}
	if name, err := v.CachedHTML(); name != "" || err != nil {
		t.Errorf("empty cache = %q, %v", name, err)
	}
	name, err := v.Download(s.URL + "/x/vis.html?lang=ja")
	if err != nil || name != "vis.html" {
		t.Fatalf("name = %q, %v", name, err)
	}
	for _, file := range []string{"vis.html", "vis.js", "dep.js", "vis_bg.wasm", "style.css"} {
		if _, err := v.ReadResource(file); err != nil {
			t.Errorf("%s: %v", file, err)
		}
	}
	if _, err := v.ReadResource("../vis.html"); err == nil {
		t.Error("traversal accepted")
	}
	if cached, _ := v.CachedHTML(); cached != "vis.html" {
		t.Errorf("cached = %q", cached)
	}
}

func TestVisualizerFailedDownloadCachesNothing(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".html") {
			w.Write([]byte(`<script src="./vis.js"></script>`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer s.Close()
	v := Visualizer{Root: t.TempDir()}
	if _, err := v.Download(s.URL + "/vis.html"); err == nil {
		t.Fatal("server failure accepted")
	}
	if cached, _ := v.CachedHTML(); cached != "" {
		t.Errorf("cached = %q", cached)
	}
}

func TestPreferencesStore(t *testing.T) {
	root := t.TempDir()
	store := PreferencesStore{Root: root}
	if got, err := store.Get(); got != nil || err != nil {
		t.Errorf("undecided = %v, %v", got, err)
	}
	if err := store.Set(true); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Get(); got == nil || !*got {
		t.Errorf("got = %v", got)
	}
	writeFile(t, store.path(), "{broken")
	if _, err := store.Load(); err == nil {
		t.Error("broken preferences accepted")
	}
}
