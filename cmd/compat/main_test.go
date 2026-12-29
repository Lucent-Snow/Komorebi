package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Lucent-Snow/Komorebi/internal/compat"
)

func TestDemoAndScanPrivacy(t *testing.T) {
	out := new(bytes.Buffer)
	if err := run([]string{"demo"}, out); err != nil || !strings.Contains(out.String(), "候选 2") || strings.Count(out.String(), "未运行") != 2 {
		t.Fatal(err, out)
	}
	dir := filepath.Join(t.TempDir(), "private title")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "private.exe"), []byte("MZ"), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run([]string{"scan", dir}, out); err != nil || strings.Contains(out.String(), "private") {
		t.Fatal("disclosed private folder")
	}
	out.Reset()
	if err := run([]string{"scan", "-names", dir}, out); err != nil || !strings.Contains(out.String(), "private title") {
		t.Fatal("local labels missing")
	}
	out.Reset()
	if err := run([]string{"scan", filepath.Join(dir, "missing-private")}, out); err == nil || strings.Contains(err.Error()+out.String(), "private") {
		t.Fatal("unsafe error")
	}
}

func TestDryRunAndWrite(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("Mac evidence")
	}
	old := revision
	defer func() { revision = old }()
	revision = strings.Repeat("b", 40)
	dir := t.TempDir()
	folder := filepath.Join(dir, "fictional-private")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "example.exe"), []byte("MZ"), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-id", "bgm-999999999", "-edition", "trial", "-lang", "en", "-patch", "none", "-route", "scan"}
	out := new(bytes.Buffer)
	if err := report(dir, append(args, folder), out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "compat")); !os.IsNotExist(err) {
		t.Fatal("unexpected write")
	}
	if _, err := compat.Decode(out.Bytes()); err != nil || strings.Contains(out.String(), "fictional-private") {
		t.Fatal("privacy failure", err)
	}
	out.Reset()
	if err := report(dir, append(args, "-write", folder), out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, strings.TrimSpace(out.String()))); err != nil {
		t.Fatal(err)
	}
	if all, err := compat.ReadAll(dir); err != nil || len(all) != 1 || all[0].Summary() != "未运行" {
		t.Fatal("bad result", err)
	}
	if err := report(dir, append(args, "-pass", "title", folder), out); err == nil {
		t.Fatal("false pass")
	}
}
