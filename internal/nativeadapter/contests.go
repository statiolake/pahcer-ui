package nativeadapter

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// フォルダの下を探す深さ。contests/ahc/ahc001 のような置き方まで見つかる。
	contestMaxDepth = 4
	// 大きなフォルダを開いても待たせないための上限。
	contestMaxFolders = 5000
)

// 中身が多く、コンテストのフォルダが入っていることのない場所。
var notContests = []string{"node_modules", "target", "tools", "pahcer", "vendor", "build", "dist", "__pycache__"}

// FindContests は、folder とその下から pahcer で初期化されたフォルダを探し、
// folder からの相対パスで返す。folder 自身は "."。コンテストの中は探さない。
func FindContests(folder string) ([]string, error) {
	found := []string{}
	visited := 0
	type place struct {
		path  string
		depth int
	}
	// 浅いところから順に見て、上限に達しても近いものを取りこぼさないようにする。
	for queue := []place{{".", 0}}; len(queue) > 0 && visited < contestMaxFolders; queue = queue[1:] {
		at := queue[0]
		visited++
		_, err := os.Stat(filepath.Join(folder, at.path, "pahcer_config.toml"))
		if err == nil {
			found = append(found, at.path)
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) {
			return nil, err
		}
		if at.depth == contestMaxDepth {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(folder, at.path))
		if at.path != "." && err != nil {
			continue // 読めないフォルダがあっても、ほかのコンテストは見せる
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") && !slices.Contains(notContests, entry.Name()) {
				queue = append(queue, place{filepath.Join(at.path, entry.Name()), at.depth + 1})
			}
		}
	}
	slices.Sort(found)
	return found, nil
}
