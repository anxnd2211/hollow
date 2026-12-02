// Package gotest runs `go test -json` and turns its event stream into
// per-package and per-test (including subtest) results.
package gotest

import (
	"bufio"
	"encoding/json"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Event is one line of `go test -json` (test2json) output. Build events
// (Action "build-output"/"build-fail", Go 1.24+) carry ImportPath instead of
// Package.
type Event struct {
	Time        time.Time `json:",omitempty"`
	Action      string
	Package     string  `json:",omitempty"`
	Test        string  `json:",omitempty"`
	Elapsed     float64 `json:",omitempty"`
	Output      string  `json:",omitempty"`
	FailedBuild string  `json:",omitempty"`
	ImportPath  string  `json:",omitempty"`
}

// Status is the terminal state of a test or package.
type Status string

const (
	Pass     Status = "pass"
	Fail     Status = "fail"
	Skip     Status = "skip"
	NoResult Status = "none" // started (or not) but never reported a result
)

// TestResult aggregates the events of one test or subtest.
type TestResult struct {
	Package  string   `json:"package"`
	Name     string   `json:"name"`
	Status   Status   `json:"status"`
	Elapsed  float64  `json:"elapsed"`
	Output   []string `json:"output,omitempty"`
	TimedOut bool     `json:"timed_out,omitempty"`
	Panicked bool     `json:"panicked,omitempty"`
}

// PackageResult aggregates package-level events.
type PackageResult struct {
	Package     string   `json:"package"`
	Status      Status   `json:"status"`
	Elapsed     float64  `json:"elapsed"`
	BuildFailed bool     `json:"build_failed,omitempty"`
	FailedBuild string   `json:"failed_build,omitempty"`
	Output      []string `json:"output,omitempty"`
	TimedOut    bool     `json:"timed_out,omitempty"`
}

// TestKey identifies a test within a run.
type TestKey struct{ Package, Name string }

// Result is a parsed `go test -json` stream.
type Result struct {
	Tests    map[TestKey]*TestResult
	Packages map[string]*PackageResult
	// BuildOutput maps the package under test (import path, without the
	// " [x.test]" suffix) to its compiler output lines.
	BuildOutput map[string][]string
	// NonJSON collects lines that were not JSON events.
	NonJSON []string
}

// Parse reads a `go test -json` stream. Malformed lines are kept in NonJSON
// rather than failing the parse, because the go command sometimes prints
// plain text (e.g. "go: downloading ...") on the same stream.
func Parse(r io.Reader) (*Result, error) {
	res := &Result{
		Tests:       map[TestKey]*TestResult{},
		Packages:    map[string]*PackageResult{},
		BuildOutput: map[string][]string{},
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		if line[0] != '{' {
			res.NonJSON = append(res.NonJSON, string(line))
			continue
		}
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			res.NonJSON = append(res.NonJSON, string(line))
			continue
		}
		res.add(ev)
	}
	res.finish()
	return res, sc.Err()
}

// buildPackage maps a build ImportPath such as
// "example.com/p [example.com/p.test]" or "example.com/p_test
// [example.com/p.test]" to the package under test, "example.com/p".
func buildPackage(importPath string) string {
	if i := strings.Index(importPath, " ["); i >= 0 {
		inner := strings.TrimSuffix(strings.TrimSuffix(importPath[i+2:], "]"), ".test")
		if inner != "" {
			return inner
		}
		importPath = importPath[:i]
	}
	return strings.TrimSuffix(importPath, "_test")
}

func (r *Result) pkg(name string) *PackageResult {
	p := r.Packages[name]
	if p == nil {
		p = &PackageResult{Package: name, Status: NoResult}
		r.Packages[name] = p
	}
	return p
}

func (r *Result) test(pkg, name string) *TestResult {
	k := TestKey{pkg, name}
	t := r.Tests[k]
	if t == nil {
		t = &TestResult{Package: pkg, Name: name, Status: NoResult}
		r.Tests[k] = t
	}
	return t
}

func (r *Result) add(ev Event) {
	switch ev.Action {
	case "build-output":
		p := buildPackage(ev.ImportPath)
		r.BuildOutput[p] = append(r.BuildOutput[p], strings.TrimRight(ev.Output, "\n"))
		return
	case "build-fail":
		p := r.pkg(buildPackage(ev.ImportPath))
		p.BuildFailed = true
		return
	}
	if ev.Package == "" {
		return
	}
	if ev.Test == "" {
		p := r.pkg(ev.Package)
		switch ev.Action {
		case "output":
			out := strings.TrimRight(ev.Output, "\n")
			p.Output = append(p.Output, out)
			if strings.Contains(out, "[build failed]") || strings.Contains(out, "[setup failed]") {
				p.BuildFailed = true
			}
			if strings.HasPrefix(out, "panic: test timed out") {
				p.TimedOut = true
			}
		case "pass", "fail", "skip":
			p.Status = Status(ev.Action)
			p.Elapsed = ev.Elapsed
			if ev.FailedBuild != "" {
				p.BuildFailed = true
				p.FailedBuild = ev.FailedBuild
			}
		}
		return
	}
	t := r.test(ev.Package, ev.Test)
	switch ev.Action {
	case "output":
		out := strings.TrimRight(ev.Output, "\n")
		t.Output = append(t.Output, out)
		if strings.HasPrefix(out, "panic: test timed out") {
			t.TimedOut = true
			r.pkg(ev.Package).TimedOut = true
		} else if strings.HasPrefix(out, "panic: ") {
			t.Panicked = true
		}
	case "pass", "fail", "skip":
		t.Status = Status(ev.Action)
		t.Elapsed = ev.Elapsed
	}
}

// finish marks tests that were cut off by a timeout as failed: test2json
// never emits a terminal action for the test that was running when the
// alarm fired, but its output contains the timeout panic.
func (r *Result) finish() {
	for _, t := range r.Tests {
		if t.Status == NoResult && t.TimedOut {
			t.Status = Fail
		}
	}
}

// Test returns the result for a top-level test or subtest, or nil when the
// stream never mentioned it.
func (r *Result) Test(pkg, name string) *TestResult {
	return r.Tests[TestKey{pkg, name}]
}

// Subtests returns the direct and nested subtests of parent, sorted by name.
func (r *Result) Subtests(pkg, parent string) []*TestResult {
	var out []*TestResult
	prefix := parent + "/"
	for k, t := range r.Tests {
		if k.Package == pkg && strings.HasPrefix(k.Name, prefix) {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// BuildFailed reports whether pkg (an import path) failed to build.
func (r *Result) BuildFailed(pkg string) bool {
	p := r.Packages[pkg]
	return p != nil && p.BuildFailed
}

// AnyBuildFailed reports whether any package in the run failed to build.
func (r *Result) AnyBuildFailed() bool {
	for _, p := range r.Packages {
		if p.BuildFailed {
			return true
		}
	}
	return false
}

// CompileError is one compiler diagnostic, e.g. "pkg/a_test.go:12:9:
// undefined: Foo".
type CompileError struct {
	File string `json:"file"` // as printed, relative to the go command's working directory
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Msg  string `json:"msg"`
}

func (e CompileError) String() string {
	return e.File + ":" + strconv.Itoa(e.Line) + ": " + e.Msg
}

var diagRE = regexp.MustCompile(`^(\S+\.go):(\d+):(?:(\d+):)?\s*(.*)$`)

// CompileErrors extracts compiler diagnostics from the build output of pkg.
// When pkg failed because a dependency failed, the dependency's diagnostics
// are reported too.
func (r *Result) CompileErrors(pkg string) []CompileError {
	var lines []string
	lines = append(lines, r.BuildOutput[pkg]...)
	if p := r.Packages[pkg]; p != nil && p.FailedBuild != "" {
		if dep := buildPackage(p.FailedBuild); dep != pkg {
			lines = append(lines, r.BuildOutput[dep]...)
		}
	}
	var out []CompileError
	for _, l := range lines {
		m := diagRE.FindStringSubmatch(strings.TrimSpace(l))
		if m == nil {
			continue
		}
		line, _ := strconv.Atoi(m[2])
		col, _ := strconv.Atoi(m[3])
		out = append(out, CompileError{File: strings.TrimPrefix(m[1], "./"), Line: line, Col: col, Msg: m[4]})
	}
	return out
}

// FailureLines returns the lines of a test's output that explain a failure:
// the t.Error/t.Fatal messages ("    file_test.go:12: got 1 want 2") and panic
// headlines, without the === RUN / --- FAIL framing or goroutine dumps.
func FailureLines(t *TestResult) []string {
	if t == nil {
		return nil
	}
	var out []string
	for _, l := range t.Output {
		s := strings.TrimSpace(l)
		switch {
		case s == "":
		case strings.HasPrefix(s, "=== "), strings.HasPrefix(s, "--- "):
		case strings.HasPrefix(s, "panic: "):
			out = append(out, s)
		case strings.HasPrefix(l, "    ") && strings.Contains(s, ".go:"):
			out = append(out, s)
		}
		if len(out) >= 8 {
			break
		}
	}
	return out
}

// RunRegex builds a `-run` pattern matching exactly the given top-level test
// names: ^(A|B)$. Subtests of matched tests still run.
func RunRegex(names []string) string {
	uniq := map[string]bool{}
	var qs []string
	for _, n := range names {
		if n == "" || uniq[n] {
			continue
		}
		uniq[n] = true
		qs = append(qs, regexp.QuoteMeta(n))
	}
	sort.Strings(qs)
	return "^(" + strings.Join(qs, "|") + ")$"
}
