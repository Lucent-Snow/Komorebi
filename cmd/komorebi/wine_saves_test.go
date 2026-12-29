package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestDefaultWineSaveCandidates(t *testing.T) {
	r, g := wineFixture(t)
	users := filepath.Join(r.Data, "Wine", "default", "drive_c", "users")
	save := func(user, studio, name, sub, slot string) string {
		p := filepath.Join(users, user, "AppData", "Roaming", studio, name, sub)
		put(t, p, slot, studio)
		return p
	}
	title := stem(g.Executable)
	first := save("One", "A", title, "savedata", "slot.ksd")
	second := save("Two", "B", title, "SaveData_CHS", "slot.KSD")
	save("One", "A", title+" II", "savedata", "other.ksd")
	save("One", "A", title, "cache", "unrelated.ksd")
	save("One", "A", title, "savedata_ja", "image.bmp")
	save("One", "C", "game", "savedata", "generic.ksd")
	if got := r.saveDirs(g); !slices.Equal(got, []string{first, second}) {
		t.Fatal(got)
	}
	if got := roamingSaves(users, "Game", ""); len(got) > 0 {
		t.Fatal("generic executable matched", got)
	}
	g.Brand = "A"
	if got := r.saveDirs(g); !slices.Equal(got, []string{first}) {
		t.Fatal("publisher selection", got)
	}
	if _, err := r.backup(g, time.Now()); err == nil {
		t.Fatal("selected inferred save without a user choice")
	}
	path, err := r.backupAt(g, first, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	checkBackup(t, path, "slot.ksd", "A")
	if _, err := r.backupAt(g, second, time.Now()); err == nil {
		t.Fatal("backed up a stale choice")
	}
	g.Brand = ""
	local := filepath.Join(g.Folder, "savedata")
	put(t, local, "local.dat", "sample")
	if got := r.saveDirs(g); !slices.Equal(got, []string{local, first, second}) {
		t.Fatal("lost save source", got)
	}
	g.Mode = native
	if got := r.saveDirs(g); !slices.Equal(got, []string{local}) {
		t.Fatal("mixed in a Wine save", got)
	}
	g.Mode, g.Prefix = wine, t.TempDir()
	if got := r.saveDirs(g); !slices.Equal(got, []string{local}) {
		t.Fatal("searched unrelated prefix", got)
	}
}

func TestDefaultWineSaveMenu(t *testing.T) {
	r, g := wineFixture(t)
	dir := filepath.Join(r.Data, "Wine", "default", "drive_c", "users", "Guest", "AppData", "Roaming", "Studio", stem(g.Executable), "savedata")
	put(t, dir, "slot.ksd", "sample")
	a := newApp(&Library{Version: schema, Games: []*Game{&g}}, r)
	tt := ui.NewTester(a.view, 920, 625)
	navClick(t, tt, "游戏详情")
	navClick(t, tt, "存档")
	if !slices.Contains(tt.Menu(), "1 · Wine · Guest · Studio · savedata") || slices.Contains(tt.Menu(), "备份为 ZIP") {
		t.Fatal("did not identify the inferred save before backup", tt.Menu())
	}
}

func TestDefaultWineSaveRechecksLinks(t *testing.T) {
	r, g := wineFixture(t)
	dir := filepath.Join(r.Data, "Wine", "default", "drive_c", "users", "Guest", "AppData", "Roaming", "Studio", stem(g.Executable), "savedata")
	slot := put(t, dir, "slot.ksd", "sample")
	if !slices.Contains(r.saveDirs(g), dir) {
		t.Fatal("missing initial selection")
	}
	alias := filepath.Join(t.TempDir(), "alias.ksd")
	if err := os.Link(slot, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := r.backupAt(g, dir, time.Now()); err == nil {
		t.Fatal("hard-linked marker accepted")
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{slot, dir, filepath.Dir(dir), filepath.Dir(filepath.Dir(dir)), filepath.Join(r.Data, "Wine")} {
		if err := os.Rename(path, path+".moved"); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path+".moved", path); err != nil {
			t.Fatal(err)
		}
		if _, err := r.backupAt(g, dir, time.Now()); err == nil || directory(filepath.Join(r.Data, "Backups")) {
			t.Fatal("followed a link after selection")
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".moved", path); err != nil {
			t.Fatal(err)
		}
	}
}
