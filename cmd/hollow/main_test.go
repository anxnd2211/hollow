package main

import (
	"bytes"
	"flag"
	"reflect"
	"strings"
	"testing"
)

func TestParseInterspersed(t *testing.T) {
	fs := flag.NewFlagSet("x", flag.ContinueOnError)
	out := fs.String("out", "", "")
	n := fs.Int("n", 0, "")
	pos, err := parseInterspersed(fs, []string{"bench/", "--out", "res", "extra", "-n", "3"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pos, []string{"bench/", "extra"}) || *out != "res" || *n != 3 {
		t.Errorf("pos=%v out=%q n=%d", pos, *out, *n)
	}
}

func TestRunCommands(t *testing.T) {
	cases := []struct {
		args []string
		code int
		out  string
	}{
		{nil, 2, "Usage"},
		{[]string{"bogus"}, 2, "unknown command"},
		{[]string{"version"}, 0, "hollow " + version},
		{[]string{"help"}, 0, "hollow audit"},
		{[]string{"audit"}, 2, "--base and --patched are required"},
		{[]string{"audit", "--base", "a", "--patched", "b", "--scope", "line"}, 2, "--scope must be func or file"},
		{[]string{"eval"}, 2, "exactly one BENCH_DIR"},
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		code := run(c.args, &stdout, &stderr)
		if code != c.code {
			t.Errorf("%v: exit %d, want %d (stderr %q)", c.args, code, c.code, stderr.String())
		}
		if !strings.Contains(stdout.String()+stderr.String(), c.out) {
			t.Errorf("%v: output lacks %q: %q %q", c.args, c.out, stdout.String(), stderr.String())
		}
	}
}
