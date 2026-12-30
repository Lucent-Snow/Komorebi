package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRelinkInPlace(t *testing.T) {
	dir := canonical(t.TempDir())
	old := put(t, dir, "original.exe", "MZ")
	base := put(t, dir, "selected.pfs", "pf8")
	patch := put(t, dir, "extra.pfs", "pf8")
	g := discover([]string{old}).Items[0]
	g.Archive, g.ExtraArchive = base, patch
	g.Note, g.Seconds, g.Favorite = "进度", 123, true
	lib := Library{Version: schema, Games: []*Game{g}, History: []Play{{GameID: g.ID, Mode: wine, Seconds: 123}}}
	id := g.ID
	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	replacement := put(t, dir, "replacement.exe", "MZ")
	found := discover([]string{dir}).Items[0]
	if _, changed, err := lib.add(found, ""); err != nil || changed || !sameFile(g.Executable, old) {
		t.Fatal("implicit import replaced a chosen program", err)
	}
	linked, changed, err := lib.add(found, id)
	if err != nil || !changed || linked != g || !sameFile(g.Executable, replacement) || !g.files() {
		t.Fatal("explicit relink did not repair the missing program", err)
	}
	if g.Mode != wine || !sameFile(g.Archive, base) || !sameFile(g.ExtraArchive, patch) {
		t.Fatal("lost chosen route or archives")
	}
	if len(lib.Games) != 1 || g.ID != id || len(lib.History) != 1 || g.Note != "进度" || g.Seconds != 123 || !g.Favorite {
		t.Fatal("lost game metadata")
	}
	put(t, dir, "game.exe", "MZ")
	if err := os.Rename(base, filepath.Join(dir, "base.pfs")); err != nil {
		t.Fatal(err)
	}
	g.Mode = native
	found = discover([]string{dir}).Items[0]
	if _, changed, err := lib.add(found, id); err != nil || !changed || !g.files() || !sameFile(g.Executable, replacement) || !sameFile(g.ExtraArchive, patch) {
		t.Fatal("archive repair changed the valid program or patch", err)
	}
}

func TestRelinkPreservesDistinctSources(t *testing.T) {
	dir := canonical(t.TempDir())
	put(t, dir, "game.exe", "MZ")
	patch := put(t, dir, "extra.pfs", "pf8")
	g := discover([]string{dir}).Items[0]
	g.Archive, g.ExtraArchive = filepath.Join(dir, "missing.pfs"), patch
	lib := Library{Version: schema, Games: []*Game{g}}
	checkRejected := func() {
		t.Helper()
		before := *g
		found := discover([]string{dir}).Items[0]
		if _, changed, err := lib.add(found, g.ID); err == nil || changed || *g != before {
			t.Fatal("unsafe relink changed the association", err)
		}
	}
	// The only remaining archive is a patch, not a replacement base.
	checkRejected()
	// A missing separate installation must not switch to the default Wine prefix.
	g.Archive = put(t, dir, "game.pfs", "pf8")
	g.Alternate, g.Prefix, g.Mode = t.TempDir(), t.TempDir(), wine
	g.Executable = filepath.Join(g.Alternate, "game.exe")
	checkRejected()
}
