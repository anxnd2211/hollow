package gotest

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// CoverBlock is one line of a coverage profile.
type CoverBlock struct {
	File      string // import-path-qualified file, e.g. example.com/p/a.go
	StartLine int
	StartCol  int
	EndLine   int
	EndCol    int
	NumStmt   int
	Count     int
}

// ParseCoverProfile parses the text produced by -coverprofile. Blocks that
// appear several times (one per test binary with -coverpkg) are merged by
// summing counts.
func ParseCoverProfile(r io.Reader) ([]CoverBlock, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	type key struct {
		file           string
		sl, sc, el, ec int
	}
	idx := map[key]int{}
	var out []CoverBlock
	first := true
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if first {
			first = false
			if strings.HasPrefix(line, "mode:") {
				continue
			}
		}
		// file:sl.sc,el.ec numStmt count ; the file may contain ':'.
		colon := strings.LastIndex(line, ":")
		if colon < 0 {
			return nil, fmt.Errorf("cover profile: bad line %q", line)
		}
		file, rest := line[:colon], line[colon+1:]
		fields := strings.Fields(rest)
		if len(fields) != 3 {
			return nil, fmt.Errorf("cover profile: bad line %q", line)
		}
		var b CoverBlock
		b.File = file
		if _, err := fmt.Sscanf(fields[0], "%d.%d,%d.%d", &b.StartLine, &b.StartCol, &b.EndLine, &b.EndCol); err != nil {
			return nil, fmt.Errorf("cover profile: bad range in %q: %v", line, err)
		}
		var err error
		if b.NumStmt, err = strconv.Atoi(fields[1]); err != nil {
			return nil, fmt.Errorf("cover profile: bad statement count in %q", line)
		}
		if b.Count, err = strconv.Atoi(fields[2]); err != nil {
			return nil, fmt.Errorf("cover profile: bad count in %q", line)
		}
		k := key{b.File, b.StartLine, b.StartCol, b.EndLine, b.EndCol}
		if i, ok := idx[k]; ok {
			out[i].Count += b.Count
			continue
		}
		idx[k] = len(out)
		out = append(out, b)
	}
	return out, sc.Err()
}

// CoveredLines returns, for file (import-path-qualified), the set of lines
// lying inside at least one executed block.
func CoveredLines(blocks []CoverBlock, file string) map[int]bool {
	out := map[int]bool{}
	for _, b := range blocks {
		if b.File != file || b.Count == 0 {
			continue
		}
		for l := b.StartLine; l <= b.EndLine; l++ {
			out[l] = true
		}
	}
	return out
}

// InstrumentedLines returns the set of lines lying inside any block of file,
// executed or not; lines outside every block carry no statement.
func InstrumentedLines(blocks []CoverBlock, file string) map[int]bool {
	out := map[int]bool{}
	for _, b := range blocks {
		if b.File != file {
			continue
		}
		for l := b.StartLine; l <= b.EndLine; l++ {
			out[l] = true
		}
	}
	return out
}
