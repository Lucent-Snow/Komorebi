package main

import (
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestShelfActions(t *testing.T) {
	for _, view := range []string{"card", "list"} {
		t.Run(view, func(t *testing.T) {
			dir := t.TempDir()
			g := newGame(works[0])
			g.Folder, g.Mode, g.Executable = dir, wine, put(t, dir, "book.exe", "MZ")
			// A regular executable file is enough to reach the confirmation sheet.
			bin := put(t, dir, "wine", "fixture")
			if err := os.Chmod(bin, 0700); err != nil {
				t.Fatal(err)
			}
			a := newApp(&Library{Version: schema, Games: []*Game{g}, WinePath: bin}, Runtime{Data: dir})
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Padding(12).Children(func() {
					s := dimensions(920, 625, true)
					if view == "card" {
						a.card(c, s, g)
					} else {
						a.listItem(c, s, g)
					}
				})
			}, 712, 370)
			tt.Frame()
			detail := "详情 · " + g.Title
			if view == "list" {
				detail = g.Title
			}
			quick := "开始游戏 · " + g.Title
			// A favorite control revealed by focus must survive Tab to a sibling.
			order := []string{detail, quick, "加入收藏"}
			if view == "list" {
				order[1], order[2] = order[2], order[1]
			}
			for _, name := range order {
				tt.Key(0, ui.KeyTab)
				info, ok := tt.AccessByRole(ui.RoleButton, name)
				if !ok || !info.Focusable || !info.Focused || info.Disabled {
					t.Fatalf("inaccessible %s: %+v", name, info)
				}
			}
			if err := tt.Click(detail); err != nil || !a.sheetOpen || a.sheet != "detail" {
				t.Fatal("body must only open details", err, a.sheet)
			}
			a.sheetOpen = false
			if err := tt.Click("加入收藏"); err != nil || !g.Favorite || a.sheetOpen {
				t.Fatal("favorite changed selection", err)
			}
			if err := tt.Click(quick); err != nil || !a.sheetOpen || a.sheet != "confirm" || a.selected != g.ID {
				t.Fatal("Wine confirmation missing", err, a.sheet)
			}
			a.sheetOpen, a.busy = false, "busy"
			tt.Frame()
			if info, ok := tt.Access(quick); !ok || !info.Disabled {
				t.Fatal("quick launch enabled while busy")
			}
			a.busy, a.active = "", &playing{ID: g.ID, Mode: wine}
			tt.Frame()
			info, ok := tt.Access("运行中 · " + g.Title)
			if !ok || !info.Disabled {
				t.Fatal("active game must show a disabled running state")
			}
			tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
			if a.sheetOpen {
				t.Fatal("disabled launch click fell through to details")
			}
			if err := tt.RightClick(detail); err != nil || len(tt.Menu()) == 0 {
				t.Fatal("no context menu", err)
			}
			tt.CloseMenu()
			a.active = nil
			g.detach()
			a.refresh()
			tt.Frame()
			if info, ok := tt.Access("关联目录 · " + g.Title); !ok || info.Disabled {
				t.Fatal("missing relink action")
			}
		})
	}
}

func TestShelfLongTitle(t *testing.T) {
	dir := t.TempDir()
	g := newGame(works[1])
	g.Title = strings.Repeat("远方山谷的风铃与一封未寄出的信", 3) + " · 第三卷"
	g.Brand = strings.Repeat("Paper Studio ", 7)
	g.Original = strings.Repeat("An Unsent Letter ", 7)
	g.Folder, g.Mode, g.Archive = dir, native, put(t, dir, "letter.pfs", "pf8")
	g.Executable = put(t, dir, "letter.exe", "MZ")
	g.Last, g.Seconds = 1, 41350
	a := newApp(&Library{Version: schema, Games: []*Game{g}}, Runtime{Data: dir})
	tt := ui.NewTester(a.view, 920, 625)
	tt.Frame()
	head, ok := tt.Find("查看" + g.Title)
	s := dimensions(920, 625, false)
	if !ok || head.W > s.main*.5 || head.H < 40 || head.H > 70 {
		t.Fatal("long title not wrapped within the banner", head)
	}
	if play, ok := tt.Find("启动游戏"); !ok || play.Y < head.Y+head.H || play.H < 32 {
		t.Fatal("overlapping or clipped launch button", play)
	}
}

func TestShelfLazyAtDetailWidth(t *testing.T) {
	dir := t.TempDir()
	lib := &Library{Version: schema}
	for range 12 {
		g := newGame(works[0])
		g.ArtID, g.Cover = "", put(t, dir, g.ID+".jpg", "fixture")
		lib.Games = append(lib.Games, g)
	}
	a := newApp(lib, Runtime{Data: dir})
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).Fill().Children(func() {
			for _, g := range lib.Games {
				a.poster(c.Key(g.ID), g, 192, 288, 10)
			}
		})
	}, 240, 320)
	tt.Frame()
	if a.images[lib.Games[0].Cover] == nil || a.images[lib.Games[len(lib.Games)-1].Cover] != nil {
		t.Fatal("detail-sized grid skipped lazy loading")
	}
}
