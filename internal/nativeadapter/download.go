package nativeadapter

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// errUnavailable は、サーバーがそのファイルを渡さないと答えたことを表す。
var errUnavailable = errors.New("unavailable")

func fetch(target string) ([]byte, error) {
	response, err := http.Get(target)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return nil, fmt.Errorf("%s: HTTP %d: %w", target, response.StatusCode, errUnavailable)
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", target, response.StatusCode)
	}
	return io.ReadAll(response.Body)
}

// TesterDownloader installs the local tester ZIP into the workspace.
type TesterDownloader struct{ Root string }

func (d TesterDownloader) Download(target string) (bool, error) {
	content, err := fetch(target)
	if err != nil {
		return false, err
	}
	archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return false, err
	}
	for _, file := range archive.File {
		if err := d.extract(file); err != nil {
			return false, err
		}
	}
	// A tester binary's source means an interactive problem.
	_, err = os.Stat(filepath.Join(d.Root, "tools", "src", "bin", "tester.rs"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (d TesterDownloader) extract(file *zip.File) error {
	// WASM では filepath が "/" 区切りしか知らないので、Windows の区切りとドライブは
	// ここで断る。
	if !filepath.IsLocal(file.Name) || strings.ContainsAny(file.Name, `\:`) {
		return fmt.Errorf("unsafe path in tester archive: %s", file.Name)
	}
	destination := filepath.Join(d.Root, file.Name)
	if file.FileInfo().IsDir() {
		return os.MkdirAll(destination, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	source, err := file.Open()
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, file.Mode()|0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Close())
}

// GitIgnore edits the workspace's .gitignore.
type GitIgnore struct{ Root string }

func (g GitIgnore) AddEntry(entry string) error {
	file := filepath.Join(g.Root, ".gitignore")
	content, err := readIfExists(file)
	if err != nil {
		return err
	}
	if strings.Contains(content, entry) {
		return nil
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return os.WriteFile(file, []byte(content+entry+"\n"), 0o644)
}

const visualizerMaxDepth = 3

var (
	htmlDependency = regexp.MustCompile(`<script[^>]+src=["']([^"']+)["']|<link[^>]+href=["']([^"']+)["']|<img[^>]+src=["']([^"']+)["']|from\s+["']([^"']+\.js)["']`)
	jsDependency   = regexp.MustCompile(`from\s+["']([^"']+\.js)["']`)
)

// Visualizer caches a visualizer's page and dependencies under .pahcer-ui.
type Visualizer struct{ Root string }

// EmbeddedVisualizerName は、取得したページをほかの画面の枠の中に置けるように
// 書き換えたもの。相対パスで読むファイルがあるので、取得したものと同じ場所に置く。
// 拡張子が違うので、取得したページとは混ざらない。
const EmbeddedVisualizerName = "pahcer-ui-embedded.htm"

// WriteEmbedded は EmbeddedVisualizerName を、中身が変わるときだけ書く。
func (v Visualizer) WriteEmbedded(html string) error {
	path := filepath.Join(v.Dir(), EmbeddedVisualizerName)
	if existing, err := os.ReadFile(path); err == nil && string(existing) == html {
		return nil
	}
	return os.WriteFile(path, []byte(html), 0o644)
}

// Dir is where the cache lives.
func (v Visualizer) Dir() string { return filepath.Join(v.Root, ".pahcer-ui", "visualizer") }

// CachedHTML returns the cached page's name, or "" if there is none.
func (v Visualizer) CachedHTML() (string, error) {
	entries, err := readDir(v.Dir())
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".html") {
			return entry.Name(), nil
		}
	}
	return "", nil
}

// Download fetches the page and what it references, and returns the page's name.
func (v Visualizer) Download(target string) (string, error) {
	parsed, err := url.Parse(target)
	if err != nil {
		return "", err
	}
	if parsed.Host == "" {
		return "", fmt.Errorf("ビジュアライザの URL が不正です: %s", target)
	}
	parsed.RawQuery, parsed.Fragment = "", ""
	if err := os.MkdirAll(v.Dir(), 0o755); err != nil {
		return "", err
	}
	if err := v.fetchResource(parsed, 0); err != nil {
		return "", err
	}
	return path.Base(parsed.Path), nil
}

// fetchResource writes a file only after its dependencies, so a page is never
// cached in a state that a failed download left incomplete.
func (v Visualizer) fetchResource(resource *url.URL, depth int) error {
	name := path.Base(resource.Path)
	if strings.ContainsAny(name, `\:`) {
		return fmt.Errorf("ビジュアライザのファイル名が不正です: %s", resource)
	}
	file := filepath.Join(v.Dir(), name)
	if _, err := os.Stat(file); depth > visualizerMaxDepth || err == nil {
		return nil
	}
	content, err := fetch(resource.String())
	if err != nil {
		return err
	}

	var pattern *regexp.Regexp
	switch {
	case strings.HasSuffix(name, ".html"):
		pattern = htmlDependency
	case strings.HasSuffix(name, ".js"):
		pattern = jsDependency
		// wasm-bindgen's module sits next to its loader, if there is one.
		wasm := *resource
		wasm.Path = strings.TrimSuffix(resource.Path, ".js") + "_bg.wasm"
		if err := v.fetchOptional(&wasm, depth); err != nil {
			return err
		}
	}
	if pattern != nil {
		for _, match := range pattern.FindAllSubmatch(content, -1) {
			for _, group := range match[1:] {
				if len(group) > 0 {
					if err := v.fetchDependency(resource, string(group), depth); err != nil {
						return err
					}
				}
			}
		}
	}
	return os.WriteFile(file, content, 0o644)
}

func (v Visualizer) fetchDependency(base *url.URL, reference string, depth int) error {
	var dependency *url.URL
	switch {
	case strings.HasPrefix(reference, "//img.atcoder.jp/"):
		parsed, err := url.Parse("https:" + reference)
		if err != nil {
			return err
		}
		dependency = parsed
	case strings.HasPrefix(reference, "//"), strings.Contains(reference, "://"), strings.HasPrefix(reference, "data:"):
		return nil // other sites stay online
	default:
		parsed, err := base.Parse(reference)
		if err != nil {
			return err
		}
		parsed.RawQuery, parsed.Fragment = "", ""
		dependency = parsed
	}
	return v.fetchOptional(dependency, depth+1)
}

// fetchOptional tolerates a missing file: the published page references it too, so the
// page behaves the same as online. Anything else fails the download.
// ストレージから直接配るサイトは、存在しないファイルに 404 ではなく 403 を返す。
func (v Visualizer) fetchOptional(resource *url.URL, depth int) error {
	err := v.fetchResource(resource, depth)
	if errors.Is(err, errUnavailable) {
		log.Printf("visualizer: %v", err)
		return nil
	}
	return err
}

// ReadHTML returns a cached page.
func (v Visualizer) ReadHTML(name string) (string, error) {
	content, err := v.ReadResource(name)
	return string(content), err
}

// ReadResource returns a cached file. Names cannot leave the cache directory.
func (v Visualizer) ReadResource(name string) ([]byte, error) {
	if name != filepath.Base(name) || name == "." || name == ".." {
		return nil, fmt.Errorf("invalid resource name: %q: %w", name, fs.ErrNotExist)
	}
	return os.ReadFile(filepath.Join(v.Dir(), name))
}
