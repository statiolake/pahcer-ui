package domain

import (
	"errors"
	"io"
	"maps"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
)

func parseStderr(t *testing.T, r io.Reader) map[string]float64 {
	t.Helper()
	got, err := ParseStderrVariables(r)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestParseStderrVariables(t *testing.T) {
	noise := strings.Repeat("noise\n", 200_000)
	for name, test := range map[string]struct {
		stderr string
		want   map[string]float64
	}{
		"後の行を使う":     {"noise\n$a = 1\n$b=-2.5 trailing\n$a = 3\n", map[string]float64{"a": 3, "b": -2.5}},
		"大きなファイルの途中": {"$first = 1\n" + noise + "$middle = 2\n" + noise + "$last = 3", map[string]float64{"first": 1, "middle": 2, "last": 3}},
		"改行のない長い行":   {strings.Repeat("x$ ", 300_000) + "$a = 12.5 $b = 1" + strings.Repeat(" ", 600_000) + "$c = 1\n$d = 4", map[string]float64{"a": 12.5, "d": 4}},
		"1 行に 1 つ":   {"$a = $b = 1 $c = 2\r\n$d\n= 5\n$1 = 3\n$e = -\n$f = 7.\n", map[string]float64{"b": 1, "f": 7}},
		"長すぎる名前":     {"$" + strings.Repeat("a", 1<<20) + " = 1\n$b = 2", map[string]float64{"b": 2}},
		"空":          {"", map[string]float64{}},
	} {
		if got := parseStderr(t, strings.NewReader(test.stderr)); !maps.Equal(got, test.want) {
			t.Errorf("%s: got %v", name, got)
		}
	}
	broken := errors.New("broken")
	if _, err := ParseStderrVariables(io.MultiReader(strings.NewReader("$a = 1\n"), iotest.ErrReader(broken))); !errors.Is(err, broken) {
		t.Errorf("err = %v", err)
	}
}

// 0.4.5 が 1 行ごとに使っていた正規表現と、どこで読み取りが切れても同じ値になる。
func TestParseStderrVariablesMatchesThePattern(t *testing.T) {
	pattern := regexp.MustCompile(`\$([a-zA-Z_][a-zA-Z_0-9]*)\s*=\s*(-?\d+(?:\.\d+)?)`)
	random := rand.New(rand.NewPCG(1, 2))
	pieces := []string{"$", "a", "b1", "_", " ", "\t", "=", "-", "1", "20", ".", "\n", "\r\n", "é", "$x = 1.5"}
	for range 3_000 {
		var text strings.Builder
		for range random.IntN(40) {
			text.WriteString(pieces[random.IntN(len(pieces))])
		}
		want := map[string]float64{}
		for _, line := range strings.Split(text.String(), "\n") {
			if match := pattern.FindStringSubmatch(line); match != nil {
				want[match[1]], _ = strconv.ParseFloat(match[2], 64)
			}
		}
		for _, reader := range []io.Reader{strings.NewReader(text.String()), iotest.OneByteReader(strings.NewReader(text.String())), iotest.DataErrReader(strings.NewReader(text.String()))} {
			if got := parseStderr(t, reader); !maps.Equal(got, want) {
				t.Fatalf("%q: got %v, want %v", text.String(), got, want)
			}
		}
	}
}
