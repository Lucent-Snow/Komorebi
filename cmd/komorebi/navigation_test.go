package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func navigationFixture(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	book, local := newGame(works[0]), newGame(works[1])
	local.Folder, local.Favorite = dir, true
	local.Mode, local.Archive = native, put(t, dir, "fiction.pfs", "pf8")
	l := &Library{Version: schema, Games: []*Game{book, local}}
	l.finish(local.ID, native, time.Unix(100, 0), time.Minute)
	l.finish(local.ID, native, time.Unix(200, 0), time.Minute)
	return newApp(l, Runtime{Data: dir})
}

func navClick(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if err := tt.Click(name); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func TestSidebarNavigation(t *testing.T) {
	a := navigationFixture(t)
	if got, want := a.sidebarCounts(), (navCounts{2, 1, 2, 1, 1, 0, 1, 0, 0}); got != want {
		t.Fatalf("counts %v, want %v", got, want)
	}
	tt := ui.NewTester(a.view, 920, 625)
	for i, item := range navigation {
		navClick(t, tt, item.title)
		if a.page != item.key {
			t.Fatalf("click %s opened %s", item.key, a.page)
		}
		info, ok := tt.Access(item.title)
		if !ok || info.Current != ui.CurrentPage || info.KeyShortcuts == "" {
			t.Fatalf("missing active page or shortcut for %s: %+v", item.key, info)
		}
		tt.Key(ui.Cmd, ui.Key1)
		tt.Key(ui.Cmd, ui.Key1+ui.Key(i))
		if a.page != item.key {
			t.Fatalf("shortcut for %s opened %s", item.key, a.page)
		}
	}
	navClick(t, tt, "切换深色外观")
	navClick(t, tt, "未分类")
	navClick(t, tt, "偏好设置")
	if !a.lib.Night || !a.sheetOpen || a.sheet != "settings" {
		t.Fatal("bottom controls unreachable in minimum window")
	}
	tt.Key(0, ui.KeyEscape)
	tt.SetSize(1440, 900)
	navClick(t, tt, "切换浅色外观")
	navClick(t, tt, "未分类")
	navClick(t, tt, "详情 · "+a.lib.Games[0].Title)
	navClick(t, tt, "想玩")
	navClick(t, tt, "关闭")
	got := a.sidebarCounts()
	if a.lib.Night || got[navProgress] != 0 || got[navProgress+1] != 1 {
		t.Fatal("progress or appearance did not update", got)
	}
}

func TestScopedSearchShortcuts(t *testing.T) {
	a := navigationFixture(t)
	tt := ui.NewTester(a.view, 920, 625)
	navClick(t, tt, "仅显示本机游戏")
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("O")
	tt.Type("cean")
	if a.query != "Ocean" || !a.lib.InstalledOnly || !tt.Focused("搜索游戏") {
		t.Fatalf("search lost input: %q, local=%t", a.query, a.lib.InstalledOnly)
	}
	navClick(t, tt, "仅显示本机游戏")
	if a.query != "Ocean" || a.lib.InstalledOnly {
		t.Fatal("removing the local filter changed the search")
	}
	navClick(t, tt, "仅显示本机游戏")
	navClick(t, tt, "搜索整个游戏库")
	if a.query != "Ocean" || a.lib.InstalledOnly || !tt.Focused("搜索游戏") {
		t.Fatalf("broaden search: %q, local=%t", a.query, a.lib.InstalledOnly)
	}
	tt.Key(0, ui.KeyEnter)
	if !a.sheetOpen || a.sheet != "detail" || a.selected != a.lib.Games[0].ID {
		t.Fatal("Return should open the single result's details")
	}
	tt.Key(ui.Cmd, ui.Key2)
	tt.Key(0, ui.KeyEscape)
	if a.page != "library" || a.query != "Ocean" || a.sheetOpen {
		t.Fatal("dialog did not isolate its shortcuts")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("wind")
	if a.query != "wind" {
		t.Fatalf("repeat find should replace the existing text, got %q", a.query)
	}
	tt.Key(0, ui.KeyEscape)
	if a.query != "" {
		t.Fatal("Escape did not clear the query")
	}
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("2026")
	tt.Key(0, ui.KeyEnter)
	if a.sheetOpen {
		t.Fatal("Return should not pick between multiple results")
	}
	tt.Key(ui.Cmd, ui.Key2)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("Ocean")
	tt.Key(ui.Cmd|ui.Shift, ui.KeyF)
	if a.page != "library" || a.query != "Ocean" || !tt.Focused("搜索游戏") {
		t.Fatal("global search did not preserve the scoped query")
	}
}

func TestShelfLayoutAndSort(t *testing.T) {
	for _, w := range []float32{920, 1130, 1230, 1440} {
		regular, compact := dimensions(w, 625, false), dimensions(w, 625, true)
		if compact.card >= regular.card || compact.cols <= regular.cols {
			t.Fatalf("compact view is not denser at width %v", w)
		}
	}
	a := navigationFixture(t)
	tt := ui.NewTester(a.view, 920, 625)
	navClick(t, tt, "紧凑网格")
	if a.lib.List || !a.lib.Compact {
		t.Fatal("compact view was not selected")
	}
	navClick(t, tt, "列表视图")
	navClick(t, tt, "排序方式")
	if err := tt.ChooseMenuItem("游玩时长"); err != nil {
		t.Fatal(err)
	}
	lib, err := loadLibrary(a.rt.Data)
	if err != nil || !lib.List || !lib.Compact || sorts[lib.Sort] != "游玩时长" {
		t.Fatalf("lost shelf preferences: %+v %v", lib, err)
	}
	navClick(t, tt, "封面网格")
	if a.lib.List || a.lib.Compact {
		t.Fatal("regular view was not restored")
	}
}
