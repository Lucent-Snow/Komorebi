package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

type route struct{ key, icon, title string }

var navigation = []route{
	{"library", "library", "游戏库"}, {"fav", "heart", "我的收藏"}, {"recent", "time", "游玩记录"}, {"local", "screen", "本机游戏"},
	{"s1", "bookmark", "想玩"}, {"s2", "go", "在玩"}, {"s3", "done", "已通关"}, {"s4", "pause", "搁置"},
}

func (a *App) title() string {
	for _, n := range navigation {
		if n.key == a.page {
			return n.title
		}
	}
	return "游戏库"
}

type metrics struct {
	w, h, nav, pad, main, gap, hero, card float32
	cols                                  int
}

func dimensions(width, height float32, compact bool) metrics {
	w := max(860, width)
	s := metrics{w: w, h: height, nav: 204, pad: 32, gap: 20}
	if w < 1130 {
		s.nav = 184
		s.pad = 24
		s.gap = 16
	}
	if w >= 1400 {
		s.nav = 222
		s.pad = 40
		s.gap = 23
	}
	s.main = w - s.nav - s.pad*2
	target := float32(181)
	if compact {
		target = 145
		s.gap -= 4
	}
	s.cols = max(4, int(math.Round(float64((s.main+s.gap)/(target+s.gap)))))
	if !compact && s.main >= 890 && s.main < 1070 {
		s.cols = 5
	}
	s.card = (s.main - float32(s.cols-1)*s.gap) / float32(s.cols)
	s.hero = min(350, max(230, min(s.main*.307, height*.38)))
	return s
}

func (a *App) view(c *ui.Context) {
	if a.lib.Night {
		c.SetTheme(moonTheme)
	} else {
		c.SetTheme(dayTheme)
	}
	w, h := c.Size()
	s := dimensions(w, h, a.lib.Compact)
	a.trimImages()
	if a.message != "" {
		c.Toast(a.message)
		a.message = ""
	}
	if a.page == "" {
		a.page = "library"
	}
	c.OnShortcut(ui.Cmd, ui.KeyF, func() { a.search.Focus(c) })
	c.OnShortcut(ui.Cmd, ui.KeyO, func() { a.askFolder("") })
	c.OnShortcut(ui.Cmd, ui.KeyComma, func() { a.openSheet("settings", nil) })
	c.OnShortcut(0, ui.KeyEscape, func() {
		if !a.sheetOpen && a.query != "" {
			a.query = ""
			a.scroller.Y = 0
		}
	})
	rows := a.lib.filtered(a.page, a.query, a.ready)
	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(palette(c).paper).Children(func() {
		a.sidebar(c, s)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			a.top(c, s)
			ui.Scroll(c.Key("scroll")).TrackScroll(&a.scroller).Grow(1).Padding(0, s.pad, 46).Children(func() {
				if len(a.lib.Games) == 0 {
					a.welcome(c, s)
					return
				}
				if a.page == "library" && a.query == "" {
					g := a.lib.game(a.lib.Featured)
					if g == nil || a.lib.InstalledOnly && !a.ready[g.ID] {
						g = nil
						for _, row := range rows {
							if a.ready[row.ID] {
								g = row
								break
							}
						}
						if g == nil && len(rows) > 0 {
							g = rows[0]
						}
					}
					if g != nil {
						a.hero(c, s, g)
					}
				}
				if a.page == "recent" {
					a.history(c, rows, s)
					return
				}
				a.shelfHeader(c, s, len(rows))
				if len(rows) == 0 {
					a.empty(c, s)
					return
				}
				if a.lib.List {
					for _, g := range rows {
						a.listItem(c, s, g)
					}
				} else {
					for i := 0; i < len(rows); i += s.cols {
						ui.Row(c.Key("row"+rows[i].ID)).Gap(s.gap).Margin(0, 0, 23, 0).AlignItems(ui.Start).Shrink(0).Children(func() {
							for _, g := range rows[i:min(i+s.cols, len(rows))] {
								a.card(c, s, g)
							}
						})
					}
				}
			})
		})
	})
	a.dialogs(c, s)
}

func (a *App) sidebar(c *ui.Context, s metrics) {
	ui.Column(c).Width(s.nav).Shrink(0).Gradient(palette(c).navTop, palette(c).navBottom, 175).BorderWidth(0, 1, 0, 0).BorderColor(palette(c).navLine).Children(func() {
		h := s.nav * 280 / 230
		if s.h > 700 && len(a.lib.Games) > 0 {
			ui.Image(c, palette(c).scene).Size(s.nav-1, h).Absolute().Left(0).Bottom(0).ZIndex(-1).PassThrough()
		}
		ui.Box(c).Height(47).DragWindow()
		ui.Row(c).Height(55).PaddingX(21).Gap(9).DragWindow().Children(func() {
			ui.Image(c, markArt).Size(41, 41)
			ui.Column(c).Gap(1).Children(func() {
				txt(c, "木漏日", 20.8, 710, palette(c).ink).LetterSpacing(2)
				txt(c, "KOMOREBI", 9.7, 650, palette(c).muted).LetterSpacing(1.7)
			})
		})
		ui.Column(c).Padding(22, 13, 0).Gap(4).Children(func() {
			for i, item := range navigation {
				if i == 4 {
					ui.Row(c).Height(48).Padding(12, 13, 0).Children(func() { txt(c, "游玩进度", 12, 530, palette(c).muted).LetterSpacing(.5) })
				}
				b := base(c.Key(item.key), item.title).Justify(ui.Start).FillWidth().Height(40).Radius(10).PaddingX(14).Gap(12)
				selected := a.page == item.key
				fg := palette(c).body
				weight := 480
				if selected {
					b.Background(palette(c).selection)
					fg = palette(c).blue
					weight = 620
				} else if b.Hovered() {
					b.Background(palette(c).navHover)
					fg = palette(c).ink
				}
				if b.Pressed() {
					b.Background(palette(c).pressed)
				}
				b.OnClick(func() { a.navigate(item.key) }).Children(func() {
					name := item.icon
					if selected && item.key == "fav" {
						name = "liked"
					}
					icon(c, name, 18.5, fg)
					txt(c, item.title, 14.4, weight, fg)
				})
			}
		})
		ui.Spacer(c)
		ui.Row(c).Padding(0, 13, 14).Children(func() {
			b := base(c, "偏好设置").Tooltip("偏好设置  ⌘,").Grow(1).Height(38).PaddingX(13).Radius(9).Gap(11).Justify(ui.Start)
			if b.Hovered() {
				b.Background(palette(c).navHover)
			}
			b.OnClick(func() { a.openSheet("settings", nil) }).Children(func() {
				icon(c, "settings", 18.5, palette(c).body)
				txt(c, "设置", 14, 520, palette(c).body)
			})
			name, label := "moon", "切换深色外观"
			if a.lib.Night {
				name, label = "sun", "切换浅色外观"
			}
			ico(c, name, label, 17.8, palette(c).body).Margin(0, 5, 0, 0).OnClick(func() { a.lib.Night = !a.lib.Night; a.persist() })
		})
	})
}

func (a *App) top(c *ui.Context, s metrics) {
	ui.Row(c).Height(79).Shrink(0).PaddingX(s.pad).Gap(13).DragWindow().Children(func() {
		txt(c, a.title(), 25, 710, palette(c).ink).LetterSpacing(.4)
		ui.Spacer(c)
		width := min(265, max(195, s.main*.256))
		field := ui.Row(c).Width(width).Height(36).Gap(8).PaddingX(12).Background(palette(c).ice).Radius(10)
		field.Children(func() {
			icon(c, "search", 17.5, palette(c).muted)
			q := ui.TextInputBase(c.Key("search"), &a.query).Bind(&a.search).Grow(1).MinWidth(40).FontSize(13.4).Placeholder("搜索游戏或厂商").PlaceholderColor(palette(c).muted).Label("搜索游戏").FocusRing(false)
			if q.Focused() {
				field.Background(palette(c).face).Border(1.3, palette(c).azure)
			}
			if q.Changed() {
				a.scroller.Y = 0
			}
			if a.query != "" {
				ico(c, "close", "清空搜索", 14, palette(c).muted).Size(22, 22).OnClick(func() { a.query = ""; a.scroller.Y = 0 })
			} else if !q.Focused() {
				txt(c, "⌘ F", 11.4, 520, palette(c).light)
			}
		})
		label := "添加游戏"
		if a.busy != "" {
			label = a.busy
		}
		action(c, "add", label, false).Height(36).Tooltip("选择游戏文件夹  ⌘O").Disabled(a.busy != "").OnClick(func() { a.askFolder("") })
	})
}

func (a *App) shelfHeader(c *ui.Context, s metrics, n int) {
	h := float32(73)
	if a.page != "library" || a.query != "" {
		h = 54
	}
	ui.Row(c).Height(h).Gap(10).Shrink(0).Children(func() {
		label := "全部游戏"
		if a.page == "library" && a.lib.InstalledOnly || a.page == "local" {
			label = "本机游戏"
		}
		if a.page == "fav" {
			label = "已收藏"
		}
		if strings.HasPrefix(a.page, "s") {
			label = "作品"
		}
		if a.query != "" {
			label = "搜索结果"
		}
		txt(c, label, 18.5, 655, palette(c).ink)
		txt(c, fmt.Sprintf("%d", n), 14, 540, palette(c).muted).Margin(2, 0, 0)
		ui.Spacer(c)
		if a.page == "library" {
			b := base(c, "仅显示本机游戏").Height(29).Radius(7).Gap(6).PaddingX(7)
			fg := palette(c).muted
			if a.lib.InstalledOnly {
				fg = palette(c).blue
				b.Background(palette(c).sky)
			} else if b.Hovered() {
				b.Background(palette(c).ice)
			}
			count := 0
			for _, g := range a.lib.Games {
				if a.ready[g.ID] {
					count++
				}
			}
			b.Tooltip("仅显示已关联本机文件的游戏").OnClick(func() { a.lib.InstalledOnly = !a.lib.InstalledOnly; a.scroller.Y = 0; a.persist() }).Children(func() {
				icon(c, "screen", 15.6, fg)
				txt(c, fmt.Sprintf("本机 %d", count), 12.8, 520, fg)
			})
			ui.Box(c).Size(1, 14).Background(palette(c).edge)
		}
		b := base(c, "排序方式").Height(30).Radius(7).PaddingX(6).Gap(6)
		if b.Hovered() {
			b.Background(palette(c).ice)
		}
		b.Menu(func(m *ui.Menu) {
			for i, label := range sorts {
				if m.Item(label).Checked(a.lib.Sort == i).Chosen() {
					a.lib.Sort = i
					a.scroller.Y = 0
					a.persist()
				}
			}
		}).Children(func() {
			icon(c, "sort", 16.5, palette(c).body)
			txt(c, sorts[a.lib.Sort], 13, 480, palette(c).body)
			icon(c, "down", 13, palette(c).muted)
		})
		ui.Row(c).Background(palette(c).ice).Radius(8).Padding(3).Gap(1).Children(func() {
			for j, name := range []string{"grid", "list"} {
				active := (j == 1) == a.lib.List
				b := base(c, []string{"封面网格", "列表视图"}[j]).Size(31, 25).Radius(6)
				fg := palette(c).muted
				if active {
					b.Background(palette(c).face).Shadow(0, 1, 3, 0, ui.RGBA(42, 72, 115, .13))
					fg = palette(c).blue
				} else if b.Hovered() {
					fg = palette(c).ink
				}
				b.OnClick(func() { a.lib.List = j == 1; a.persist() }).Children(func() { icon(c, name, 16, fg) })
			}
		})
	})
}
