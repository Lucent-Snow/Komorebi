package playtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionIsolationAndLifecycle(t *testing.T) {
	repo := t.TempDir()
	const id = "abcd01234567"
	for _, bad := range []string{"", "..", "../../escape", "abcd0123456g"} {
		if _, err := privateDir(repo, bad, true); err == nil {
			t.Fail()
		}
	}
	dir, err := privateDir(repo, id, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := privateDir(repo, id, true); err == nil {
		t.Fatal("overwrote a test case")
	}
	profile, game := filepath.Join(dir, "profile"), filepath.Join(dir, "game", "fiction")
	for _, d := range []string{profile, game} {
		if err := os.MkdirAll(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	c := Case{Revision: strings.Repeat("a", 40), MacOS: "15.3", Arch: "arm64", Engine: "artemis-pf8", Probe: "recognized", GameID: "fictional"}
	b, _ := json.Marshal(c)
	if err := os.WriteFile(filepath.Join(dir, "case.json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Evidence(repo, id, "native"); err == nil {
		t.Fatal("unobserved session")
	}
	if _, err := Start(profile, c.GameID, repo, "core", false, false); err == nil {
		t.Fatal("accepted different folder")
	}
	if _, err := Start(profile, "another", game, "core", false, false); err == nil {
		t.Fatal("accepted different game")
	}
	s, err := Start(profile, c.GameID, game, "core", true, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Evidence(repo, id, "native"); err == nil {
		t.Fatal("recorded a running process as complete")
	}
	if err = s.Finish(profile, true); err != nil {
		t.Fatal(err)
	}
	w, err := Start(profile, c.GameID, game, "wine", true, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = w.Finish(profile, false); err != nil {
		t.Fatal(err)
	}
	_, a, err := Evidence(repo, id, "native")
	if err != nil || a.Scale != 2 || !a.Extra || a.State != "ended" {
		t.Fatal(a, err)
	}
	_, b2, err := Evidence(repo, id, "wine")
	if err != nil || b2.Scale != 0 || b2.Extra || b2.State != "failed" {
		t.Fatal(b2, err)
	}
}

func TestCloneSafety(t *testing.T) {
	dir := t.TempDir()
	if err := cloneTree(dir, filepath.Join(dir, "child")); err == nil {
		t.Fatal("recursive target")
	}
	if err := os.Symlink(dir, filepath.Join(dir, "loop")); err != nil {
		t.Skip(err)
	}
	if err := cloneTree(dir, filepath.Join(t.TempDir(), "copy")); err == nil {
		t.Fatal("followed symlink")
	}
}
