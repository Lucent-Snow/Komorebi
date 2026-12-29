package playtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Lucent-Snow/Komorebi/internal/savepaths"
)

func newCase(t *testing.T, repo, id string) (string, string, Case) {
	t.Helper()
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
	return profile, game, c
}

func TestSessionIsolationAndLifecycle(t *testing.T) {
	repo := t.TempDir()
	const id = "abcd01234567"
	for _, bad := range []string{"", "..", "../../escape", "abcd0123456g"} {
		if _, err := privateDir(repo, bad, true); err == nil {
			t.Fail()
		}
	}
	profile, game, c := newCase(t, repo, id)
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

func TestOnlyLatestLaunchCanFinish(t *testing.T) {
	repo := t.TempDir()
	const id = "abcd01234567"
	profile, game, c := newCase(t, repo, id)
	other, _, _ := newCase(t, repo, "000000000000")
	run := func() Session {
		t.Helper()
		s, err := Start(profile, c.GameID, game, "core", false, false)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	first := run()
	if _, err := Start(profile, c.GameID, game, "wine", false, false); err == nil {
		t.Fatal("started a second route while a process could still be active")
	}
	if _, err := Start(profile, c.GameID, game, "core", false, false); err == nil {
		t.Fatal("replaced an unfinished session")
	}
	if pending, err := Pending(profile, c.GameID); err != nil || pending != first {
		t.Fatal(pending, err)
	}
	if err := first.Acknowledge(profile); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Evidence(repo, id, "native"); err == nil {
		t.Fatal("manual unlock produced evidence")
	}
	latest := run()
	if err := first.Acknowledge(profile); err == nil {
		t.Fatal("acknowledged a different session")
	}
	if err := first.Finish(profile, true); err == nil {
		t.Error("stale exit replaced a newer start")
	}
	if err := latest.Finish(other, true); err == nil {
		t.Error("exit written to a different profile")
	}
	if _, _, err := Evidence(repo, id, "native"); err == nil {
		t.Error("reported an unfinished launch")
	}
	if err := latest.Finish(profile, false); err != nil {
		t.Fatal(err)
	}
	if err := latest.Finish(profile, true); err == nil {
		t.Error("accepted a second exit")
	}
	if _, got, err := Evidence(repo, id, "native"); err != nil || got.State != "failed" {
		t.Fatal("lost the actual failure", err)
	}
}

func TestEvidenceChecksCaseAndRoute(t *testing.T) {
	repo := t.TempDir()
	const id = "abcd01234567"
	profile, _, c := newCase(t, repo, id)
	s := Session{GameID: c.GameID, Route: "wine", State: "ended"}
	if err := s.save(profile); err != nil {
		t.Fatal(err)
	}
	if _, got, err := Evidence(repo, id, "wine"); err != nil || got != s {
		t.Fatal("lost legacy session", err)
	}
	for _, invalid := range []Session{
		{GameID: c.GameID, Route: "wine", State: "ended", CaseID: "123456789abc", RunID: "another"},
		{GameID: c.GameID, Route: "wine", State: "ended", Extra: true},
		{GameID: c.GameID, Route: "native", State: "ended"},
	} {
		if err := invalid.save(profile); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Evidence(repo, id, invalid.Route); err == nil {
			t.Error("accepted a mismatched record")
		}
	}
}

func replaceWithLink(t *testing.T, path string) string {
	t.Helper()
	target := filepath.Join(t.TempDir(), "original")
	if err := os.Rename(path, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	return target
}

func TestStartRejectsReplacedPaths(t *testing.T) {
	for _, part := range []string{"game", "profile", "case.json", "game/fiction/savedata", "game/fiction/savedata/01.dat"} {
		t.Run(part, func(t *testing.T) {
			profile, game, c := newCase(t, t.TempDir(), "abcd01234567")
			save := filepath.Join(game, "savedata")
			if err := os.Mkdir(save, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(save, "01.dat"), []byte("save"), 0600); err != nil {
				t.Fatal(err)
			}
			replaceWithLink(t, filepath.Join(filepath.Dir(profile), part))
			if _, err := Start(profile, c.GameID, game, "core", false, false); err == nil {
				t.Error("accepted a link in the test copy")
			}
			if _, err := os.Stat(filepath.Join(profile, "native.json")); !os.IsNotExist(err) {
				t.Error("wrote an invalid start")
			}
		})
	}
}

func TestWineChecksNestedSaves(t *testing.T) {
	profile, game, c := newCase(t, t.TempDir(), "abcd01234567")
	if err := os.MkdirAll(filepath.Join(game, "game", "saves"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(game), ".DS_Store"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Start(profile, c.GameID, game, "wine", false, false); err != nil {
		t.Fatal("Finder metadata blocked the copy", err)
	}
	replaceWithLink(t, filepath.Join(game, "game"))
	if _, err := Start(profile, c.GameID, game, "wine", false, false); err == nil {
		t.Error("followed the parent of the save directory")
	}
}

func TestPlaytestChecksSaveVariants(t *testing.T) {
	for _, mode := range []string{"core", "wine"} {
		profile, game, c := newCase(t, t.TempDir(), "abcd01234567")
		dir := filepath.Join(game, "SaveData_CHS")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		slot := filepath.Join(dir, "slot.dat")
		if err := os.WriteFile(slot, []byte("save"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(slot, filepath.Join(t.TempDir(), "external")); err != nil {
			t.Fatal(err)
		}
		if _, err := Start(profile, c.GameID, game, mode, false, false); err == nil {
			t.Error("accepted a hard-linked slot", mode)
		}
		replaceWithLink(t, dir)
		if _, err := Start(profile, c.GameID, game, mode, false, false); err == nil {
			t.Error("accepted a linked localized save directory", mode)
		}
	}
}

func TestRelaunchChecksFreshSaveLocations(t *testing.T) {
	for _, mode := range []string{"core", "wine"} {
		for _, tc := range []struct{ dir, link string }{
			{"UsErDaTa", "directory"}, {"UserData", "file"}, {"UserData", "hard"},
			{"Save", "directory"}, {"Saves", "hard"}, {"GaMe/SaVeS", "file"},
		} {
			t.Run(mode+"/"+tc.dir+"/"+tc.link, func(t *testing.T) {
				profile, game, c := newCase(t, t.TempDir(), "abcd01234567")
				dir := filepath.Join(game, tc.dir)
				slot := filepath.Join(dir, "nested", "slot")
				if err := os.MkdirAll(filepath.Dir(slot), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(slot, []byte("new"), 0600); err != nil {
					t.Fatal(err)
				}
				first, err := Start(profile, c.GameID, game, mode, false, false)
				if err != nil {
					t.Fatal("blocked a local save", err)
				}
				if err := first.Finish(profile, true); err != nil {
					t.Fatal(err)
				}
				switch tc.link {
				case "directory":
					replaceWithLink(t, dir)
				case "file":
					replaceWithLink(t, slot)
				case "hard":
					if err := os.Link(slot, filepath.Join(t.TempDir(), "outside")); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := Start(profile, c.GameID, game, mode, false, false); err == nil {
					t.Fatal("accepted a link after the first launch")
				}
			})
		}
	}
}

func TestReplacedProfileAndEvidence(t *testing.T) {
	const id = "abcd01234567"
	repo := t.TempDir()
	profile, game, c := newCase(t, repo, id)
	s, err := Start(profile, c.GameID, game, "wine", false, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(profile, true); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(profile, "wine.json")
	original := replaceWithLink(t, record)
	if _, _, err := Evidence(repo, id, "wine"); err == nil {
		t.Error("used an external session as evidence")
	}
	if _, err := Start(profile, c.GameID, game, "core", false, false); err == nil {
		t.Error("started without checking the other route")
	}
	if err := os.Rename(original, record); err != nil {
		t.Fatal(err)
	}
	s, err = Start(profile, c.GameID, game, "core", false, false)
	if err != nil {
		t.Fatal(err)
	}
	target := replaceWithLink(t, profile)
	if err := s.Finish(profile, true); err == nil {
		t.Error("followed a replaced profile on exit")
	}
	if b, err := os.ReadFile(filepath.Join(target, "native.json")); err != nil || !strings.Contains(string(b), "running") {
		t.Error("changed an external record")
	}
}

func TestCloneSafety(t *testing.T) {
	dir := t.TempDir()
	plays := filepath.Join(dir, ".local", "plays")
	if err := savepaths.CheckDestination(plays, dir); err == nil {
		t.Fatal("accepted repository as source before creating test directories")
	}
	if err := cloneTree(dir, filepath.Join(dir, "child"), false); err == nil {
		t.Fatal("recursive target")
	}
	if err := os.Symlink(dir, filepath.Join(dir, "loop")); err != nil {
		t.Skip(err)
	}
	if err := cloneTree(dir, filepath.Join(t.TempDir(), "copy"), false); err == nil {
		t.Fatal("followed symlink")
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	if err := savepaths.CheckDestination(filepath.Join(t.TempDir(), "copy"), alias); err == nil {
		t.Fatal("accepted a symlink as the selected game root")
	}
	if err := cloneTree(dir, filepath.Join(alias, "nested"), false); err == nil {
		t.Fatal("recursive target through alias")
	}
	if _, err := os.Stat(filepath.Join(dir, "nested")); !os.IsNotExist(err) {
		t.Fatal("failed copy changed source")
	}
}

func TestFreshCloneLeavesOnlyEmptySaveRoots(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "copy")
	dirs := []string{"savedata", "SaveData_CHS", "savedata_cn", "savedata_jp", "Save", "Saves", "Game/SAVES", "UserData"}
	for _, name := range dirs {
		dir := filepath.Join(src, name, "nested")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "slot"), []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// No file requires cloning in this fixture, including on non-APFS hosts.
	if err := cloneTree(src, dst, true); err != nil {
		t.Fatal(err)
	}
	for _, name := range dirs {
		if entries, err := os.ReadDir(filepath.Join(dst, name)); err != nil || len(entries) != 0 {
			t.Fatalf("expected empty %s: %v", name, err)
		}
		if b, err := os.ReadFile(filepath.Join(src, name, "nested", "slot")); err != nil || string(b) != "old" {
			t.Fatal("source changed", name, err)
		}
	}
	slot := filepath.Join(dst, "savedata", "slot")
	if err := os.WriteFile(slot, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cloneTree(src, dst, true); err == nil {
		t.Fatal("reused an existing case")
	}
	if b, err := os.ReadFile(slot); err != nil || string(b) != "new" {
		t.Fatal("lost the new save", err)
	}
}

func TestFreshCloneRejectsLinkedSaveRoot(t *testing.T) {
	src := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(src, "savedata_chs")); err != nil {
		t.Fatal(err)
	}
	if err := cloneTree(src, filepath.Join(t.TempDir(), "copy"), true); err == nil {
		t.Fatal("treated a link as an empty save directory")
	}
}
