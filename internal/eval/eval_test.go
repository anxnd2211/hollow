package eval

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hollow/internal/verdict"
)

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadLabels(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.json")
	write(t, good, `{"task":"t","bug":"b","variants":[{"name":"a","label":"STRONG"},{"name":"b","label":"HOLLOW"}]}`)
	l, err := LoadLabels(good)
	if err != nil || len(l.Variants) != 2 || l.Variants[1].Label != verdict.Hollow {
		t.Fatalf("LoadLabels = %+v, %v", l, err)
	}
	for name, body := range map[string]string{
		"badlabel.json": `{"task":"t","variants":[{"name":"a","label":"MEH"}]}`,
		"dup.json":      `{"task":"t","variants":[{"name":"a","label":"WEAK"},{"name":"a","label":"WEAK"}]}`,
		"empty.json":    `{"task":"t","variants":[]}`,
		"broken.json":   `{`,
	} {
		p := filepath.Join(dir, name)
		write(t, p, body)
		if _, err := LoadLabels(p); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestMaterializeOverlayOrder(t *testing.T) {
	task := t.TempDir()
	write(t, filepath.Join(task, "base", "go.mod"), "module m\n")
	write(t, filepath.Join(task, "base", "a.go"), "buggy")
	write(t, filepath.Join(task, "base", "a_test.go"), "old tests")
	write(t, filepath.Join(task, "fix", "a.go"), "fixed")
	write(t, filepath.Join(task, "variants", "v1", "a_test.go"), "agent tests")
	write(t, filepath.Join(task, "variants", "v1", "b_test.go"), "more agent tests")
	dst := filepath.Join(t.TempDir(), "out")
	if err := Materialize(task, "v1", dst); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"go.mod": "module m\n", "a.go": "fixed", "a_test.go": "agent tests", "b_test.go": "more agent tests"} {
		data, err := os.ReadFile(filepath.Join(dst, name))
		if err != nil || string(data) != want {
			t.Errorf("%s = %q, %v; want %q", name, data, err, want)
		}
	}
	if err := Materialize(task, "missing", filepath.Join(t.TempDir(), "x")); err == nil {
		t.Error("missing variant accepted")
	}
}

func TestScore(t *testing.T) {
	s := &Summary{Thresholds: verdict.DefaultThresholds(), Variants: []VariantResult{
		{Label: verdict.Strong, Predicted: verdict.Strong, Correct: true, NaiveAccepts: true},
		{Label: verdict.Weak, Predicted: verdict.Strong, NaiveAccepts: true},
		{Label: verdict.Hollow, Predicted: verdict.Hollow, Correct: true, NaiveAccepts: true},
		{Label: verdict.Hollow, Predicted: verdict.Weak, NaiveAccepts: true},
		{Label: verdict.Hollow, Predicted: verdict.Hollow, Correct: true, NaiveAccepts: false},
	}}
	s.score()
	if s.Correct != 3 || s.Total != 5 || s.Accuracy != 0.6 {
		t.Errorf("accuracy %d/%d = %v", s.Correct, s.Total, s.Accuracy)
	}
	if s.Confusion["HOLLOW"]["HOLLOW"] != 2 || s.Confusion["HOLLOW"]["WEAK"] != 1 || s.Confusion["WEAK"]["STRONG"] != 1 {
		t.Errorf("confusion = %v", s.Confusion)
	}
	hb := s.HollowBinary
	if hb.TP != 2 || hb.FN != 1 || hb.FP != 0 || hb.TN != 2 || hb.Precision != 1 || hb.Accuracy != 0.8 {
		t.Errorf("hollow binary = %+v", hb)
	}
	if s.Naive.AcceptedHollow != 2 || s.Naive.HollowTotal != 3 || s.Naive.AcceptedWeak != 1 || s.Naive.AcceptedStrong != 1 {
		t.Errorf("naive = %+v", s.Naive)
	}
	var b strings.Builder
	s.Tasks = 1
	WriteMarkdown(&b, s)
	for _, want := range []string{"# Hollow benchmark evaluation", "## Confusion matrix", "| **HOLLOW** (3) | 0 | 1 | 2 |", "accepts **2/3 (67%) hollow suites**"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("markdown lacks %q", want)
		}
	}
}
