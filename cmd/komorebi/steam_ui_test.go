package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSteamEditAndConfirm(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	r, g := steamFixture(t, 32)
	g.Banner = put(t, g.Folder, "hero.jpg", "fixture")
	g.Archive = put(t, g.Folder, "game.pfs", "pf8")
	a := newApp(&Library{Version: schema, Games: []*Game{&g}}, r)
	a.openSheet("edit", &g)
	tt := ui.NewTester(a.view, 920, 625)
	tt.Frame()
	if !tt.HasText("安装清单 · AppID 2147483647") || a.steam.enabled || g.SteamAppID != 0 {
		t.Fatal("Steam must be detected and opt-in", tt.Texts())
	}
	for _, name := range []string{"关闭", "开关 · 本机 Steam", "保存更改"} {
		if b, ok := tt.Find(name); !ok || b.H < 20 || b.X < 0 || b.Y < 0 || b.X+b.W > 920 || b.Y+b.H > 625 {
			t.Fatalf("%s is clipped: %+v", name, b)
		}
	}
	navClick(t, tt, "开关 · 32 位兼容")
	navClick(t, tt, "开关 · 本机 Steam")
	if _, ok := tt.Access("开关 · 32 位兼容"); ok || !tt.HasText("自动匹配位数") {
		t.Fatal("manual architecture selector offered for Steam")
	}
	navClick(t, tt, "保存更改")
	l, err := loadLibrary(r.Data)
	if err != nil || l.game(g.ID).SteamAppID != maxSteamAppID || !g.Wine32 || g.Mode != wine {
		t.Fatal("missing Steam or Wine setting", err)
	}
	if !tt.HasText("Wine · 本机 Steam") || a.shelfAction(&g).route != "Wine · 本机 Steam" ||
		a.launchTitle(&g, native) != g.modeTitle(native) || strings.Contains(g.modeTitle(wine), "Steam") {
		t.Fatal("wrong launch title or history label", tt.Texts())
	}
	navClick(t, tt, "开始游戏")
	if a.sheet != "confirm" || a.active != nil || a.busy != "" {
		t.Fatal("must wait for explicit confirmation")
	}
	confirmation := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"AppID 2147483647", "本机 Steam 已登录", "账号拥有本作", "独立 Wine 环境", "云存档",
		filepath.Base(g.Executable), shortPath(wine32Path()), "自动匹配位数", "不迁移", "确认启动", "仅检查连接"} {
		if !strings.Contains(confirmation, want) {
			t.Fatalf("missing %s in %q", want, confirmation)
		}
	}
	for _, name := range []string{"更换主程序", "仅检查连接", "确认启动"} {
		if b, ok := tt.Find(name); !ok || b.H < 20 || b.X < 0 || b.Y < 0 || b.X+b.W > 920 || b.Y+b.H > 625 {
			t.Fatalf("confirmation clipped: %s %+v", name, b)
		}
	}
	navClick(t, tt, "更换主程序")
	navClick(t, tt, "本机 Steam")
	navClick(t, tt, "取消")
	navClick(t, tt, "编辑资料")
	if !a.steam.enabled || a.steam.appID != "2147483647" || a.steam.executable != g.Executable {
		t.Fatal("cancel lost the saved binding")
	}
	navClick(t, tt, "开关 · 本机 Steam")
	navClick(t, tt, "保存更改")
	raw, err := os.ReadFile(filepath.Join(r.Data, "library.json"))
	if err != nil || strings.Contains(string(raw), "SteamAppID") || !g.Wine32 || a.shelfAction(&g).route != g.modeTitle(wine) {
		t.Fatal("disabling Steam must restore prior Wine behavior", err)
	}
}

func TestSteamIDValidationAndLock(t *testing.T) {
	r, g := wineFixture(t)
	g.SteamAppID = 2
	a := newApp(&Library{Version: schema, Games: []*Game{&g}}, r)
	a.openSheet("edit", &g)
	for _, text := range []string{"0", " 1", "1 ", "1.2", "+2", "-2", "1_2", "２", "0x1", "1a", "2147483648", "4294967296"} {
		a.steam.appID = text
		a.apply()
		if a.sheet != "edit" || !strings.Contains(a.message, "AppID") || g.SteamAppID != 2 {
			t.Fatal("invalid ID changed the library", text)
		}
	}
	a.active = &playing{ID: g.ID, Mode: wine}
	a.steam.appID = "1"
	a.apply()
	tt := ui.NewTester(a.view, 920, 625)
	tt.Frame()
	for _, name := range []string{"开关 · 本机 Steam"} {
		if box, ok := tt.Access(name); !ok || !box.Disabled || g.SteamAppID != 2 {
			t.Fatal("running game allowed Steam changes")
		}
	}
	a.active = nil
	a.apply()
	if g.SteamAppID != 1 {
		t.Fatal("minimum ID rejected")
	}
	a.openSheet("edit", &g)
	a.steam.appID = ""
	a.apply()
	if a.sheet != "detail" || g.SteamAppID != 0 {
		t.Fatal("clearing the field must disable Steam")
	}
}

func TestSteamSaveRetry(t *testing.T) {
	r, g := wineFixture(t)
	g.Banner = put(t, g.Folder, "hero.jpg", "fixture")
	a := newApp(&Library{Version: schema, Games: []*Game{&g}}, r)
	a.rt.Data = put(t, r.Data, strings.Repeat("blocked", 12), "file")
	a.openSheet("edit", &g)
	a.steam.enabled, a.steam.appID = true, "7"
	tt := ui.NewTester(a.view, 920, 625)
	navClick(t, tt, "保存更改")
	if g.SteamAppID != 0 || a.sheet != "edit" || a.steam.appID != "7" || !strings.Contains(strings.Join(tt.Texts(), " "), "无法写入游戏库") {
		t.Fatal("save failure changed the binding or lost the draft")
	}
	a.rt = r
	navClick(t, tt, "保存更改")
	if g.SteamAppID != 7 || a.sheet != "detail" {
		t.Fatal("could not retry with the save error still visible")
	}
}

func TestSteamIneligibleRoutes(t *testing.T) {
	r, original := wineFixture(t)
	for _, kind := range []string{"playtest", "alternate", "prefix", "mac", "missing"} {
		g := original
		switch kind {
		case "alternate":
			g.Alternate = g.Folder
		case "prefix":
			g.Prefix = r.Data
		case "mac":
			g.Application = filepath.Join(g.Folder, "Example.app")
		case "missing":
			g.Executable = ""
		}
		a := newApp(&Library{Version: schema, Games: []*Game{&g}}, r)
		a.testProfile = kind == "playtest"
		a.openSheet("edit", &g)
		tt := ui.NewTester(a.view, 920, 625)
		tt.Frame()
		if _, ok := tt.Access("开关 · 本机 Steam"); ok {
			t.Fatal("Steam offered for", kind)
		}
		a.steam.enabled, a.steam.appID = true, "1"
		a.apply()
		if g.SteamAppID != 0 {
			t.Fatal("accepted Steam for", kind)
		}
	}
}

func TestSteamBoundToExecutable(t *testing.T) {
	dir := canonical(t.TempDir())
	exe := put(t, dir, "book/ocean.exe", "MZ")
	g := discover([]string{exe}).Items[0]
	g.SteamAppID = 1
	a := newApp(&Library{Version: schema, Games: []*Game{g}}, Runtime{Data: dir})
	a.openSheet("edit", g)
	a.steam.appID = "2"
	a.selectDraftExecutable(exe)
	put(t, dir, "book/cover.jpg", "fixture")
	a.integrate(discover([]string{exe}), g.ID)
	if g.SteamAppID != 1 || a.steam.appID != "2" || g.Cover == "" {
		t.Fatal("same-file rescan lost the saved or pending ID")
	}
	other := put(t, dir, "book/custom.exe", "MZ")
	a.selectDraftExecutable(other)
	if a.steam.enabled || a.steam.appID != "" || g.SteamAppID != 1 {
		t.Fatal("manual change carried the previous ID or changed the library")
	}
	a.steam.enabled, a.steam.appID = true, "3"
	a.apply()
	if g.Executable != other || g.SteamAppID != 3 {
		t.Fatal("new explicit binding missing")
	}
	a.openSheet("edit", g)
	a.steam.appID, a.draft.Note = "4", "保留这条备注"
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	a.integrate(discover([]string{exe}), g.ID)
	if g.SteamAppID != 0 || g.Executable != exe || a.steam.enabled || a.steam.appID != "" {
		t.Fatal("in-place repair kept a stale binding")
	}
	g.SteamAppID = 5
	a.steam.enabled, a.steam.appID = true, "6"
	moved := put(t, dir, "moved/ocean.exe", "MZ")
	a.integrate(discover([]string{moved}), g.ID)
	a.apply()
	if g.SteamAppID != 0 || g.Executable != moved || g.Note != "保留这条备注" || a.steam.enabled {
		t.Fatal("relink to a new folder kept a stale binding or lost unrelated edits")
	}
	g.SteamAppID = 7
	g.detach()
	if g.SteamAppID != 0 {
		t.Fatal("detach left Steam enabled")
	}
}

func TestSteamStandardWineAndNative(t *testing.T) {
	r, g := wineFixture(t)
	g.SteamAppID = 5
	g.Archive = put(t, g.Folder, "book.pfs", "pf8")
	g.Mode = native
	a := newApp(&Library{Version: schema, Games: []*Game{&g}}, r)
	if a.shelfAction(&g).route != g.modeTitle(native) {
		t.Fatal("Steam replaced the native route")
	}
	a.openSheet("detail", &g)
	tt := ui.NewTester(a.view, 920, 625)
	navClick(t, tt, "Wine · 本机 Steam")
	navClick(t, tt, "开始游戏")
	if a.sheet != "confirm" || a.active != nil || !tt.HasText(shortPath(wine32Path())) || !tt.HasText("本机 Steam · AppID 5") ||
		a.lib.WinePath != "" || !tt.HasText("仅检查连接") {
		t.Fatal("Steam should use its existing runtime and require confirmation", tt.Texts())
	}
	navClick(t, tt, "取消")
	a.switching(&g, native)
	if g.SteamAppID != 5 || g.Mode != native || len(a.lib.History) != 0 {
		t.Fatal("switching routes lost an ID or changed play history")
	}
}

func TestSteamAlternateImportClearsID(t *testing.T) {
	dir := canonical(t.TempDir())
	exe := put(t, dir, "local/ocean.exe", "MZ")
	g := discover([]string{exe}).Items[0]
	g.SteamAppID = 1
	lib := &Library{Version: schema, Games: []*Game{g}}
	bench := filepath.Join(dir, "bench")
	alt := put(t, bench, "testgame/ocean.exe", "MZ")
	devices := filepath.Join(bench, "prefix", "dosdevices")
	if err := os.MkdirAll(devices, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Dir(alt), filepath.Join(devices, "t:")); err != nil {
		t.Fatal(err)
	}
	if err := importCatalog(lib, Runtime{Data: dir}, "", "", g.Folder, bench); err != nil {
		t.Fatal(err)
	}
	if g.SteamAppID != 0 || g.Executable != alt || g.steamEligible() {
		t.Fatal("custom compatibility import left Steam enabled")
	}
}

func TestSteamEscapeCancelsEdit(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	r, g := steamFixture(t, 32)
	a := newApp(&Library{Version: schema, Games: []*Game{&g}}, r)
	a.openSheet("edit", &g)
	tt := ui.NewTester(a.view, 920, 625)
	tt.Frame()
	navClick(t, tt, "开关 · 本机 Steam")
	tt.Advance(650 * time.Millisecond)
	tt.Key(0, ui.KeyEscape)
	if a.sheetOpen || g.SteamAppID != 0 {
		t.Fatal("one Escape should cancel without saving")
	}
}
