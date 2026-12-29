package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func (a *App) play(c *ui.Context, g *Game, h float32) {
	ready := a.ready[g.ID]
	label := "开始游戏"
	symbol := "play"
	if g.Last > 0 {
		label = "启动游戏"
	}
	if !ready {
		label = "关联目录"
		symbol = "folder"
	}
	if a.active != nil && a.active.ID == g.ID {
		label = "运行中"
	}
	multi := len(g.choices()) > 1 && ready
	ui.Row(c).Height(h).Radius(12).Gradient(ui.Hex("#429BFF"), ui.Hex("#236CEA"), 140).Shadow(0, 5, 12, 0, ui.RGBA(44, 119, 231, .23)).Clip().Children(func() {
		b := base(c, label).Gap(8).Height(h).PaddingX(21).Disabled(a.active != nil || a.busy != "")
		if b.Hovered() {
			b.Background(ui.RGBA(0, 50, 175, .12))
		}
		if b.Pressed() {
			b.Background(ui.RGBA(0, 50, 175, .25))
		}
		b.OnClick(func() { a.launch(g, false) }).Children(func() { icon(c, symbol, 17.5, white); txt(c, label, 15, 610, white) })
		if multi {
			ui.Box(c).Size(1, 17).Background(ui.RGBA(255, 255, 255, .41))
			more := base(c, "选择启动方式").Size(34, h).Tooltip("选择启动方式")
			if more.Hovered() {
				more.Background(ui.RGBA(0, 40, 130, .14))
			}
			more.Menu(func(m *ui.Menu) {
				for _, mode := range g.choices() {
					if m.Item(g.modeTitle(mode)).Checked(mode == g.Mode).Chosen() {
						a.switching(g, mode)
					}
				}
			}).Children(func() { icon(c, "down", 16, white) })
		}
	})
}

func (a *App) heart(c *ui.Context, g *Game, size float32, round bool) ui.Element {
	name := "heart"
	color := palette(c).body
	label := "加入收藏"
	if g.Favorite {
		name = "liked"
		color = palette(c).coral
		label = "取消收藏"
	}
	r := float32(11)
	if round {
		r = size / 2
	}
	b := base(c, label).Size(size, size).Radius(r).Tooltip(label).Background(palette(c).face).Border(1, ui.RGBA(105, 135, 174, .19)).Shadow(0, 2, 6, 0, ui.RGBA(34, 74, 130, .055))
	if b.Hovered() {
		color = palette(c).coral
		b.Background(palette(c).blush)
	}
	return b.OnClick(func() { a.favorite(g) }).Children(func() { icon(c, name, size*.47, color) })
}

func (a *App) hero(c *ui.Context, s metrics, g *Game) {
	img := a.art(g, true)
	small := s.main < 820
	title := float32(37)
	left := float32(38)
	if small {
		title = 29
		left = 25
	} else if s.main > 1120 {
		title = 43
		left = 46
	}
	if utf8.RuneCountInString(g.Title) > 17 {
		title *= .82
	}
	box := ui.Box(c.Key("hero-"+g.ID)).Width(s.main).Height(s.hero).Shrink(0).Radius(19).Background(palette(c).face).Shadow(0, 5, 19, 0, ui.RGBA(54, 89, 143, .08)).Clip()
	box.Children(func() {
		if img != nil {
			place(ui.Image(c, img)).Fit(ui.Cover)
		} else {
			place(ui.Box(c)).Gradient(ui.Hex("#EFF7FF"), ui.Hex("#B6DBFF"), 105)
			ui.Image(c, palette(c).scene).Size(s.main*.64, s.main*.64*280/230).Absolute().Right(0).Top(-s.main * .17)
			if poster := a.art(g, false); poster != nil {
				ui.Image(c, poster).Absolute().Right(s.main*.12).Top(-10).Size(s.hero*.74, s.hero*1.11).Radius(12).Rotate(7)
			}
		}
		if a.lib.Night {
			end := float32(.68)
			if g.Alternate != "" && g.Banner == "" {
				end = .44
			}
			place(ui.Box(c)).LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(26, 41, 67, 1), At: 0}, {Color: ui.RGBA(28, 44, 74, .995), At: .24}, {Color: ui.RGBA(32, 47, 76, .94), At: .315}, {Color: ui.RGBA(32, 47, 76, .11), At: end}, {Color: ui.RGBA(18, 28, 47, .04), At: 1},
			}})
		} else if g.Alternate != "" && g.Banner == "" {
			place(ui.Box(c)).LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(246, 250, 255, .95), At: 0}, {Color: ui.RGBA(250, 252, 255, .78), At: .26}, {Color: ui.RGBA(255, 255, 255, 0), At: .46},
			}})
		} else {
			place(ui.Box(c)).LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(242, 248, 255, .99), At: 0}, {Color: ui.RGBA(248, 251, 255, .96), At: .31}, {Color: ui.RGBA(247, 251, 255, .72), At: .45}, {Color: ui.RGBA(236, 245, 255, 0), At: .73},
			}})
		}
		place(ui.Box(c)).Radius(19).Border(1, ui.RGBA(103, 135, 182, .15))
		ui.Column(c).FillHeight().ZIndex(2).Width(s.main*.52).Padding(0, 0, 0, left).Justify(ui.Center).AlignItems(ui.Start).Children(func() {
			ui.Row(c).Gap(7).Margin(0, 0, s.hero*.046).Children(func() {
				symbol := "sun"
				if a.lib.Night {
					symbol = "moon"
				}
				label := "本机游戏"
				if !a.ready[g.ID] {
					label = "书架精选"
					symbol = "spark"
				} else if g.Last > 0 {
					label = "最近游玩"
					symbol = "time"
				}
				icon(c, symbol, 16, palette(c).blue)
				txt(c, label, 12.5, 610, palette(c).blue).LetterSpacing(.8)
				if a.ready[g.ID] {
					ui.Box(c).Size(19, 1).Background(ui.Hex("#B4CBE8")).Margin(0, 3)
					txt(c, g.modeTitle(g.Mode), 12.5, 510, palette(c).body)
				}
			})
			head := base(c, "查看"+g.Title).MaxWidth(s.main * .47).OnClick(func() { a.openSheet("detail", g) })
			head.Children(func() { txt(c, g.Title, title, 740, palette(c).ink).LetterSpacing(-.7).Shrink(1) })
			if g.Original != "" && g.Original != g.Title {
				txt(c, g.Original, 13.3, 480, palette(c).muted).LetterSpacing(1.6).Margin(4, 0, 0).MaxWidth(s.main * .39)
			}
			if g.Brand != "" || g.Year != "" || g.Last > 0 {
				row := []string{}
				if g.Brand != "" {
					row = append(row, g.Brand)
				}
				if g.Year != "" {
					row = append(row, g.Year)
				}
				if g.Last > 0 {
					row = append(row, clockText(g.Seconds))
				}
				txt(c, strings.Join(row, "   ·   "), 13.6, 520, palette(c).body).Margin(s.hero*.047, 0, 0).MaxWidth(s.main * .38)
			}
			height := float32(43)
			if small {
				height = 39
			}
			ui.Row(c).Margin(s.hero*.092, 0, 0).Gap(11).Children(func() {
				a.play(c, g, height)
				a.heart(c, g, height, false)
				b := base(c, "游戏详情").Tooltip("游戏详情").Size(height, height).Radius(11).Background(palette(c).face).Border(1, ui.RGBA(110, 133, 158, .19)).Shadow(0, 2, 6, 0, ui.RGBA(34, 74, 130, .055))
				if b.Hovered() {
					b.Background(palette(c).ice)
				}
				b.OnClick(func() { a.openSheet("detail", g) }).Children(func() { icon(c, "more", 21, palette(c).body) })
			})
		})
	})
}

func (a *App) poster(c *ui.Context, g *Game, w, h, r float32) {
	frame := ui.Box(c).Size(w, h).Radius(r).Clip().Background(palette(c).ice)
	// Keep room for the cover even while the next row is outside the viewport.
	if len(a.lib.Games) > 8 && w != 192 && !frame.InViewMargin(400, 0) {
		return
	}
	frame.Children(func() {
		if cover := a.art(g, false); cover != nil {
			place(ui.Image(c, cover)).Fit(ui.Cover)
		} else {
			place(ui.Box(c)).Gradient(palette(c).navTop, palette(c).sky, 145)
			ui.Image(c, palette(c).scene).Size(w, w*280/230).Absolute().Bottom(0).ZIndex(1)
			if w > 90 {
				ui.Column(c).Absolute().Top(0).Left(0).Width(w).ZIndex(2).Padding(w*.17, 12, 0).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Image(c, markArt).Size(28, 28)
					ui.Text(c, g.Title).MaxLines(3).TextAlign(ui.Center).FontSize(min(19, w*.1)).FontWeight(650).TextColor(palette(c).ink)
				})
			}
		}
		place(ui.Box(c)).Radius(r).Border(.7, ui.RGBA(27, 62, 107, .11))
	})
}

func (a *App) gameMenu(g *Game) func(*ui.Menu) {
	return func(m *ui.Menu) {
		label := "开始游戏"
		if !a.ready[g.ID] {
			label = "关联目录…"
		}
		if m.Item(label).Chosen() {
			a.launch(g, false)
		}
		if m.Item("作品详情").Chosen() {
			a.openSheet("detail", g)
		}
		if m.Item("设为首页主图").Chosen() {
			a.feature(g)
		}
		if m.Item("我的收藏").Checked(g.Favorite).Chosen() {
			a.favorite(g)
		}
		m.Submenu("游玩进度", func(sm *ui.Menu) {
			for i, n := range states {
				if sm.Item(n).Checked(g.State == i).Chosen() {
					g.State = i
					a.persist()
				}
			}
		})
		m.Separator()
		if m.Item("编辑资料…").Chosen() {
			a.openSheet("edit", g)
		}
		if m.Item("在 Finder 中查看").Disabled(!a.ready[g.ID]).Chosen() {
			reveal(g)
		}
		if m.Item("从游戏库移除…").Disabled(a.active != nil).Chosen() {
			a.openSheet("remove", g)
		}
	}
}

func (a *App) card(c *ui.Context, s metrics, g *Game) {
	w := s.card
	h := w * 1.5
	b := base(c.Key(g.ID), "详情 · "+g.Title).Column().Width(w).AlignItems(ui.Stretch).Justify(ui.Start).Radius(12)
	b.OnClick(func() { a.openSheet("detail", g) }).ContextMenu(a.gameMenu(g))
	hover := b.Hovered() || b.FocusVisible()
	t := b.AnimateWith("lift", blend(hover), fast.Duration, fast.Ease)
	b.Children(func() {
		box := ui.Box(c).Size(w, h).Radius(12).Shadow(0, 3+3*t, 9+7*t, 0, ui.RGBA(20, 50, 95, .12+t*.07)).Translate(0, -3*t)
		box.Children(func() {
			a.poster(c, g, w, h, 12)
			if hover {
				ui.Box(c).Absolute().Left(0).Bottom(0).Right(0).Height(58).Gradient(ui.RGBA(12, 21, 51, 0), ui.RGBA(14, 26, 54, .68), 180).Radius(0, 0, 12, 12)
				ui.Row(c).Absolute().Bottom(12).Left(12).Gap(5).Children(func() {
					if a.ready[g.ID] {
						icon(c, "play", 13.5, white)
						txt(c, g.modeTitle(g.Mode), 12.2, 540, white)
					} else {
						icon(c, "link", 14, white)
						txt(c, "待关联", 12.2, 540, white)
					}
				})
			}
			if hover || g.Favorite {
				a.heart(c, g, 29, true).Absolute().Right(9).Top(9)
			}
		})
		fg := palette(c).ink
		if hover {
			fg = palette(c).blue
		}
		txt(c, g.Title, 14.4, 610, fg).Margin(11, 0, 0)
		label := g.Brand
		if label == "" {
			if g.Folder != "" {
				label = filepath.Base(g.Folder)
			} else {
				label = "未关联"
			}
		}
		ui.Row(c).Gap(5).Margin(4, 0, 0).Children(func() {
			if a.ready[g.ID] {
				dot(c, 5.5, palette(c).azure)
			}
			txt(c, label, 12.5, 450, palette(c).muted).Shrink(1)
		})
	})
}

func (a *App) listItem(c *ui.Context, s metrics, g *Game) {
	b := base(c.Key(g.ID), g.Title).Justify(ui.Start).Padding(9, 12).Radius(10).Gap(16).Height(88)
	if b.Hovered() {
		b.Background(palette(c).ice)
	}
	b.OnClick(func() { a.openSheet("detail", g) }).ContextMenu(a.gameMenu(g)).Children(func() {
		a.poster(c, g, 46, 69, 6)
		ui.Column(c).Grow(1).Gap(5).MinWidth(0).Children(func() {
			txt(c, g.Title, 15, 600, palette(c).ink)
			txt(c, g.Brand, 12.7, 450, palette(c).muted)
		})
		txt(c, states[g.State], 13, 500, palette(c).body).Width(73)
		if s.main > 820 {
			txt(c, dateText(g.Last), 12.8, 480, palette(c).muted).Width(110)
		}
		col := palette(c).muted
		n := "待关联"
		if a.ready[g.ID] {
			n = g.modeTitle(g.Mode)
			col = palette(c).blue
		}
		txt(c, n, 12.8, 530, col).Width(120)
		a.heart(c, g, 31, true)
		icon(c, "right", 16, palette(c).light)
	})
}

func (a *App) history(c *ui.Context, rows []*Game, s metrics) {
	ids := map[string]bool{}
	for _, g := range rows {
		ids[g.ID] = true
	}
	if len(rows) == 0 {
		a.empty(c, s)
		return
	}
	lastDay := ""
	for i, p := range a.lib.History {
		if !ids[p.GameID] {
			continue
		}
		g := a.lib.game(p.GameID)
		day, clock := dayAndTime(p.Start)
		if day != lastDay {
			txt(c, day, 16, 650, palette(c).ink).Margin(6, 0, 12)
			lastDay = day
		}
		b := base(c.Key(fmt.Sprintf("play-%d", i)), g.Title).Height(74).Justify(ui.Start).Gap(15).Radius(10).PaddingX(12)
		if b.Hovered() {
			b.Background(palette(c).ice)
		}
		b.OnClick(func() { a.openSheet("detail", g) }).Children(func() {
			txt(c, clock, 13, 500, palette(c).muted).Width(52)
			a.poster(c, g, 38, 57, 6)
			txt(c, g.Title, 15, 590, palette(c).ink).Grow(1).MinWidth(0)
			txt(c, g.modeTitle(p.Mode), 13, 500, palette(c).muted).Width(128)
			txt(c, clockText(p.Seconds), 13, 550, palette(c).body).Width(100)
			icon(c, "right", 15, palette(c).muted)
		})
	}
}
