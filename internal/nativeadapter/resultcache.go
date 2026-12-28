package nativeadapter

import (
	"os"
	"sync"
	"time"
)

// resultCache は読んだ結果のファイルを覚えておく。1 回の画面の更新ですべての実行の
// 結果を何度も読むが、書き終わった結果が変わるのはコメントを書いたときくらいなので、
// 更新時刻と大きさが同じなら読み直さない。返したものを書き換えてはならない。
type resultCache struct {
	mutex   sync.Mutex
	entries map[string]cachedResult
}

type cachedResult struct {
	modTime time.Time
	size    int64
	result  resultJSON
}

var readResults = resultCache{entries: map[string]cachedResult{}}

// read は、前に読んだときから変わっていなければ覚えているものを返し、そうで
// なければ parse で読む。
func (c *resultCache) read(path string, parse func(path string) (resultJSON, error)) (resultJSON, error) {
	info, err := os.Stat(path)
	if err != nil {
		c.mutex.Lock()
		delete(c.entries, path)
		c.mutex.Unlock()
		return resultJSON{}, err
	}
	c.mutex.Lock()
	known, ok := c.entries[path]
	c.mutex.Unlock()
	if ok && known.modTime.Equal(info.ModTime()) && known.size == info.Size() {
		return known.result, nil
	}
	result, err := parse(path)
	if err != nil {
		return resultJSON{}, err
	}
	c.mutex.Lock()
	c.entries[path] = cachedResult{modTime: info.ModTime(), size: info.Size(), result: result}
	c.mutex.Unlock()
	return result, nil
}
