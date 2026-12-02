// Package fsx holds the small file-tree helpers Hollow needs: listing a
// module tree, copying it into a scratch workspace and laying overlay files
// on top of a copy.
package fsx

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// SkipDir reports whether a directory with this base name is never copied or
// diffed: version-control metadata and dependency caches.
func SkipDir(name string) bool {
	switch name {
	case ".git", ".hg", ".svn", ".bzr", "node_modules", ".hollow", ".idea", ".vscode":
		return true
	}
	return false
}

// ListFiles returns the slash-separated paths, relative to root, of every
// regular file under root, sorted. Symlinks and skipped directories are
// ignored.
func ListFiles(root string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != root && SkipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(out)
	return out, err
}

// CopyTree copies every regular file under src into dst, creating dst and
// any parent directories. Existing files in dst are overwritten.
func CopyTree(src, dst string) error {
	files, err := ListFiles(src)
	if err != nil {
		return fmt.Errorf("list %s: %w", src, err)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, rel := range files {
		if err := CopyFile(filepath.Join(src, filepath.FromSlash(rel)), filepath.Join(dst, filepath.FromSlash(rel))); err != nil {
			return err
		}
	}
	return nil
}

// CopyFile copies one file, creating the destination directory.
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// WriteFile writes data to root/rel (rel is slash-separated), creating
// parent directories.
func WriteFile(root, rel string, data []byte) error {
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// Overlay copies the listed files (slash-separated, relative to srcRoot)
// from srcRoot into dstRoot at the same relative paths.
func Overlay(srcRoot, dstRoot string, rels []string) error {
	for _, rel := range rels {
		if err := CopyFile(filepath.Join(srcRoot, filepath.FromSlash(rel)), filepath.Join(dstRoot, filepath.FromSlash(rel))); err != nil {
			return err
		}
	}
	return nil
}

// Dir returns the slash-separated directory of a slash-separated path, using
// "." for the root.
func Dir(rel string) string {
	d := path.Dir(rel)
	if d == "" {
		return "."
	}
	return d
}

// PkgArg turns a slash-separated module-relative directory into a go command
// package argument ("." -> "./.", "a/b" -> "./a/b").
func PkgArg(dir string) string {
	if dir == "." || dir == "" {
		return "."
	}
	return "./" + strings.TrimPrefix(dir, "./")
}
