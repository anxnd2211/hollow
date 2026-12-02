package gotest

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func requireGo(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("runs the go command")
	}
	if _, err := GoBinary(); err != nil {
		t.Skip(err)
	}
}

// TestRunRealGoTest drives a real `go test -json` and checks the parse end
// to end, including -run filtering and per-test timeouts.
func TestRunRealGoTest(t *testing.T) {
	requireGo(t)
	dir := writeModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.22\n",
		"m.go":   "package m\n\nfunc Add(a, b int) int { return a + b }\n",
		"m_test.go": `package m

import (
	"testing"
	"time"
)

func TestAdd(t *testing.T) {
	if Add(1, 2) != 3 {
		t.Fatal("bad")
	}
}

func TestWrong(t *testing.T) {
	if Add(1, 2) != 4 {
		t.Errorf("Add(1, 2) = %d, want 4", Add(1, 2))
	}
}

func TestHang(t *testing.T) { time.Sleep(time.Minute) }
`,
	})
	ex, err := Run(context.Background(), Options{Dir: dir, Run: RunRegex([]string{"TestAdd", "TestWrong"})})
	if err != nil {
		t.Fatal(err)
	}
	if ex.ExitCode == 0 {
		t.Error("expected a failing exit code")
	}
	if tr := ex.Result.Test("example.com/m", "TestAdd"); tr == nil || tr.Status != Pass {
		t.Errorf("TestAdd = %+v", tr)
	}
	wrong := ex.Result.Test("example.com/m", "TestWrong")
	if wrong == nil || wrong.Status != Fail {
		t.Fatalf("TestWrong = %+v", wrong)
	}
	if lines := FailureLines(wrong); len(lines) == 0 || lines[0] != "m_test.go:16: Add(1, 2) = 3, want 4" {
		t.Errorf("FailureLines = %q", lines)
	}
	if ex.Result.Test("example.com/m", "TestHang") != nil {
		t.Error("-run filter ignored")
	}

	ex, err = Run(context.Background(), Options{Dir: dir, Run: "^TestHang$", TestTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if tr := ex.Result.Test("example.com/m", "TestHang"); tr == nil || tr.Status != Fail || !tr.TimedOut {
		t.Errorf("TestHang = %+v, want a timed-out failure", tr)
	}
}

func TestRunReportsBuildFailure(t *testing.T) {
	requireGo(t)
	dir := writeModule(t, map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.22\n",
		"m.go":      "package m\n",
		"m_test.go": "package m\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) { _ = Missing() }\n",
	})
	ex, err := Run(context.Background(), Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if !ex.Result.BuildFailed("example.com/m") {
		t.Fatal("build failure not reported")
	}
	errs := ex.Result.CompileErrors("example.com/m")
	if len(errs) == 0 || errs[0].File != "m_test.go" || errs[0].Line != 5 {
		t.Errorf("CompileErrors = %+v", errs)
	}
}
