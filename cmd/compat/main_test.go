package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Lucent-Snow/Komorebi/internal/compat"
	"github.com/Lucent-Snow/Komorebi/internal/playtest"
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

func TestPrepareFreshFlags(t *testing.T) {
	out := new(bytes.Buffer)
	usage(out)
	if !strings.Contains(out.String(), "prepare [-fresh]") || !strings.Contains(out.String(), "UserData") {
		t.Fatal("missing fresh-copy scope in help")
	}
	t.Chdir(t.TempDir())
	if err := os.WriteFile("go.mod", []byte("module github.com/Lucent-Snow/Komorebi\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"-fresh"}, {"-fresh", ""}, {"-fresh", "one", "two"}, {"one", "-fresh"}, {"-unknown", "one"}} {
		if err := run(append([]string{"prepare"}, args...), out); err != badArgs {
			t.Fatal("accepted invalid arguments", args, err)
		}
	}
	for _, args := range [][]string{{"one"}, {"-fresh", "one"}, {"-fresh", "--", "-one"}} {
		// The empty repository has no application, so a valid request stops
		// at the platform or bundle check before it can create a case.
		if err := run(append([]string{"prepare"}, args...), out); err == nil || err == badArgs {
			t.Fatal("unexpected argument handling", args, err)
		}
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

// The launcher writes private, route-specific records. Only measured settings
// and explicitly declared observations may cross into the public JSON.
func TestSessionToReport(t *testing.T) {
	repo := t.TempDir()
	t.Chdir(repo)
	if err := os.WriteFile("go.mod", []byte("module github.com/Lucent-Snow/Komorebi\n"), 0600); err != nil {
		t.Fatal(err)
	}
	const id = "fafafafacafe"
	dir := filepath.Join(repo, ".local", "plays", id)
	game, profile := filepath.Join(dir, "game", "私有目录"), filepath.Join(dir, "profile")
	for _, folder := range []string{game, profile} {
		if err := os.MkdirAll(folder, 0700); err != nil {
			t.Fatal(err)
		}
	}
	c := playtest.Case{Revision: strings.Repeat("c", 40), MacOS: "15.5", Arch: "arm64", Engine: "artemis-pf8", Probe: "recognized", GameID: "private-id"}
	data, _ := json.Marshal(c)
	if err := os.WriteFile(filepath.Join(dir, "case.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	invoke := func(route string, extra ...string) (string, error) {
		t.Helper()
		args := []string{"report", "-id", "v999999999", "-lang", "en", "-patch", "none", "-edition", "trial", "-route", route}
		args = append(args, extra...)
		out := new(bytes.Buffer)
		err := run(append(args, id), out)
		if strings.Contains(out.String(), id) || strings.Contains(out.String(), c.GameID) || strings.Contains(out.String(), "私有目录") || strings.Contains(out.String(), repo) {
			t.Fatal("private case data leaked")
		}
		return out.String(), err
	}
	if _, err := invoke("native", "-pass", "title"); err == nil {
		t.Fatal("unobserved case")
	}
	native, err := playtest.Start(profile, c.GameID, game, "core", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := invoke("native", "-pass", "title"); err == nil {
		t.Fatal("running session counted")
	}
	if err = native.Finish(profile, true); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke("wine", "-wine-version", "10.0", "-pass", "title"); err == nil {
		t.Fatal("native result applied to wine")
	}
	w, err := playtest.Start(profile, c.GameID, game, "wine", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Finish(profile, false); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke("wine", "-wine-version", "10.0", "-pass", "title"); err == nil {
		t.Fatal("failed attempt counted as success")
	}
	if _, err := invoke("wine", "-wine-version", "10.0", "-fail", "title", "-issue", "startup", "-write"); err != nil {
		t.Fatal(err)
	}
	preview, err := invoke("native", "-pass", "title,story")
	if err != nil {
		t.Fatal(err)
	}
	r, err := compat.Decode([]byte(preview))
	if err != nil || r.Scale != 2 || r.Wine != "" || r.Revision != c.Revision || r.Arch != c.Arch || r.Checks["audio"] != compat.Unknown {
		t.Fatal(err, r)
	}
	if _, err := invoke("native", "-pass", "title,story", "-write"); err != nil {
		t.Fatal(err)
	}
	all, err := compat.ReadAll(repo)
	if err != nil || len(all) != 2 {
		t.Fatal(err)
	}
	for _, r := range all {
		if r.Route == "wine" && (r.Scale != 0 || r.Wine != "10.0" || r.Evidence != "attempt" || r.Summary() != "有失败项") {
			t.Fatal(r)
		}
	}
	out := new(bytes.Buffer)
	if err := run([]string{"matrix"}, out); err != nil || !strings.Contains(out.String(), "wine 10.0") || !strings.Contains(out.String(), "native 2×") {
		t.Fatal(err, out)
	}
}
