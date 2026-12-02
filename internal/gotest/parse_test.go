package gotest

import (
	"strings"
	"testing"
)

// Streams below are trimmed copies of real `go test -json` output (Go 1.25).

const passFailStream = `{"Action":"start","Package":"example.com/exp"}
{"Action":"run","Package":"example.com/exp","Test":"TestPass"}
{"Action":"output","Package":"example.com/exp","Test":"TestPass","Output":"=== RUN   TestPass\n"}
{"Action":"output","Package":"example.com/exp","Test":"TestPass","Output":"--- PASS: TestPass (0.00s)\n"}
{"Action":"pass","Package":"example.com/exp","Test":"TestPass","Elapsed":0}
{"Action":"run","Package":"example.com/exp","Test":"TestFail"}
{"Action":"run","Package":"example.com/exp","Test":"TestFail/sub_one"}
{"Action":"output","Package":"example.com/exp","Test":"TestFail/sub_one","Output":"=== RUN   TestFail/sub_one\n"}
{"Action":"output","Package":"example.com/exp","Test":"TestFail/sub_one","Output":"    a_test.go:4: got 1 want 2\n"}
{"Action":"output","Package":"example.com/exp","Test":"TestFail/sub_one","Output":"--- FAIL: TestFail/sub_one (0.00s)\n"}
{"Action":"fail","Package":"example.com/exp","Test":"TestFail/sub_one","Elapsed":0}
{"Action":"run","Package":"example.com/exp","Test":"TestFail/ok"}
{"Action":"pass","Package":"example.com/exp","Test":"TestFail/ok","Elapsed":0}
{"Action":"output","Package":"example.com/exp","Test":"TestFail","Output":"--- FAIL: TestFail (0.00s)\n"}
{"Action":"fail","Package":"example.com/exp","Test":"TestFail","Elapsed":0}
{"Action":"run","Package":"example.com/exp","Test":"TestSkip"}
{"Action":"output","Package":"example.com/exp","Test":"TestSkip","Output":"    a_test.go:5: flaky\n"}
{"Action":"skip","Package":"example.com/exp","Test":"TestSkip","Elapsed":0}
{"Action":"output","Package":"example.com/exp","Output":"FAIL\n"}
{"Action":"fail","Package":"example.com/exp","Elapsed":0.477}
`

func mustParse(t *testing.T, s string) *Result {
	t.Helper()
	r, err := Parse(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestParsePassFailSkipAndSubtests(t *testing.T) {
	r := mustParse(t, passFailStream)
	const pkg = "example.com/exp"
	cases := map[string]Status{
		"TestPass":         Pass,
		"TestFail":         Fail,
		"TestFail/sub_one": Fail,
		"TestFail/ok":      Pass,
		"TestSkip":         Skip,
	}
	for name, want := range cases {
		tr := r.Test(pkg, name)
		if tr == nil {
			t.Fatalf("%s: missing", name)
		}
		if tr.Status != want {
			t.Errorf("%s: status %s, want %s", name, tr.Status, want)
		}
	}
	if r.Test(pkg, "TestNope") != nil {
		t.Error("unknown test should be nil")
	}
	subs := r.Subtests(pkg, "TestFail")
	if len(subs) != 2 || subs[0].Name != "TestFail/ok" || subs[1].Name != "TestFail/sub_one" {
		t.Errorf("Subtests = %+v", subs)
	}
	if got := FailureLines(r.Test(pkg, "TestFail/sub_one")); len(got) != 1 || got[0] != "a_test.go:4: got 1 want 2" {
		t.Errorf("FailureLines = %q", got)
	}
	if p := r.Packages[pkg]; p.Status != Fail || p.BuildFailed {
		t.Errorf("package = %+v", p)
	}
	if r.AnyBuildFailed() {
		t.Error("no build failed")
	}
}

const buildFailStream = `{"ImportPath":"example.com/exp2/sub [example.com/exp2/sub.test]","Action":"build-output","Output":"# example.com/exp2/sub [example.com/exp2/sub.test]\n"}
{"ImportPath":"example.com/exp2/sub [example.com/exp2/sub.test]","Action":"build-output","Output":"sub/a_test.go:3:33: undefined: Mul\n"}
{"ImportPath":"example.com/exp2/sub [example.com/exp2/sub.test]","Action":"build-fail"}
{"Action":"start","Package":"example.com/exp2/sub"}
{"Action":"output","Package":"example.com/exp2/sub","Output":"FAIL\texample.com/exp2/sub [build failed]\n"}
{"Action":"fail","Package":"example.com/exp2/sub","Elapsed":0,"FailedBuild":"example.com/exp2/sub [example.com/exp2/sub.test]"}
`

func TestParseBuildFailure(t *testing.T) {
	r := mustParse(t, buildFailStream)
	const pkg = "example.com/exp2/sub"
	if !r.BuildFailed(pkg) || !r.AnyBuildFailed() {
		t.Fatal("build failure not detected")
	}
	errs := r.CompileErrors(pkg)
	if len(errs) != 1 {
		t.Fatalf("CompileErrors = %+v", errs)
	}
	e := errs[0]
	if e.File != "sub/a_test.go" || e.Line != 3 || e.Col != 33 || e.Msg != "undefined: Mul" {
		t.Errorf("CompileError = %+v", e)
	}
	if e.String() != "sub/a_test.go:3: undefined: Mul" {
		t.Errorf("String = %q", e.String())
	}
}

func TestBuildPackage(t *testing.T) {
	cases := map[string]string{
		"example.com/p [example.com/p.test]":      "example.com/p",
		"example.com/p_test [example.com/p.test]": "example.com/p",
		"example.com/p": "example.com/p",
	}
	for in, want := range cases {
		if got := buildPackage(in); got != want {
			t.Errorf("buildPackage(%q) = %q, want %q", in, got, want)
		}
	}
}

const timeoutStream = `{"Action":"run","Package":"example.com/exp","Test":"TestPass"}
{"Action":"pass","Package":"example.com/exp","Test":"TestPass","Elapsed":0}
{"Action":"run","Package":"example.com/exp","Test":"TestHang"}
{"Action":"output","Package":"example.com/exp","Test":"TestHang","Output":"=== RUN   TestHang\n"}
{"Action":"output","Package":"example.com/exp","Test":"TestHang","Output":"panic: test timed out after 1s\n"}
{"Action":"output","Package":"example.com/exp","Test":"TestHang","Output":"goroutine 36 [running]:\n"}
{"Action":"output","Package":"example.com/exp","Output":"FAIL\texample.com/exp\t1.197s\n"}
{"Action":"fail","Package":"example.com/exp","Elapsed":1.197}
`

func TestParseTimeout(t *testing.T) {
	r := mustParse(t, timeoutStream)
	tr := r.Test("example.com/exp", "TestHang")
	if tr == nil || tr.Status != Fail || !tr.TimedOut {
		t.Fatalf("timed-out test = %+v, want failed and TimedOut", tr)
	}
	if !r.Packages["example.com/exp"].TimedOut {
		t.Error("package not marked as timed out")
	}
	if got := FailureLines(tr); len(got) == 0 || !strings.HasPrefix(got[0], "panic: test timed out") {
		t.Errorf("FailureLines = %q", got)
	}
}

func TestParsePanicAndNonJSON(t *testing.T) {
	stream := "go: warning: something\n" + `{"Action":"run","Package":"p","Test":"TestPanic"}
{"Action":"output","Package":"p","Test":"TestPanic","Output":"--- FAIL: TestPanic (0.00s)\n"}
{"Action":"output","Package":"p","Test":"TestPanic","Output":"panic: assignment to entry in nil map [recovered, repanicked]\n"}
{"Action":"fail","Package":"p","Test":"TestPanic","Elapsed":0}
not json either
`
	r := mustParse(t, stream)
	tr := r.Test("p", "TestPanic")
	if tr.Status != Fail || !tr.Panicked {
		t.Errorf("panic test = %+v", tr)
	}
	if len(r.NonJSON) != 2 {
		t.Errorf("NonJSON = %q", r.NonJSON)
	}
	if got := FailureLines(tr); len(got) != 1 || !strings.Contains(got[0], "nil map") {
		t.Errorf("FailureLines = %q", got)
	}
}

func TestStartedButUnfinishedIsNoResult(t *testing.T) {
	r := mustParse(t, `{"Action":"run","Package":"p","Test":"TestB"}`+"\n")
	if tr := r.Test("p", "TestB"); tr == nil || tr.Status != NoResult {
		t.Errorf("got %+v, want NoResult", tr)
	}
}

func TestRunRegex(t *testing.T) {
	got := RunRegex([]string{"TestB", "TestA", "TestB", "", "Test.Dot"})
	want := `^(TestA|TestB|Test\.Dot)$`
	if got != want {
		t.Errorf("RunRegex = %q, want %q", got, want)
	}
}

func TestParseCoverProfile(t *testing.T) {
	prof := `mode: set
example.com/p/a.go:10.20,12.3 2 1
example.com/p/a.go:12.3,14.4 1 0
example.com/p/a.go:20.1,21.2 1 0
example.com/p/a.go:20.1,21.2 1 1
`
	blocks, err := ParseCoverProfile(strings.NewReader(prof))
	if err != nil {
		t.Fatal(err)
	}
	if len(blocks) != 3 {
		t.Fatalf("blocks = %+v (duplicates should merge)", blocks)
	}
	cov := CoveredLines(blocks, "example.com/p/a.go")
	inst := InstrumentedLines(blocks, "example.com/p/a.go")
	for _, l := range []int{10, 11, 12, 20, 21} {
		if !cov[l] {
			t.Errorf("line %d should be covered", l)
		}
	}
	if cov[13] || cov[14] {
		t.Error("lines 13-14 are in an unexecuted block")
	}
	if !inst[13] || inst[15] {
		t.Error("instrumented lines wrong")
	}
	if _, err := ParseCoverProfile(strings.NewReader("mode: set\nbogus\n")); err == nil {
		t.Error("bad profile accepted")
	}
}
