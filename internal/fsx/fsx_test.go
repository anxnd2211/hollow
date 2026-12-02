package fsx

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestListAndCopyTree(t *testing.T) {
	src := t.TempDir()
	for _, f := range []string{"go.mod", "a/b.go", ".git/HEAD", "node_modules/x.js", "a/.hidden"} {
		if err := WriteFile(src, f, []byte(f)); err != nil {
			t.Fatal(err)
		}
	}
	files, err := ListFiles(src)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a/.hidden", "a/b.go", "go.mod"}; !reflect.DeepEqual(files, want) {
		t.Errorf("ListFiles = %v, want %v", files, want)
	}
	dst := filepath.Join(t.TempDir(), "copy")
	if err := CopyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dst, "a", "b.go"))
	if err != nil || string(data) != "a/b.go" {
		t.Errorf("copied file = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(dst, ".git")); !os.IsNotExist(err) {
		t.Error(".git was copied")
	}
	over := t.TempDir()
	if err := WriteFile(over, "a/b.go", []byte("new")); err != nil {
		t.Fatal(err)
	}
	if err := Overlay(over, dst, []string{"a/b.go"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dst, "a", "b.go")); string(data) != "new" {
		t.Errorf("overlay not applied: %q", data)
	}
}

func TestDirAndPkgArg(t *testing.T) {
	if Dir("a.go") != "." || Dir("x/y/a.go") != "x/y" {
		t.Error("Dir")
	}
	if PkgArg(".") != "." || PkgArg("x/y") != "./x/y" {
		t.Error("PkgArg")
	}
}
