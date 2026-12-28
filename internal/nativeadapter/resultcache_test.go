package nativeadapter

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReadResultAgainOnlyWhenChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "result.json")
	reads := 0
	cache := resultCache{entries: map[string]cachedResult{}}
	read := func() string {
		t.Helper()
		result, err := cache.read(path, func(path string) (resultJSON, error) {
			reads++
			content, err := os.ReadFile(path)
			comment := string(content)
			return resultJSON{Comment: &comment}, err
		})
		if err != nil {
			t.Fatal(err)
		}
		return *result.Comment
	}
	write := func(content string, at time.Time) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Now()
	write("one", now)
	if got := read() + read(); got != "oneone" || reads != 1 {
		t.Fatalf("got %q after %d reads", got, reads)
	}
	write("two", now.Add(time.Second))
	if got := read(); got != "two" || reads != 2 {
		t.Fatalf("got %q after %d reads", got, reads)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.read(path, nil); !os.IsNotExist(err) {
		t.Fatalf("got %v", err)
	}
}
