package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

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
	columns := func(target float32) int {
		return int(math.Round(float64((s.main + s.gap) / (target + s.gap))))
	}
	s.cols = max(4, columns(181))
	if s.main >= 890 && s.main < 1070 {
		s.cols = 5
	}
	// Reserve a full caption and the space below its quick action at all
	// window sizes. Add a column only when the minimum hero would not fit.
	const heroMin = 188
	available := height - s.toolbarHeight() - s.headerHeight() - captionHeight - 14
	maxCard := max(154, (available-heroMin)/1.5)
	s.cols = max(s.cols, int(math.Ceil(float64((s.main+s.gap)/(maxCard+s.gap)))))
	if compact {
		s.gap -= 4
		s.cols = max(s.cols+1, columns(145))
	}
	s.card = (s.main - float32(s.cols-1)*s.gap) / float32(s.cols)
	s.hero = min(350, max(230, min(s.main*.307, height*.38)))
	s.hero = min(s.hero, max(heroMin, available-s.card*1.5))
	return s
}

func (s metrics) toolbarHeight() float32 {
	return 65 + min(14, max(0, (s.h-670)/8))
}

func (s metrics) headerHeight() float32 {
	return 54 + min(19, max(0, (s.h-670)/6))
}

func (a *App) view(c *ui.Context) {
	if c.Preferences().ReduceMotion {
		c.DisableAnimations()
	}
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
	a.shortcuts(c)
	if len(a.lib.Games) == 0 {
		a.welcome(c, s)
		a.dialogs(c, s)
		return
	}
	rows := a.shelfRows()
	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(palette(c).paper).Children(func() {
		a.sidebar(c, s)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			a.top(c, s, rows)
			// A new page comes in once. Search, scrolling, and virtual row
			// reuse must not replay entrances or reset keyboard focus.
			ui.Column(c.Key(a.page)).Grow(1).MinHeight(0).Transition(revealPage).Children(func() {
				a.shelf(c, rows, s)
			})
		})
	})
	a.dialogs(c, s)
}

func (a *App) sidebar(c *ui.Context, s metrics) {
	ui.Column(c).Width(s.nav).Shrink(0).Gradient(palette(c).navTop, palette(c).navBottom, 175).BorderWidth(0, 1, 0, 0).BorderColor(palette(c).navLine).Children(func() {
		// Keep the full fade at both edges of the illustration, especially
		// where settings and appearance controls sit over it.
		h := (s.nav - 1) * 280 / 230
		if s.h-h >= 470 {
			ui.Image(c, palette(c).scene).Size(s.nav-1, h).Absolute().Left(0).Bottom(0).ZIndex(-1).PassThrough().
				ContentTransition(ui.ContentTransition{Animation: &drift})
		}
		ui.Box(c).Height(47).DragWindow()
		ui.Row(c).Height(55).PaddingX(21).Gap(9).DragWindow().Children(func() {
			ui.Image(c, markArt).Size(41, 41)
			ui.Column(c).Gap(1).Children(func() {
				txt(c, "木漏日", 20.8, 710, palette(c).ink).LetterSpacing(2)
				txt(c, "KOMOREBI", 9.7, 650, palette(c).muted).LetterSpacing(1.7)
			})
		})
		selected := a.navIndex()
		itemHeight, gap := float32(40), float32(4)
		if s.h-h < 535 {
			itemHeight, gap = 36, 2
		}
		ui.Column(c).Role(ui.RoleNavigation).Label("书架分类").Padding(19, 13, 0).Gap(gap).Children(func() {
			a.navGroup(c, navLibrary, navProgress, selected, itemHeight, gap)
			ui.Box(c).Height(1).Margin(6, 13, 4).Background(palette(c).navLine)
			a.progressNav(c, selected, itemHeight, gap)
		})
		ui.Spacer(c)
		ui.Row(c).Padding(0, 13, 14).Children(func() {
			b := base(c, "偏好设置").KeyShortcuts(ui.Cmd, ui.KeyComma).Tooltip("偏好设置  ⌘,").Grow(1).Height(38).PaddingX(13).Radius(9).Gap(11).Justify(ui.Start)
			if b.Hovered() {
				b.Background(palette(c).navHover)
			}
			b.OnClick(func() { a.openSheet("settings", nil) }).Children(func() {
				icon(c, "settings", 18.5, palette(c).body)
				txt(c, "设置", 14, 520, palette(c).body)
			})
			a.appearance(c).Margin(0, 5, 0, 0)
		})
	})
}

func (a *App) appearance(c *ui.Context) ui.Element {
	name, label := "moon", "切换深色外观"
	if a.lib.Night {
		name, label = "sun", "切换浅色外观"
	}
	return ico(c, name, label, 17.8, palette(c).body).OnClick(func() {
		a.lib.Night = !a.lib.Night
		if !a.save() {
			a.lib.Night = !a.lib.Night
		}
	})
}

func (a *App) top(c *ui.Context, s metrics, rows []*Game) {
	p := palette(c)
	ui.Row(c).Height(s.toolbarHeight()).Shrink(0).PaddingX(s.pad).Gap(12).DragWindow().Children(func() {
		txt(c, a.title(), 25, 710, p.ink).LetterSpacing(.4).ContentTransition(ui.ContentTransition{Animation: &fast})
		ui.Spacer(c)
		scoped := a.page != "library" || a.lib.InstalledOnly
		if scoped && a.query != "" {
			b := base(c, "搜索整个游戏库").KeyShortcuts(ui.Cmd|ui.Shift, ui.KeyF).Padding(6, 8).Radius(7)
			if b.Hovered() {
				b.Background(p.sky)
			}
			b.Tooltip("保留关键词，清除分类和本机筛选  ⇧⌘F").OnClick(func() { a.searchLibrary(c) }).Children(func() {
				txt(c, "搜索全部", 13, 530, p.blue)
			})
		}
		width := min(338, max(236, s.main*.33))
		field := ui.Row(c.Key("search-field")).Width(width).Height(37).Gap(8).PaddingX(11).Background(p.ice).Radius(10).Transition(tint)
		field.Children(func() {
			icon(c, "search", 17.5, p.muted)
			placeholder := "搜索游戏、厂商或备注"
			if a.page != "library" {
				placeholder = "在「" + a.title() + "」中搜索"
			} else if a.lib.InstalledOnly {
				placeholder = "在本机游戏中搜索"
			}
			q := ui.TextInputBase(c.Key("search"), &a.query).Bind(&a.search).Grow(1).MinWidth(40).FontSize(13.4)
			q.Placeholder(placeholder).PlaceholderColor(p.muted).Label("搜索游戏").Search().KeyShortcuts(ui.Cmd, ui.KeyF).FocusRing(false)
			if q.Focused() {
				field.Background(p.face).Border(1.3, p.azure)
			}
			if q.Changed() {
				a.scroller.Y = 0
			}
			if a.query != "" {
				if len(rows) == 1 && strings.TrimSpace(a.query) != "" {
					q.Tooltip("按回车键查看作品详情").OnSubmit(func() { a.openSheet("detail", rows[0]) })
				}
				ico(c, "close", "清空搜索", 14, p.muted).Size(22, 22).KeepFocus().Tooltip("清空搜索  Esc").OnClick(a.clearQuery)
			} else if !q.Focused() {
				ui.Box(c).Padding(2, 5).Radius(5).Border(1, p.edge).Children(func() {
					txt(c, "⌘ F", 11.4, 520, p.muted)
				})
			}
		})
		if session := a.active; session != nil {
			switch {
			case session.unconfirmed:
				action(c, "check", "确认已退出", false).Tooltip("请先自行确认游戏已退出。此操作只解锁书架，不会补记游玩时长或实测证据。").OnClick(func() { a.acknowledgeExit(session) })
				return
			case session.stopWaiting != nil:
				txt(c, "等待 Wine 退出", 13, 520, p.body).Role(ui.RoleStatus)
				ico(c, "close", "停止等待", 16, p.muted).Tooltip("只停止检查，不会关闭游戏").OnClick(session.stopWaiting)
				return
			}
		}
		if a.scanning() {
			txt(c, a.busy, 13, 520, p.body).Role(ui.RoleStatus)
			ico(c, "close", "取消识别", 16, p.muted).Disabled(!a.canCancelScan()).OnClick(a.cancelScan)
			return
		}
		if a.testProfile {
			label := "实测副本"
			if a.busy != "" {
				label = a.busy
			}
			txt(c, label, 13, 520, p.body).Role(ui.RoleStatus)
			return
		}
		label := "添加游戏"
		if a.busy != "" {
			label = a.busy
		}
		action(c, "add", label, false).Height(37).KeyShortcuts(ui.Cmd, ui.KeyO).Tooltip("选择游戏文件夹  ⌘O").Disabled(a.busy != "" || a.active != nil).OnClick(func() { a.askFolder("") })
	})
}

func (a *App) shelfHeader(c *ui.Context, s metrics, n int) {
	h := s.headerHeight()
	if a.page != "library" || a.query != "" {
		h = 54
	}
	ui.Row(c).Height(h).Gap(10).Shrink(0).Children(func() {
		label := "全部游戏"
		switch {
		case a.query != "":
			label = "搜索结果"
		case a.page == "local" || a.page == "library" && a.lib.InstalledOnly:
			label = "本机游戏"
		case a.page == "fav":
			label = "已收藏"
		case strings.HasPrefix(a.page, "s"):
			label = "作品"
		}
		txt(c, label, 18.5, 655, palette(c).ink)
		txt(c, fmt.Sprintf("%d 部", n), 13.5, 540, palette(c).muted).Margin(2, 0, 0).Role(ui.RoleStatus).
			ContentTransition(ui.ContentTransition{Numeric: true, Animation: &fast})
		ui.Spacer(c)
		if a.page == "library" {
			a.localFilter(c)
			ui.Box(c).Size(1, 14).Background(palette(c).edge)
		}
		b := base(c, "排序方式").Description(sorts[a.lib.Sort]).Height(30).Radius(7).PaddingX(6).Gap(6)
		if b.Hovered() {
			b.Background(palette(c).ice)
		}
		b.Menu(func(m *ui.Menu) {
			for i, label := range sorts {
				if m.Item(label).Checked(a.lib.Sort == i).Chosen() && a.lib.Sort != i {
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
		a.viewPicker(c)
	})
}

func (a *App) localFilter(c *ui.Context) {
	p := palette(c)
	active := a.lib.InstalledOnly
	b := base(c, "仅显示本机游戏").Height(30).Radius(8).Gap(6).PaddingX(8).Role(ui.RoleToggleButton).Checked(active)
	fg := p.body
	if active {
		fg = p.blue
		b.Background(p.sky).Tooltip("取消本机筛选")
	} else {
		b.Tooltip("仅显示已关联本机文件的游戏")
		if b.Hovered() {
			b.Background(p.ice)
		}
	}
	b.OnClick(func() {
		a.lib.InstalledOnly = !active
		a.scroller.Y = 0
		a.persist()
	}).Children(func() {
		icon(c, "screen", 15.6, fg)
		txt(c, "仅本机", 12.8, 520, fg)
		if active {
			icon(c, "close", 13, fg)
		}
	})
}
