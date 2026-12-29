//go:build darwin && arm64 && cgo

package playtest

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestPlaceholderDirectory(t *testing.T) {
	info, err := os.Lstat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Set SF_DATALESS only on the in-memory metadata, never on disk.
	info.Sys().(*syscall.Stat_t).Flags |= 0x40000000
	if checkEntry(fs.FileInfoToDirEntry(info)) == nil {
		t.Fatal("accepted a cloud placeholder")
	}
}

func TestAPFSCloneKeepsSource(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src, dst := filepath.Join(dir, "original"), filepath.Join(dir, "copy")
	if err := os.MkdirAll(filepath.Join(src, "savedata"), 0700); err != nil {
		t.Fatal(err)
	}
	save := filepath.Join("savedata", "01.dat")
	if err := os.WriteFile(filepath.Join(src, save), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cloneTree(src, dst); err != nil {
		t.Fatal(err)
	}
	copy, err := os.ReadFile(filepath.Join(dst, save))
	if err != nil || string(copy) != "original" {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, save), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(filepath.Join(src, save))
	if err != nil || string(old) != "original" {
		t.Fatal("source changed")
	}
}
