//go:build !js

package nativeadapter

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
)

func TestLargeArchivesStayOutOfGit(t *testing.T) {
	g := newRepository(t)
	files := CaseFiles{Root: g.Root}
	for _, id := range []string{"small", "large"} {
		for _, kind := range []application.CaseFileKind{application.CaseFileOutput, application.CaseFileError} {
			for seed := range 2 {
				writeFile(t, files.Path(kind, id, seed), "x")
			}
		}
	}
	// 中身のない (スパースな) ファイルなので、ディスクは使わない。
	for seed := range 2 {
		if err := os.Truncate(files.Path(application.CaseFileError, "large", seed), 60<<20); err != nil {
			t.Fatal(err)
		}
	}
	if large, err := files.KeepLargeArchivesOutOfGit("small"); err != nil || large.IgnoreFile != "" {
		t.Errorf("small = %+v, %v", large, err)
	}
	large, err := files.KeepLargeArchivesOutOfGit("large")
	if err != nil || large.Bytes != 120<<20 || large.IgnoreFile == "" {
		t.Errorf("large = %+v, %v", large, err)
	}
	hash, err := g.CommitAll("results")
	if err != nil {
		t.Fatal(err)
	}
	committed, err := g.FilesAt(hash)
	if err != nil {
		t.Fatal(err)
	}
	isError := func(f string) bool { return strings.Contains(f, "result_large/err/") }
	if slices.ContainsFunc(committed, isError) || len(committed) != 7 {
		t.Errorf("committed = %v", committed)
	}
	if err := os.Remove(large.IgnoreFile); err != nil {
		t.Fatal(err)
	}
	if status, err := g.git("status", "--porcelain", "-uall"); err != nil || strings.Count(status, "result_large/err/") != 2 {
		t.Errorf("ファイルを消せば含められる: %q, %v", status, err)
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

type enabledGit struct{}

func (enabledGit) Get() (*bool, error) { enabled := true; return &enabled, nil }
func (enabledGit) Set(bool) error      { return nil }

func TestRunSaysWhatItKeepsOutOfGit(t *testing.T) {
	g := newRepository(t)
	run, pahcer := newRun(t)
	pahcer.root = g.Root
	run.Git, run.Setting, run.Files, run.Lock = g, enabledGit{}, CaseFiles{Root: g.Root}, RunLock{Root: g.Root}
	run.Executions, run.TestCases, run.Config = ExecutionRepository{Root: g.Root}, TestCaseRepository{Root: g.Root}, PahcerConfigRepository{Root: g.Root}
	writeFile(t, filepath.Join(g.Root, "pahcer_config.toml"), "problem_name = \"p\"\nobjective = \"Max\"\nstart_seed = 0\nend_seed = 1\n")
	pahcer.run = func() error {
		pahcer.writeOutputs("A", 0)
		pahcer.writeResult(time.Now(), 0)
		return os.Truncate(pahcer.outputs(0)[1], gitArchiveBytes+1)
	}
	result, err := run.Handle(application.RunRequest{})
	if err != nil || !slices.ContainsFunc(result.Messages, func(m string) bool { return strings.Contains(m, ".gitignore を消してください") }) {
		t.Fatalf("%v, %v", result, err)
	}
	committed, err := g.FilesAt("HEAD")
	if err != nil {
		t.Fatal(err)
	}
	has := func(part string) bool {
		return slices.ContainsFunc(committed, func(f string) bool { return strings.Contains(f, part) })
	}
	if !has("/out/0000.txt") || !has("pahcer/json/") || has("/err/") || has("lock") {
		t.Errorf("committed = %v", committed)
	}
}
