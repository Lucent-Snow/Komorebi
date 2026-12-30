package main

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func saveFrame(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	tt.Advance(650 * time.Millisecond)
	f, e := os.Create(filepath.Join("..", "..", "build", "previews", name+".png"))
	if e != nil {
		t.Fatal(e)
	}
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

// Give the gallery both linked and unlinked fictional titles. The only
// local resources are tiny invalid headers in the test's own directory.
func galleryShelf(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	l := &Library{Version: schema}
	items := []struct{ title, name, brand string }{
		{"海边来信", "Ocean Letter", "Paper Studio"},
		{"风铃", "Wind Bell", "Wind"},
		{"初雪列车", "The First Snow", "Snowfield"},
		{"明日的风向", "Tomorrow's Breeze", "April Note"},
		{"月光邮局", "Moonlit Post", "Lunette"},
		{"灯塔与鲸", "Northern Shore", "Paper Studio"},
		{"雨后花园", "After the Rain", "April Note"},
		{"晚风的信笺", "Letters at Dusk", "Wind"},
		{"夏日信号", "Summer Signals", "Blue Hour"},
		{"花信风", "April Winds", "Lunette"},
	}
	for i, item := range items {
		g := newGame(Work{Title: item.title, Alt: item.name, Brand: item.brand, Year: "2026"})
		if i != 5 && i != 7 {
			g.Archive = put(t, dir, "Gallery/"+item.name+"/book.pfs", "pf8")
			g.Folder, g.Mode = filepath.Dir(g.Archive), native
		}
		g.Favorite = i == 0 || i == 4
		if i == 2 || i == 3 {
			g.State = i - 1
		}
		l.Games = append(l.Games, g)
	}
	l.finish(l.Games[0].ID, native, time.Date(2026, 1, 1, 18, 0, 0, 0, time.Local), 74*time.Minute)
	l.Featured = l.Games[0].ID
	return newApp(l, Runtime{Data: dir})
}

func TestPreview(t *testing.T) {
	if os.Getenv("KOMOREBI_PREVIEW") == "" {
		t.Skip("set KOMOREBI_PREVIEW=1 to export fictional UI fixtures")
	}
	if err := os.MkdirAll(filepath.Join("..", "..", "build", "previews"), 0700); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	local := put(t, dir, "Windbell/windbell.pfs", "pf8")
	game := discover([]string{local}).Items[0]
	game.Executable = put(t, game.Folder, "windbell.exe", "MZ")
	l := &Library{Version: 1, Games: []*Game{newGame(works[0]), game}, Featured: game.ID}
	a := newApp(l, Runtime{Data: dir})
	var e error
	tt := ui.NewTester(a.view, 1230, 818)
	tt.Frame()
	saveFrame(t, tt, "screen")
	if e = tt.Click("切换深色外观"); e != nil {
		t.Fatal(e)
	}
	saveFrame(t, tt, "night")
	tt.SetScale(2)
	tt.Frame()
	saveFrame(t, tt, "night-2x")
	tt.SetScale(1)
	if e = tt.Click("游戏详情"); e != nil {
		t.Fatal(e)
	}
	saveFrame(t, tt, "night-detail")
	tt.Key(0, ui.KeyEscape)
	if e = tt.Click("切换浅色外观"); e != nil {
		t.Fatal(e)
	}
	if e = tt.Click("游戏详情"); e != nil {
		t.Fatal(e)
	}
	saveFrame(t, tt, "detail")
	tt.SetScale(2)
	tt.Frame()
	saveFrame(t, tt, "detail-2x")
	tt.SetScale(1)
	if e = tt.Click("原生设置"); e != nil {
		t.Fatal(e)
	}
	saveFrame(t, tt, "render")
	if e = tt.Click("取消"); e != nil {
		t.Fatal(e)
	}
	if e = tt.Click("关闭"); e != nil {
		t.Fatal(e)
	}
	if e = tt.Click("偏好设置"); e != nil {
		t.Fatal(e)
	}
	saveFrame(t, tt, "settings")
	tt.Key(0, ui.KeyEscape)
	if e = tt.Click("详情 · 海边来信"); e != nil {
		t.Fatal(e)
	}
	saveFrame(t, tt, "unlinked")
	if e = tt.Click("编辑资料"); e != nil {
		t.Fatal(e)
	}
	saveFrame(t, tt, "edit")
	a.openSheet("edit", game)
	tt.Frame()
	if e = tt.Click("开关 · 32 位兼容"); e != nil || !a.draft.Wine32 || game.Wine32 {
		t.Fatalf("切换兼容环境未限定在草稿内 %v", e)
	}
	saveFrame(t, tt, "edit-wine32")
	a.steam.appID = "2147483647"
	tt.Frame()
	navClick(t, tt, "开关 · 本机 Steam")
	saveFrame(t, tt, "edit-steam")
	tt.Key(0, ui.KeyEscape)
	if e = tt.Click("列表视图"); e != nil {
		t.Fatal(e)
	}
	tt.Frame()
	saveFrame(t, tt, "list")
	if e = tt.Click("封面网格"); e != nil {
		t.Fatal(e)
	}
	tt.SetSize(930, 640)
	saveFrame(t, tt, "narrow")
	tt.SetSize(1440, 900)
	saveFrame(t, tt, "wide")
	tt.SetSize(1230, 818)
	tt.SetScale(2)
	saveFrame(t, tt, "retina")
	a.lib = &Library{Version: 1}
	tt.Frame()
	saveFrame(t, tt, "welcome")
	tt.SetScale(1)
	tt.SetSize(920, 625)
	navClick(t, tt, "切换深色外观")
	saveFrame(t, tt, "welcome-night")
	full := galleryShelf(t)
	gallery := ui.NewTester(full.view, 1230, 818)
	saveFrame(t, gallery, "gallery")
	navClick(t, gallery, "切换深色外观")
	saveFrame(t, gallery, "gallery-night")
	navClick(t, gallery, "紧凑网格")
	saveFrame(t, gallery, "gallery-compact")
	t.Setenv("HOME", dir)
	game.Mode, game.Wine32, game.SteamAppID = wine, true, maxSteamAppID
	l.Night = true
	steam := newApp(l, Runtime{Data: dir})
	steam.openSheet("confirm", game)
	saveFrame(t, ui.NewTester(steam.view, 920, 625), "confirm-steam")
}

func TestLibraryFlow(t *testing.T) {
	dir := t.TempDir()
	local := put(t, dir, "Windbell/windbell.pfs", "pf8")
	game := discover([]string{local}).Items[0]
	game.Executable = put(t, game.Folder, "windbell.exe", "MZ")
	other := newGame(works[0])
	l := &Library{Version: 1, Games: []*Game{other, game}, Featured: game.ID}
	a := newApp(l, Runtime{Data: dir})
	tt := ui.NewTester(a.view, 1230, 818)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatalf("%s · %v · %q", name, err, tt.Texts())
		}
	}
	click("加入收藏")
	if !game.Favorite {
		t.Fatal("favorite")
	}
	click("我的收藏")
	visible := l.filtered(a.page, a.query, a.ready)
	if len(visible) != 1 || visible[0].ID != game.ID {
		t.Fatal(a.page)
	}
	click("详情 · " + game.Title)
	click("已通关")
	if game.State != 3 {
		t.Fatal("state")
	}
	click("原生设置")
	click("2×   高分辨率")
	click("保存更改")
	if !game.DoubleResolution {
		t.Fatal("2x not persisted")
	}
	click("Wine · Windows")
	if game.Mode != wine {
		t.Fatal(game.Mode)
	}
	click("原生 · ShinkiEMU")
	click("关闭")
	click("游戏库")
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Type("Paper Studio")
	if a.query != "Paper Studio" || len(l.filtered(a.page, a.query, a.ready)) != 1 {
		t.Fatal(a.query)
	}
	click("清空搜索")
	click("仅显示本机游戏")
	if !l.InstalledOnly || len(l.filtered(a.page, a.query, a.ready)) != 1 {
		t.Fatal(l.InstalledOnly)
	}
	click("列表视图")
	if !l.List {
		t.Fatal("list")
	}
	click("偏好设置")
	click("使用紧凑封面")
	click("开关 · 启动后最小化游戏库")
	tt.Key(0, ui.KeyEscape)
	result, e := loadLibrary(dir)
	if e != nil {
		t.Fatal(e)
	}
	if !result.Minimize || !result.List || !result.Compact || !result.game(game.ID).Favorite || result.game(game.ID).State != 3 || result.game(game.ID).Mode != native || !result.game(game.ID).DoubleResolution {
		t.Fatalf("lost preference %#v game %#v  actual %#v", result, result.game(game.ID), l)
	}
}

func TestEditAndRemove(t *testing.T) {
	dir := t.TempDir()
	g := newGame(works[0])
	l := &Library{Version: 1, Games: []*Game{g}}
	a := newApp(l, Runtime{Data: dir})
	tt := ui.NewTester(a.view, 920, 625)
	click := func(text string) {
		t.Helper()
		if err := tt.Click(text); err != nil {
			t.Fatal(err)
		}
	}
	click("详情 · " + g.Title)
	click("编辑资料")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("作品甲")
	click("保存更改")
	if g.Title != "作品甲" {
		t.Fatal(g.Title)
	}
	click("更多操作")
	if err := tt.ChooseMenuItem("从游戏库移除…"); err != nil {
		t.Fatal(err)
	}
	click("取消")
	if len(l.Games) != 1 {
		t.Fatal("cancel failed")
	}
	click("详情 · 作品甲")
	click("更多操作")
	if err := tt.ChooseMenuItem("从游戏库移除…"); err != nil {
		t.Fatal(err)
	}
	click("确认移除")
	if _, ok := tt.Access("选择游戏文件夹"); !ok || len(l.Games) != 0 {
		t.Fatal(tt.Texts())
	}
}

func TestOnlyNearbyCoversAreLoaded(t *testing.T) {
	dir := t.TempDir()
	l := &Library{Version: 1}
	for i := 0; i < 130; i++ {
		g := newGame(works[0])
		g.Cover = filepath.Join(dir, g.ID+".jpg")
		g.ArtID = ""
		l.Games = append(l.Games, g)
	}
	a := newApp(l, Runtime{Data: dir})
	tt := ui.NewTester(a.view, 1230, 818)
	tt.Frame()
	first := l.Games[1].Cover
	if len(a.images) > 30 || a.images[first] == nil || a.images[l.Games[123].Cover] != nil {
		t.Fatalf("eager poster reads: %d", len(a.images))
	}
	a.scroller.Y = 5300
	for i := 0; i < 8; i++ {
		tt.Frame()
	}
	if len(a.images) > 42 || a.images[first] != nil || len(a.images) == 0 {
		t.Fatalf("stale grid covers: %d, scroll=%v", len(a.images), a.scroller.Y)
	}
}

func TestUnlinkUI(t *testing.T) {
	dir := t.TempDir()
	p := put(t, dir, "folder/windbell.pfs", "pf8")
	g := discover([]string{p}).Items[0]
	l := &Library{Version: 1, Games: []*Game{g}}
	g.State = 2
	g.Favorite = true
	a := newApp(l, Runtime{Data: dir})
	tt := ui.NewTester(a.view, 920, 625)
	for _, s := range []string{"详情 · " + g.Title, "更多操作", "取消", "更多操作", "确认解除"} {
		if e := tt.Click(s); e != nil {
			t.Fatal(e)
		}
		if s == "更多操作" {
			if err := tt.ChooseMenuItem("解除关联…"); err != nil {
				t.Fatal(err)
			}
		}
	}
	read, e := loadLibrary(dir)
	if e != nil || len(read.Games) != 1 || read.Games[0].Folder != "" || !read.Games[0].Favorite || read.Games[0].State != 2 || !regular(p) || !tt.HasText("关联目录") {
		t.Fatal(e, read)
	}
}
