package gotest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Options configures one `go test -json` invocation.
type Options struct {
	Dir      string   // module root to run in
	Packages []string // package patterns, e.g. "./pager"; default "./..."
	Run      string   // -run regex; empty runs everything
	// TestTimeout is passed as -timeout to the test binary (0 = go default).
	TestTimeout time.Duration
	// Deadline bounds the whole go command, compile included (0 = none).
	Deadline  time.Duration
	ExtraArgs []string // inserted before the package list, e.g. -coverprofile
	Env       []string // extra KEY=VALUE pairs
}

// Exec is the outcome of one invocation.
type Exec struct {
	Result   *Result
	Stderr   string
	ExitCode int
	Duration time.Duration
	Killed   bool // the Deadline expired and the process group was killed
	Args     []string
}

// GoBinary locates the go command: $HOLLOW_GO, then PATH, then GOROOT/bin.
func GoBinary() (string, error) {
	if p := os.Getenv("HOLLOW_GO"); p != "" {
		return p, nil
	}
	if p, err := exec.LookPath("go"); err == nil {
		return p, nil
	}
	if root := runtime.GOROOT(); root != "" {
		p := filepath.Join(root, "bin", "go")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("go command not found (set HOLLOW_GO or add go to PATH)")
}

// Env returns the environment for child go commands: the caller's
// environment plus offline, local-toolchain defaults the caller has not
// overridden, and GOWORK=off so a go.work outside the scratch copy cannot
// leak in.
func Env(extra []string) []string {
	env := os.Environ()
	set := func(k, v string) {
		if os.Getenv(k) == "" {
			env = append(env, k+"="+v)
		}
	}
	set("GOTOOLCHAIN", "local")
	set("GOFLAGS", "-mod=mod")
	env = append(env, "GOWORK=off")
	return append(env, extra...)
}

// Args builds the argument list for `go test`.
func (o Options) args() []string {
	args := []string{"test", "-json", "-count=1", "-vet=off"}
	if o.Run != "" {
		args = append(args, "-run", o.Run)
	}
	if o.TestTimeout > 0 {
		args = append(args, "-timeout", o.TestTimeout.String())
	}
	args = append(args, o.ExtraArgs...)
	pkgs := o.Packages
	if len(pkgs) == 0 {
		pkgs = []string{"./..."}
	}
	return append(args, pkgs...)
}

// Run executes `go test -json` and parses its output. A non-zero exit
// status is normal (failing tests) and is not an error; an error is returned
// only when the go command could not be started.
func Run(ctx context.Context, o Options) (*Exec, error) {
	goBin, err := GoBinary()
	if err != nil {
		return nil, err
	}
	if o.Deadline > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.Deadline)
		defer cancel()
	}
	args := o.args()
	cmd := exec.CommandContext(ctx, goBin, args...)
	cmd.Dir = o.Dir
	cmd.Env = Env(o.Env)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	setProcessGroup(cmd)
	cmd.WaitDelay = 5 * time.Second
	start := time.Now()
	runErr := cmd.Run()
	ex := &Exec{Stderr: stderr.String(), Duration: time.Since(start), Args: args}
	if ctx.Err() != nil {
		ex.Killed = true
	}
	var exitErr *exec.ExitError
	switch {
	case runErr == nil:
	case errors.As(runErr, &exitErr):
		ex.ExitCode = exitErr.ExitCode()
	case ex.Killed:
		ex.ExitCode = -1
	default:
		return nil, fmt.Errorf("go %s: %w", strings.Join(args, " "), runErr)
	}
	res, err := Parse(&stdout)
	if err != nil {
		return nil, err
	}
	ex.Result = res
	return ex, nil
}
