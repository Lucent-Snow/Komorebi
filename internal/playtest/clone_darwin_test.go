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
	if err := cloneTree(src, dst, false); err != nil {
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

func TestFreshAPFSCloneKeepsOtherData(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src, dst := filepath.Join(dir, "original"), filepath.Join(dir, "copy")
	keep := []string{"data/a", "game/script", "assets/Save/a", "assets/UserData/a", "savedata_assets/a"}
	for _, name := range append(keep, "game/saves/slot") {
		path := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("example"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := cloneTree(src, dst, true); err != nil {
		t.Fatal(err)
	}
	for _, name := range keep {
		if b, err := os.ReadFile(filepath.Join(dst, name)); err != nil || string(b) != "example" {
			t.Fatal("lost game data", name, err)
		}
	}
	if entries, err := os.ReadDir(filepath.Join(dst, "game", "saves")); err != nil || len(entries) != 0 {
		t.Fatal("expected an empty save directory", err)
	}
}
