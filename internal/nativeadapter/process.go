//go:build !js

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
	// Root はもっと大きなリポジトリの一部のことがある。Root の外の変更は、
	// 数えることもコミットすることもしない。
	_, err := g.git("diff-index", "--quiet", "--cached", "HEAD", "--", ".")
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		if _, err := g.git("commit", "-m", message, "--", "."); err != nil {
			return "", err
		}
	case err != nil:
		return "", err
	}
	hash, err := g.git("rev-parse", "HEAD")
	return strings.TrimSpace(hash), err
}

// ファイルの名前はどれも Root からの相対パスで扱う。

func (g Git) FilesAt(commitHash string) ([]string, error) {
	output, err := g.git("ls-tree", "-r", "--name-only", commitHash)
	if err != nil {
		return nil, err
	}
	files := []string{}
	for _, line := range strings.Split(output, "\n") {
		if line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}

func (g Git) FileContentAt(commitHash, file string) (string, error) {
	return g.git("show", commitHash+":./"+file)
}

func (g Git) ChangedTextFiles(olderHash, newerHash string) ([]string, error) {
	output, err := g.git("diff", "--numstat", "--no-renames", "--relative", olderHash, newerHash)
	if err != nil {
		return nil, err
	}
	files := []string{}
	for _, line := range strings.Split(output, "\n") {
		parts := strings.SplitN(line, "\t", 3)
		// Binary files are reported as "- -".
		if len(parts) == 3 && !(parts[0] == "-" && parts[1] == "-") {
			files = append(files, parts[2])
		}
	}
	return files, nil
}

func (g Git) Patch(olderHash, newerHash, file string) (string, error) {
	return g.git("diff", "--no-ext-diff", "--relative", olderHash, newerHash, "--", file)
}
