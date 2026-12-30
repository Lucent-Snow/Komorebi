package main

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRelinkDraftDuringBatchImport(t *testing.T) {
	dir := canonical(t.TempDir())
	g := newGame(works[0])
	a := newApp(&Library{Version: schema, Games: []*Game{g}}, Runtime{Data: dir})
	exe := put(t, dir, "book/ocean.exe", "MZ")
	cover := put(t, dir, "book/cover.jpg", "image")
	put(t, dir, "book/banner.jpg", "image")
	banner := put(t, dir, "custom.jpg", "image")
	a.openSheet("edit", g)
	a.draft.Note, a.draft.Title, a.draft.Banner = "未保存的笔记", "自定标题", banner
	a.integrate(discover([]string{put(t, dir, "other/game.exe", "MZ"), exe}), "")
	if !a.sheetOpen || a.sheet != "edit" || a.draft.Folder != g.Folder || g.Note != "" {
		t.Fatal("import closed or committed the draft, or left the old folder")
	}
	a.apply()
	saved, err := loadLibrary(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := saved.game(g.ID)
	if got == nil || got.Executable != exe || got.Cover != cover || got.Banner != banner ||
		got.Note != "未保存的笔记" || got.Title != "自定标题" || !got.files() {
		t.Fatal("saving metadata lost the association or manual changes")
	}
}

func TestRelinkDraftMovesNativeFiles(t *testing.T) {
	dir := canonical(t.TempDir())
	g := discover([]string{put(t, dir, "old/windbell.pfs", "pf8")}).Items[0]
	a := newApp(&Library{Version: schema, Games: []*Game{g}}, Runtime{Data: dir})
	a.openSheet("render", g)
	a.draft.ExtraArchive = put(t, dir, "old/extra.pfs", "pf8")
	a.draft.DoubleResolution = true
	base := put(t, dir, "new/windbell.pfs", "pf8")
	a.integrate(discover([]string{base}), g.ID)
	tt := ui.NewTester(a.view, 920, 625)
	if err := tt.Click("保存更改"); err != nil {
		t.Fatal(err)
	}
	if g.Archive != base || g.ExtraArchive != "" || !g.DoubleResolution {
		t.Fatal("stale archive or lost resolution after moving the folder")
	}
}

func TestRelinkDraftInPlace(t *testing.T) {
	dir := canonical(t.TempDir())
	exe := put(t, dir, "book/game.exe", "MZ")
	custom := put(t, dir, "book/other.exe", "MZ")
	for _, want := range []string{exe, custom} {
		g := discover([]string{exe}).Items[0]
		g.Executable = filepath.Join(g.Folder, "missing.exe")
		a := newApp(&Library{Version: schema, Games: []*Game{g}}, Runtime{Data: put(t, dir, "blocked", "file")})
		a.openSheet("edit", g)
		if want == custom {
			a.draft.Executable = custom
		}
		before := a.draft
		a.integrate(discover([]string{exe}), g.ID)
		if a.draft != before || g.Executable == exe {
			t.Fatal("failed import changed the draft or library")
		}
		a.rt.Data = dir
		a.integrate(discover([]string{exe}), g.ID)
		a.apply()
		if g.Executable != want {
			t.Fatal("lost the repair or an explicit same-folder selection")
		}
	}
}
