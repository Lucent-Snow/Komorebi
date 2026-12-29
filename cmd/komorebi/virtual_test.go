package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func sampleShelf(t testing.TB, count int) *App {
	t.Helper()
	l := &Library{Version: schema}
	start := time.Date(2026, 5, 1, 15, 0, 0, 0, time.Local)
	for i := range count {
		id := fmt.Sprintf("sample-%04d", i)
		last := start.Add(-time.Duration(i) * time.Hour).Unix()
		g := &Game{ID: id, Title: fmt.Sprintf("样本 %04d", i), Brand: "Studio", Last: last}
		l.Games = append(l.Games, g)
		l.History = append(l.History, Play{GameID: id, Start: last, Seconds: 600, Mode: native})
	}
	return newApp(l, Runtime{Data: t.TempDir()})
}

// Exercise the same offscreen renderer and fictional library in both cases.
// A scroll includes any additional frames MyGo requests to settle the view.
func BenchmarkLargeShelf(b *testing.B) {
	for _, mode := range []string{"Grid", "List", "History"} {
		for _, action := range []string{"Frame", "Scroll"} {
			b.Run(mode+"/"+action, func(b *testing.B) {
				a := sampleShelf(b, 1000)
				a.lib.List = mode == "List"
				if mode == "History" {
					a.navigate("recent")
				}
				builds := 0
				tt := ui.NewTester(func(c *ui.Context) {
					builds++
					a.view(c)
				}, 1230, 818)
				a.scroller.Y = 5300
				tt.Frame()
				tt.Move(1210, 420)
				y := a.scroller.Y
				tt.Scroll(1210, 420, 0, 96)
				if y <= 0 || a.scroller.Y <= y {
					b.Fatal("scroll did not move the shelf")
				}
				tt.Scroll(1210, 420, 0, -96)
				tt.Frame()
				builds = 0
				dy := float32(96)
				b.ReportAllocs()
				for b.Loop() {
					if action == "Scroll" {
						tt.Scroll(1210, 420, 0, dy)
						dy = -dy
					} else {
						tt.Frame()
					}
				}
				b.ReportMetric(float64(builds)/float64(b.N), "builds/op")
			})
		}
	}
}

func TestVirtualShelfJump(t *testing.T) {
	for _, mode := range []string{"Grid", "List", "History"} {
		t.Run(mode, func(t *testing.T) {
			a := sampleShelf(t, 512)
			a.lib.List = mode == "List"
			if mode == "History" {
				a.navigate("recent")
			}
			tt := ui.NewTester(a.view, 1230, 818)
			last := a.lib.Games[len(a.lib.Games)-1]
			if tt.HasText(last.Title) {
				t.Fatal("built the end before scrolling")
			}
			a.scroller.Y = a.scroller.MaxY
			tt.Frame()
			title := last.Title
			if mode == "Grid" {
				title = "详情 · " + title
			}
			if box, ok := tt.Find(title); !ok || box.H == 0 || !a.viewport.layout(a.viewport.cols).AtEnd() {
				t.Fatalf("last item missing after jump, box=%v y=%g/%g", box, a.scroller.Y, a.scroller.MaxY)
			}
			if err := tt.Click(title); err != nil || !a.sheetOpen || a.selected != last.ID {
				t.Fatalf("last item opened %q, err=%v", a.selected, err)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Key(ui.Cmd, ui.KeyF)
			tt.Type("Studio")
			if a.scroller.Y != 0 || !tt.HasText(a.lib.Games[0].Title) || tt.HasText(last.Title) {
				t.Fatalf("search did not return to first result, y=%g", a.scroller.Y)
			}
		})
	}
}

func TestVirtualShelfResize(t *testing.T) {
	a := sampleShelf(t, 512)
	tt := ui.NewTester(a.view, 1230, 818)
	a.viewport.grid.ScrollTo(54, ui.Start)
	tt.Frame()
	for _, change := range []func(){
		func() { tt.SetSize(930, 640) },
		func() { a.lib.Compact = true; tt.Frame() },
		func() { a.lib.List = true; tt.Frame() },
		func() { a.lib.List = false; tt.Frame() },
	} {
		first, _ := a.viewport.layout(a.viewport.cols).Visible()
		if first < 2 {
			t.Fatalf("expected to stay away from the top, first=%d", first)
		}
		g := a.lib.Games[(first-1)*a.viewport.cols]
		change()
		title := g.Title
		if !a.lib.List {
			title = "详情 · " + title
		}
		if r, ok := tt.Find(title); !ok || r.H == 0 {
			t.Fatalf("lost anchor %q at %v after switching to %d columns", title, r, a.viewport.cols)
		}
	}
}

func TestVirtualShelfTab(t *testing.T) {
	a := sampleShelf(t, 120)
	a.lib.List = true
	tt := ui.NewTester(a.view, 920, 625)
	g := a.lib.Games[12]
	for i := 0; i < 64 && !tt.Focused(g.Title); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if r, ok := tt.Find(g.Title); !ok || r.H == 0 || !tt.Focused(g.Title) || a.scroller.Y == 0 {
		t.Fatalf("Tab did not reveal %q, box=%v y=%g", g.Title, r, a.scroller.Y)
	}
	a.scroller.Y = a.scroller.MaxY
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if !a.sheetOpen || a.selected != g.ID {
		t.Fatalf("offscreen focus moved from %q to %q", g.ID, a.selected)
	}
}

func TestVirtualHistoryDays(t *testing.T) {
	a := sampleShelf(t, 4)
	h := a.lib.History
	h[2].Start -= 24 * 3600
	h[3].Start -= 48 * 3600
	a.lib.Games[3].Brand = "Other"
	a.lib.History = []Play{h[0], h[0], h[3], h[1], h[2]}
	a.navigate("recent")
	a.query = "Studio"
	tt := ui.NewTester(a.view, 1230, 818)
	for _, p := range []Play{h[0], h[2]} {
		day, _ := dayAndTime(p.Start)
		n := 0
		for _, label := range tt.Texts() {
			if label == day {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("rendered %q %d times", day, n)
		}
	}
	if hidden, _ := dayAndTime(h[3].Start); tt.HasText(hidden) {
		t.Fatal("filtered play left a date header")
	}
	a.lib.History = []Play{h[3]}
	tt.Frame()
	if !tt.HasText("没找到匹配的游戏") {
		t.Fatal("games with no matching play left history blank")
	}
}
