package expr

import (
	"slices"
	"testing"
)

func eval(t *testing.T, source string, vars Vars) []float64 {
	t.Helper()
	parsed, err := Parse(source)
	if err != nil {
		t.Fatalf("Parse(%q): %v", source, err)
	}
	result, err := parsed.Eval(vars)
	if err != nil {
		t.Fatalf("Eval(%q): %v", source, err)
	}
	return result
}

func TestEval(t *testing.T) {
	vars := Vars{"N": {2, 3}, "$w": {4}}
	tests := []struct {
		source string
		want   []float64
	}{
		{"1 + 2 * 3", []float64{7}},
		{"(1 + 2) * 3", []float64{9}},
		{"2 ^ 3 ^ 2", []float64{512}},
		{"-2 ^ 2", []float64{4}},
		{"N * 10", []float64{20, 30}},
		{"N + N", []float64{4, 6}},
		{"$w - 1", []float64{3}},
		{"N >= 3", []float64{0, 1}},
		{"1 != 2", []float64{1}},
		{"avg(N)", []float64{2.5}},
		{"max(N)", []float64{3}},
		{"min(N)", []float64{2}},
		{"ceil(1.5) + floor(1.5)", []float64{3}},
		{"log(1)", []float64{0}},
	}
	for _, test := range tests {
		if got := eval(t, test.source, vars); !slices.Equal(got, test.want) {
			t.Errorf("%s = %v, want %v", test.source, got, test.want)
		}
	}
}

func TestRandomIsInUnitRange(t *testing.T) {
	got := eval(t, "random()", nil)
	if len(got) != 1 || got[0] < 0 || got[0] >= 1 {
		t.Errorf("random() = %v", got)
	}
}

func TestSyntaxErrors(t *testing.T) {
	for _, source := range []string{"", "1 +", "(1", "1 2", "$", "1 = 2", "1.2.3", "nope(1)", "random(1)", "avg(", "#"} {
		if _, err := Parse(source); err == nil {
			t.Errorf("Parse(%q) succeeded", source)
		}
	}
}

func TestIsValidAcceptsBlank(t *testing.T) {
	if !IsValid("  ") || !IsValid("N") || IsValid("1 +") {
		t.Error("IsValid is wrong")
	}
}

func TestEvalErrors(t *testing.T) {
	vars := Vars{"A": {1, 2}, "B": {1, 2, 3}, "E": {}}
	for _, source := range []string{"unknown", "1 / 0", "log(0)", "A + B", "avg(E)"} {
		parsed, err := Parse(source)
		if err != nil {
			t.Fatalf("Parse(%q): %v", source, err)
		}
		if _, err := parsed.Eval(vars); err == nil {
			t.Errorf("Eval(%q) succeeded", source)
		}
	}
}
