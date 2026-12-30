package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Lucent-Snow/Komorebi/internal/playtest"
)

func testCopy(t *testing.T) (Runtime, Game) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".local", "plays", "abcdef123456")
	rt := Runtime{Data: filepath.Join(dir, "profile")}
	if err := os.MkdirAll(rt.Data, 0700); err != nil {
		t.Fatal(err)
	}
	if playtest.PreparedProfile(rt.Data) {
		t.Fatal("blocked the initial import")
	}
	put(t, dir, "case.json", `{"GameID":"book"}`)
	exe := put(t, dir, "game/Fiction/book.exe", "MZ")
	if !playtest.PreparedProfile(rt.Data) || playtest.PreparedProfile(filepath.Join(dir, "game")) {
		t.Fatal("prepared profile detection")
	}
	return rt, Game{ID: "book", Title: "Fiction", Mode: wine, Folder: filepath.Dir(exe), Executable: exe}
}

func TestTrialAssociationAndBackupStayInCopy(t *testing.T) {
	rt, g := testCopy(t)
	a := newApp(&Library{Version: schema, Games: []*Game{&g}}, rt)
	a.testProfile = true
	if err := rt.validateTrial(g); err != nil {
		t.Fatal(err)
	}
	external := t.TempDir()
	path := put(t, external, "saves/slot", "untouched")
	a.askFolder(g.ID)
	a.scan([]string{external}, "")
	if a.message != fixedTrial || a.busy != "" || a.scanJob != nil || a.removeGame(g.ID) || a.lib.game(g.ID) == nil {
		t.Fatal("changed the fixed association")
	}
	for _, k := range []string{"folder", "prefix", "alternate", "entry", "symlink"} {
		changed := g
		switch k {
		case "folder":
			changed.Folder = external
		case "prefix":
			changed.Prefix = external
		case "alternate":
			changed.Alternate = external
		case "entry":
			changed.ID = "other"
		case "symlink":
			if err := os.Rename(g.Folder, filepath.Join(filepath.Dir(rt.Data), "moved")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(external, g.Folder); err != nil {
				t.Fatal(err)
			}
		}
		if err := rt.validateTrial(changed); err == nil {
			t.Fatal("accepted", k)
		}
		a.message = ""
		a.backup(&changed, filepath.Dir(path))
		if a.message == "" || a.busy != "" || directory(filepath.Join(rt.Data, "Backups")) {
			t.Fatal("started a backup", k)
		}
	}
}
