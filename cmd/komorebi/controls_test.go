package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSaveMenuSelectsOneDirectory(t *testing.T) {
	a := navigationFixture(t)
	g := a.lib.Games[1]
	put(t, g.Folder, "savedata/a.dat", "test")
	tt := ui.NewTester(a.view, 920, 625)
	navClick(t, tt, "游戏详情")
	navClick(t, tt, "存档")
	if !slices.Contains(tt.Menu(), "备份为 ZIP") {
		t.Fatal("single save folder needs no extra menu", tt.Menu())
	}
	tt.CloseMenu()
	put(t, g.Folder, "savedata_chs/b.dat", "test")
	a.active = &playing{ID: g.ID, Mode: native}
	navClick(t, tt, "存档")
	options := tt.Menu()
	if !slices.Contains(options, "1 · savedata") || !slices.Contains(options, "2 · savedata_chs") || slices.Contains(options, "备份为 ZIP") {
		t.Fatal("ambiguous save locations", options)
	}
	if err := tt.ChooseMenuItem("2 · savedata_chs", "备份为 ZIP"); err == nil || a.busy != "" {
		t.Fatal("must not back up a running game")
	}
	tt.CloseMenu()
	g.Mode, g.Prefix = wine, t.TempDir()
	path := filepath.Join(g.Prefix, "drive_c", "users", "Guest", "AppData", "Roaming", "Studio", "Title")
	if got := g.saveLabel(path); got != "Wine · Guest · Title" {
		t.Fatal(got)
	}
}

func TestWineRegionAndScanControls(t *testing.T) {
	dir := t.TempDir()
	g := newGame(works[0])
	g.Folder, g.Mode = dir, wine
	g.Executable = put(t, dir, strings.Repeat("Windbell_", 15)+"jp.exe", "MZ")
	bin := put(t, dir, "wine", "fixture")
	if err := os.Chmod(bin, 0700); err != nil {
		t.Fatal(err)
	}
	a := newApp(&Library{Version: schema, Games: []*Game{g}, WinePath: bin}, Runtime{Data: dir})
	tt := ui.NewTester(a.view, 920, 625)
	check := func(name string) {
		t.Helper()
		if b, ok := tt.Find(name); !ok || b.X < 0 || b.Y < 0 || b.H < 24 || b.X+b.W > 920 || b.Y+b.H > 625 {
			t.Fatalf("%s is clipped: %+v", name, b)
		}
	}
	tt.Frame()
	check("开始游戏 · " + g.Title)
	navClick(t, tt, "开始游戏 · "+g.Title)
	check("确认启动")
	check("更换主程序")
	navClick(t, tt, "更换主程序")
	check("保存更改")
	navClick(t, tt, "Wine 区域 · 日语")
	if g.WineLocale != "" || a.draft.localeName() != "日语" {
		t.Fatal("locale leaked from the draft")
	}
	navClick(t, tt, "保存更改")
	l, err := loadLibrary(dir)
	if err != nil || l.game(g.ID).wineLocale() != "ja_JP.UTF-8" {
		t.Fatal("locale not saved", err)
	}
	navClick(t, tt, "关闭")
	navClick(t, tt, "开始游戏 · "+g.Title)
	if a.sheet != "confirm" || !a.sheetOpen || a.active != nil {
		t.Fatal("missing explicit launch confirmation")
	}
	navClick(t, tt, "取消")
	job := a.beginScan()
	a.scanProgress(job, 99, 200)
	tt.Frame()
	navClick(t, tt, "取消识别")
	if job.ctx.Err() == nil || a.canCancelScan() {
		t.Fatal("cancel button did not cancel the scan")
	}
	a.finishScan(job, Scan{}, "")
	if a.busy != "" || len(a.lib.Games) != 1 {
		t.Fatal("cancellation damaged the library")
	}
}

func TestFirstWineSetupPreservesSelection(t *testing.T) {
	dir := t.TempDir()
	g := newGame(works[1])
	g.Folder, g.Mode, g.Executable = dir, wine, put(t, dir, "book.exe", "MZ")
	a := newApp(&Library{Version: schema, Games: []*Game{newGame(works[0]), g}}, Runtime{Data: dir})
	tt := ui.NewTester(a.view, 920, 625)
	navClick(t, tt, "配置 Wine · "+g.Title)
	_, choose := tt.AccessByRole(ui.RoleButton, "选择程序")
	_, confirm := tt.AccessByRole(ui.RoleButton, "确认启动")
	if a.sheet != "setupWine" || a.selected != g.ID || !choose || confirm {
		t.Fatal("missing or ambiguous setup", a.sheet, tt.Texts())
	}
	a.setWine(g.Executable)
	if a.lib.WinePath != "" || a.sheet != "setupWine" {
		t.Fatal("accepted a game in place of Wine")
	}
	bin := put(t, dir, "wine", "fixture")
	if err := os.Chmod(bin, 0700); err != nil {
		t.Fatal(err)
	}
	a.setWine(bin)
	tt.Frame()
	_, confirm = tt.AccessByRole(ui.RoleButton, "确认启动")
	if a.sheet != "confirm" || a.selected != g.ID || !confirm || a.active != nil || a.busy != "" {
		t.Fatal("configuration must return to the same game's confirmation")
	}
	navClick(t, tt, "取消")
	if l, err := loadLibrary(dir); err != nil || l.WinePath != bin || len(l.History) != 0 {
		t.Fatal("unexpected state after cancellation", err)
	}
}

func TestFirstRowAtShortHeights(t *testing.T) {
	for _, size := range [][2]int{
		{920, 625}, {930, 625}, {1100, 625}, {1128, 625}, {1185, 625}, {1330, 625},
		{1440, 625}, {1720, 625}, {1330, 749}, {1330, 750}, {1330, 768},
	} {
		w, h := size[0], size[1]
		a := navigationFixture(t)
		tt := ui.NewTester(a.view, w, h)
		tt.Frame()
		b, ok := tt.Find("关联目录 · " + a.lib.Games[0].Title)
		if !ok || b.Y+b.H > float32(h-10) {
			t.Errorf("%d×%d: first row action outside shelf: %+v", w, h, b)
		}
	}
}

func TestWelcomeKeepsOneImportAction(t *testing.T) {
	a := newApp(&Library{Version: schema}, Runtime{Data: t.TempDir()})
	tt := ui.NewTester(a.view, 920, 625)
	tt.Frame()
	for _, name := range []string{"搜索游戏", "游戏库", "添加游戏", "我的收藏"} {
		if _, ok := tt.Access(name); ok {
			t.Fatal("empty shelf still offers", name)
		}
	}
	tt.Key(ui.Cmd, ui.Key2)
	if _, ok := tt.Access("选择游戏文件夹"); !ok || a.page != "library" {
		t.Fatal("empty shelf navigation")
	}
	navClick(t, tt, "切换深色外观")
	navClick(t, tt, "偏好设置")
	if !a.lib.Night || !a.sheetOpen || a.sheet != "settings" {
		t.Fatal("welcome controls unreachable")
	}
	tt.Key(0, ui.KeyEscape)
	job := a.beginScan()
	tt.Frame()
	navClick(t, tt, "取消识别")
	if job.ctx.Err() == nil {
		t.Fatal("cannot cancel first import")
	}
	a.finishScan(job, Scan{}, "")
	tt.Frame()
	if _, ok := tt.Access("选择游戏文件夹"); !ok {
		t.Fatal("cannot retry import")
	}
}
