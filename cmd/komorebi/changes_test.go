package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFailedChangesKeepLibraryAndSheet(t *testing.T) {
	for _, tc := range []struct{ kind, button string }{{"remove", "确认移除"}, {"detach", "确认解除"}, {"edit", "保存更改"}} {
		t.Run(tc.kind, func(t *testing.T) {
			dir := t.TempDir()
			g := discover([]string{put(t, dir, "Game/game.exe", "MZ")}).Items[0]
			other := newGame(works[0])
			l := &Library{Version: schema, Games: []*Game{g, other}, Pinned: g.ID, History: []Play{{GameID: g.ID, Start: 1}, {GameID: other.ID, Start: 2}}}
			a := newApp(l, Runtime{Data: put(t, dir, "file", "read only")})
			a.openSheet(tc.kind, g)
			old := *g
			a.draft.Title = "新的标题"
			tt := ui.NewTester(a.view, 920, 625)
			if e := tt.Click(tc.button); e != nil {
				t.Fatal(e)
			}
			if !a.sheetOpen || a.sheet != tc.kind || len(l.Games) != 2 || l.Games[0] != g || *g != old || len(l.History) != 2 || l.History[0].GameID != g.ID || l.Pinned != g.ID || !a.ready[g.ID] {
				t.Fatal("failed save changed the open library")
			}
			a.rt.Data = dir
			if e := tt.Click(tc.button); e != nil {
				t.Fatal(e)
			}
			saved, e := loadLibrary(dir)
			if e != nil {
				t.Fatal(e)
			}
			switch tc.kind {
			case "remove":
				if len(saved.Games) != 1 || saved.Pinned != "" || len(saved.History) != 1 {
					t.Fatal("retry removal failed")
				}
			case "detach":
				if saved.Games[0].Folder != "" || a.ready[g.ID] {
					t.Fatal("retry detach failed")
				}
			case "edit":
				if saved.Games[0].Title != "新的标题" {
					t.Fatal("draft lost")
				}
			}
		})
	}
}

func TestImportPreservesSelectionAndDraft(t *testing.T) {
	dir := t.TempDir()
	first := put(t, dir, "first/fiction.exe", "MZ")
	second := put(t, dir, "second/windbell.exe", "MZ")
	g := discover([]string{first}).Items[0]
	l := &Library{Version: schema, Games: []*Game{g}, InstalledOnly: true}
	a := newApp(l, Runtime{Data: dir})
	a.page = "fav"
	a.query = "focus"
	a.integrate(discover([]string{first}), "")
	if a.page != "fav" || a.query != "focus" || !l.InstalledOnly || l.Featured != "" || regular(filepath.Join(dir, "library.json")) {
		t.Fatal("duplicate import changed the shelf")
	}
	a.openSheet("edit", g)
	a.draft.Title = "尚未保存"
	a.integrate(discover([]string{first, second}), "")
	if !a.sheetOpen || a.sheet != "edit" || a.draft.Title != "尚未保存" || len(l.Games) != 2 || a.query != "focus" {
		t.Fatal("background scan overwrote the current sheet")
	}
	a.rt.Data = put(t, dir, "block", "file")
	a.integrate(discover([]string{put(t, dir, "third/another.exe", "MZ")}), "")
	if len(l.Games) != 2 || !strings.Contains(a.message, "无法写入") {
		t.Fatal("partially added an unsaved scan")
	}
}

func TestPinnedHeroAndInvalidation(t *testing.T) {
	dir := t.TempDir()
	g1 := newGame(works[0])
	g2 := newGame(works[1])
	g2.Folder = filepath.Join(dir, "fixture")
	l := &Library{Version: schema, Games: []*Game{g2, g1}, Featured: g2.ID}
	a := newApp(l, Runtime{Data: dir})
	a.feature(g1)
	l.finish(g2.ID, native, time.Now(), time.Second)
	a.persist()
	if a.featuredGame(a.shelfRows()) != g1 {
		t.Fatal("play history overrode a pinned game")
	}
	a.feature(g1)
	if a.featuredGame(a.shelfRows()) != g2 {
		t.Fatal("recent game not restored")
	}
	a.page = "fav"
	if len(a.shelfRows()) != 0 {
		t.Fatal("expected empty")
	}
	a.favorite(g1)
	if rows := a.shelfRows(); len(rows) != 1 || rows[0] != g1 || a.results.counts[navFavorites] != 1 {
		t.Fatal("favorite stale")
	}
	if err := os.Mkdir(g2.Folder, 0700); err != nil {
		t.Fatal(err)
	}
	a.page = "local"
	if len(a.shelfRows()) != 0 {
		t.Fatal("unexpected local entry")
	}
	a.refresh()
	if len(a.shelfRows()) != 1 {
		t.Fatal("focus did not refresh local files")
	}
}
