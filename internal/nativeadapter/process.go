package nativeadapter

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
)

func runCommand(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// Pahcer runs the pahcer CLI.
type Pahcer struct{ Root string }

// IsInstalled distinguishes "cannot be launched" from pahcer itself failing,
// which is a real problem and an error.
func (p Pahcer) IsInstalled() (bool, error) {
	if _, err := exec.LookPath("pahcer"); err != nil {
		return false, nil
	}
	_, err := runCommand(p.Root, "pahcer", "--version")
	return err == nil, err
}

func (p Pahcer) Run(settingFile string, freezeBestScores bool) error {
	args := []string{"run"}
	if settingFile != "" {
		args = append(args, "--setting-file", settingFile)
	}
	if freezeBestScores {
		args = append(args, "--freeze-best-scores")
	}
	_, err := runCommand(p.Root, "pahcer", args...)
	return err
}

func (p Pahcer) Init(r application.InitRequest) error {
	args := []string{"init", "--problem", r.ProblemName, "--objective", string(r.Objective), "--lang", r.Language}
	if r.IsInteractive {
		args = append(args, "--interactive")
	}
	_, err := runCommand(p.Root, "pahcer", args...)
	return err
}

// maxDiffFiles limits how many files a diff view renders at once.
const maxDiffFiles = 3

// Git runs the git CLI.
type Git struct{ Root string }

func (g Git) git(args ...string) (string, error) { return runCommand(g.Root, "git", args...) }

// IsRepository treats every failure as "no": a missing git binary means Git
// integration is unavailable all the same.
func (g Git) IsRepository() (bool, error) {
	_, err := g.git("rev-parse", "--git-dir")
	return err == nil, nil
}

func (g Git) CommitAll(message string) (string, error) {
	if _, err := g.git("add", "."); err != nil {
		return "", err
	}
	// diff-index answers "there are changes" with exit code 1; other codes fail.
	_, err := g.git("diff-index", "--quiet", "HEAD")
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		if _, err := g.git("commit", "-m", message); err != nil {
			return "", err
		}
	case err != nil:
		return "", err
	}
	hash, err := g.git("rev-parse", "HEAD")
	return strings.TrimSpace(hash), err
}

// isSourceFile excludes tools/, dot-paths, and data files from source listings.
func isSourceFile(file string) bool {
	if strings.HasPrefix(file, "tools/") {
		return false
	}
	for _, part := range strings.Split(file, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	lower := strings.ToLower(file)
	return !strings.HasSuffix(lower, ".txt") && !strings.HasSuffix(lower, ".json") && !strings.HasSuffix(lower, ".html")
}

func (g Git) SourceFilesAt(commitHash string) ([]string, error) {
	output, err := g.git("ls-tree", "-r", "--name-only", commitHash)
	if err != nil {
		return nil, err
	}
	files := []string{}
	for _, line := range strings.Split(output, "\n") {
		file := strings.TrimSpace(line)
		if file != "" && isSourceFile(file) {
			files = append(files, file)
		}
	}
	return files, nil
}

func (g Git) FileContentAt(commitHash, file string) (string, error) {
	return g.git("show", commitHash+":"+file)
}

func (g Git) DiffFiles(olderHash, newerHash string) ([]application.DiffFile, error) {
	output, err := g.git("diff", "--numstat", olderHash, newerHash)
	if err != nil {
		return nil, err
	}
	diffs := []application.DiffFile{}
	for _, line := range strings.Split(output, "\n") {
		parts := strings.SplitN(line, "\t", 3)
		// Binary files are reported as "- -".
		if len(parts) < 3 || (parts[0] == "-" && parts[1] == "-") || !isSourceFile(parts[2]) {
			continue
		}
		if len(diffs) == maxDiffFiles {
			break
		}
		patch, err := g.git("diff", "--no-ext-diff", olderHash, newerHash, "--", parts[2])
		if err != nil {
			return nil, err
		}
		diffs = append(diffs, application.DiffFile{File: parts[2], Patch: patch})
	}
	return diffs, nil
}
