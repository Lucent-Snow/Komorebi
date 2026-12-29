package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

type shelfAction struct {
	label, icon, route string
	disabled, running  bool
}

func (a *App) shelfAction(g *Game) shelfAction {
	act := shelfAction{label: "开始游戏", icon: "play", route: g.modeTitle(g.Mode), disabled: a.active != nil || a.busy != ""}
	switch {
	case a.active != nil && a.active.ID == g.ID:
		act.label, act.icon, act.route, act.running = "运行中", "screen", g.modeTitle(a.active.Mode), true
	case !a.ready[g.ID]:
		act.label, act.icon, act.route = "关联目录", "link", "待关联"
	case g.Last > 0:
		act.label = "启动游戏"
	}
	return act
}

// A missing directory can come back while the shelf is open. An explicit
// link action must never turn into a launch just because the files reappear.
func (a *App) startFromShelf(g *Game) {
	if a.active != nil || a.busy != "" {
		return
	}
	if !a.ready[g.ID] {
		a.askFolder(g.ID)
		return
	}
	a.launch(g, false)
}

func (a *App) play(c *ui.Context, g *Game, h float32) {
	act := a.shelfAction(g)
	choices := g.choices()
	primary := ui.Row(c).Height(h).Radius(12).Clip()
	fg := white
	if act.disabled {
		fg = palette(c).body
		primary.Background(palette(c).sky)
	} else {
		primary.Gradient(ui.Hex("#2671DC"), ui.Hex("#1557C7"), 140).Shadow(0, 4, 10, 0, ui.RGBA(44, 104, 210, .21))
	}
	primary.Children(func() {
		b := base(c, act.label).Description(g.Title + " · " + act.route).Gap(8).Height(h).PaddingX(21)
		b.Disabled(act.disabled).DimDisabled(false).FocusRingOffset(-3).FocusRingColor(white)
		if b.Hovered() {
			b.Background(ui.RGBA(0, 40, 130, .14))
		}
		if b.Pressed() {
			b.Background(ui.RGBA(0, 40, 130, .28))
		}
		b.OnClick(func() { a.startFromShelf(g) }).Children(func() {
			icon(c, act.icon, 17.5, fg)
			txt(c, act.label, 15, 610, fg)
		})
		if len(choices) > 1 && a.ready[g.ID] {
			ui.Box(c).Size(1, 18).Background(fg.Alpha(.4))
			more := base(c, "选择启动方式").Size(37, h).Tooltip("选择启动方式").Disabled(act.running || a.busy != "")
			more.FocusRingOffset(-3).FocusRingColor(fg)
			if more.Hovered() {
				more.Background(ui.RGBA(0, 40, 130, .14))
			}
			more.Menu(func(m *ui.Menu) {
				for _, mode := range choices {
					if m.Item(g.modeTitle(mode)).Checked(mode == g.Mode).Chosen() {
						a.switching(g, mode)
					}
				}
			}).Children(func() { icon(c, "down", 16, fg) })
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
	b := base(c, label).Description(g.Title).Size(size, size).Radius(r).Tooltip(label).Background(palette(c).face).Border(1, ui.RGBA(105, 135, 174, .19)).Shadow(0, 2, 6, 0, ui.RGBA(34, 74, 130, .055))
	if b.Hovered() || b.FocusVisible() {
		color = palette(c).coral
		b.Background(palette(c).blush)
	}
	return b.OnClick(func() { a.favorite(g) }).Children(func() { icon(c, name, size*.47, color) })
}

// Fade the illustration from its actual left edge, including in dark mode.
// The foreground stays readable over either light or dark user artwork.
func (a *App) heroArt(c *ui.Context, s metrics, g *Game) {
	p := palette(c)
	bg := p.navTop
	start, end := float32(.34), float32(.76)
	banner := a.art(g, true)
	if banner != nil {
		place(ui.Image(c, banner)).Fit(ui.Cover)
		if g.Alternate != "" && g.Banner == "" {
			end = .65
		}
	} else {
		w := min(s.main*.59, s.hero*1.78)
		start = 1 - w/s.main
		end = start + (1-start)*.48
		ui.Image(c, p.scene).Size(w, w*280/230).Absolute().Right(0).Top(-w * .215)
	}
	place(ui.Box(c)).LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: p.face, At: 0},
		{Color: bg, At: start},
		{Color: bg.Alpha(.86), At: max(.52, start+(end-start)*.33)},
		{Color: bg.Alpha(0), At: end},
	}})
	if banner == nil {
		if cover := a.art(g, false); cover != nil {
			h := s.hero * .8
			ui.Image(c, cover).Fit(ui.Cover).Size(h*2/3, h).Radius(10).Absolute().
				Right(s.main*.23-h/3).Top((s.hero-h)/2).Rotate(5).
				Shadow(0, 5, 16, 0, ui.RGBA(15, 37, 76, .25))
		}
	}
	place(ui.Box(c)).Radius(19).Border(1, ui.RGBA(103, 135, 182, .15))
}

func (a *App) hero(c *ui.Context, s metrics, g *Game) {
	p := palette(c)
	left := min(46, s.main*.04)
	width := s.main * .48
	title := min(43, s.hero*.128)
	if w, _ := c.MeasureText(0, ui.Span{Text: g.Title, Size: title, Weight: 690}); w > width {
		title *= .85
	}
	box := ui.Box(c.Key("hero-"+g.ID)).Width(s.main).Height(s.hero).Shrink(0).Radius(19).Background(p.sky).Shadow(0, 5, 19, 0, ui.RGBA(54, 89, 143, .08)).Clip()
	box.Children(func() {
		a.heroArt(c, s, g)
		ui.Column(c).FillHeight().ZIndex(2).Width(width).Margin(0, 0, 0, left).Justify(ui.Center).AlignItems(ui.Start).Children(func() {
			ui.Row(c).Gap(7).Margin(0, 0, s.hero*.043).Children(func() {
				label, symbol := "本机游戏", "sun"
				if a.lib.Night {
					symbol = "moon"
				}
				if !a.ready[g.ID] {
					label, symbol = "待关联", "link"
				} else if g.ID == a.lib.Pinned {
					label, symbol = "固定作品", "bookmark"
				} else if g.Last > 0 {
					label, symbol = "最近游玩", "time"
				}
				icon(c, symbol, 16, p.blue)
				txt(c, label, 12.5, 610, p.blue).LetterSpacing(.8)
				if a.ready[g.ID] {
					ui.Box(c).Size(19, 1).Background(p.light.Alpha(.65)).Margin(0, 3)
					txt(c, g.modeTitle(g.Mode), 12.5, 510, p.body)
				}
			})
			head := base(c, "查看"+g.Title).MaxWidth(width).Justify(ui.Start).Tooltip(g.Title)
			fg := p.ink
			if head.Hovered() || head.FocusVisible() {
				fg = p.blue
			}
			head.OnClick(func() { a.openSheet("detail", g) }).Children(func() {
				ui.Text(c, g.Title).FontSize(title).FontWeight(690).LineHeight(1.16).TextColor(fg).MaxLines(2).MaxWidth(width)
			})
			if s.hero >= 210 && g.Original != "" && g.Original != g.Title {
				txt(c, g.Original, 13.3, 480, p.body).LetterSpacing(.7).Margin(5, 0, 0).MaxWidth(width).Tooltip(g.Original)
			}
			if g.Brand != "" || g.Year != "" || g.Last > 0 {
				info := []string{}
				if g.Year != "" {
					info = append(info, g.Year)
				}
				if g.Last > 0 {
					info = append(info, "累计 "+clockText(g.Seconds))
				}
				ui.Row(c).Margin(s.hero*.042, 0, 0).MaxWidth(width).Gap(10).Children(func() {
					if g.Brand != "" {
						txt(c, g.Brand, 13.4, 520, p.body).Shrink(1).MinWidth(0).Tooltip(g.Brand)
						if len(info) > 0 {
							dot(c, 3, p.light)
						}
					}
					if len(info) > 0 {
						txt(c, strings.Join(info, "   ·   "), 13.4, 500, p.body).MaxWidth(width * .72).Shrink(0)
					}
				})
			}
			height := min(43, s.hero*.17)
			ui.Row(c).Margin(s.hero*.085, 0, 0).Gap(11).Children(func() {
				a.play(c, g, height)
				a.heart(c, g, height, false)
				b := base(c, "游戏详情").Tooltip("游戏详情").Size(height, height).Radius(11).Background(p.face).Border(1, p.edge).Shadow(0, 2, 6, 0, ui.RGBA(34, 74, 130, .055))
				if b.Hovered() || b.FocusVisible() {
					b.Background(p.ice)
				}
				b.OnClick(func() { a.openSheet("detail", g) }).Children(func() { icon(c, "info", 20, p.body) })
			})
		})
	})
}

// The same title gets the same illustration in the grid, list and details.
// Reuse four small vector scenes, including when a thumbnail is resized.
func jacketScene(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="160" height="128" viewBox="0 0 160 128" fill="currentColor">` + shapes + `</svg>`))
}

var jackets = [...]struct {
	tint ui.Color
	art  *ui.SVG
}{
	{ui.Hex("#CF7866"), jacketScene(`
		<circle cx="112" cy="48" r="26" fill="#FFF6CF"/>
		<path d="M0 49Q38 30 88 60T160 62V128H0Z" opacity=".33"/>
		<path d="M160 53Q124 58 76 81T0 75V128H160Z" opacity=".52"/>
		<path d="M0 66Q30 69 70 94T160 98V128H0Z"/>
		<path d="M78 20Q114 12 155 17Q129 20 78 20ZM54 44L119 39L93 44Z" fill="#fff" opacity=".5"/>
		<path d="M24 25q6 -2 9 2q2 -6 9 -7M51 34q5 -1 8 3q2 -5 7 -6M34 10q5 0 6 3q3 -4 7 -4" fill="none" stroke="currentColor" stroke-width="1.5"/>
	`)},
	{ui.Hex("#258B88"), jacketScene(`
		<circle cx="57" cy="45" r="21" fill="#FFFCDB"/>
		<path d="M0 38L29 54L41 49L61 59L91 41L105 46L160 20V128H0Z" opacity=".32"/>
		<path d="M0 60L43 77L64 73L93 84L160 58V128H0Z" opacity=".53"/>
		<path d="M0 77Q35 72 69 95T160 87V128H0Z"/>
		<path d="M12 28Q24 22 35 25T62 24Q32 31 12 28ZM70 12Q87 7 110 10Q86 16 70 12Z" fill="#fff" opacity=".42"/>
		<path d="M112 35l-9 24h5l-11 20h8L92 99h40l-13 -21h7l-10 -19h5ZM140 6l-12 33h6l-14 26h8l-17 31h52l-12 -26h8l-15 -32h6ZM12 45L2 68h5L-5 90h33L17 68h5Z"/>
	`)},
	{ui.Hex("#397AB8"), jacketScene(`
		<circle cx="110" cy="42" r="23" fill="#FFF7D6"/>
		<path d="M0 59L23 45L49 55L75 47L114 62L160 40V80H0Z" opacity=".32"/>
		<path d="M0 70H160V128H0Z" opacity=".62"/>
		<path d="M0 92Q46 84 94 99T160 99V128H0Z"/>
		<path d="M8 16Q25 12 35 13L69 15Q29 19 8 16ZM61 27L86 24L107 26Z" fill="#fff" opacity=".68"/>
		<path d="M55 29L32 75H55ZM59 44L73 75H59ZM27 79H79L72 85H37Z" fill="#fff"/>
		<path d="M85 74h49M100 78h24M93 84h17M21 91h51M52 96h33" stroke="#fff" opacity=".78"/>
	`)},
	{ui.Hex("#8064AF"), jacketScene(`
		<path d="M111 14A24 24 0 1 0 136 44A22 22 0 0 1 111 14M38 7l2 7 7 2-7 2-2 7-2-7-7-2 7-2ZM74 37l1 5 5 1-5 1-1 5-1-5-5-1 5-1Z" fill="#FFF9DF"/>
		<path d="M0 67L14 54L63 77L105 63L122 67L160 49V128H0Z" opacity=".38"/>
		<path d="M0 74L28 63L72 88L113 89L160 76V128H0Z" opacity=".57"/>
		<path d="M0 95L14 89L24 94L41 81L54 89V99L70 106L92 99V89L100 82L111 89V96L122 91V83L133 76L146 84V90L160 84V128H0Z"/>
		<path d="M40 89h4v5h-4ZM99 90h3v4h-3ZM131 85h4v4h-4Z" fill="#FFE3A0"/>
		<path d="M15 38h2v2h-2ZM74 12h2v2h-2ZM44 50h2v2h-2ZM134 12h2v2h-2Z" fill="#fff"/>
	`)},
}

func bookCover(c *ui.Context, title string, w float32) {
	var n uint32
	for _, r := range title {
		n = n*31 + uint32(r)
	}
	j := jackets[n%uint32(len(jackets))]
	p := palette(c)
	sky := jackets[(n>>8)%uint32(len(jackets))].tint
	top, base := p.face.Mix(sky, .12), p.face.Mix(j.tint, .5)
	ink, tint := p.ink.Mix(j.tint, .26), j.tint
	if c.Theme().Dark {
		top, base = p.ice.Mix(sky, .26), p.face.Mix(j.tint, .82)
		ink, tint = p.ink, p.paper.Mix(j.tint, .34)
	}
	place(ui.Box(c)).Gradient(top, base, 165)
	ui.Image(c, j.art).TextColor(tint).Size(w, w*.8).Absolute().Bottom(0)
	if w > 90 {
		ui.Box(c).Absolute().Top(38).Left(10).Width(w - 20).Height(w*.75 - 38).Center().Children(func() {
			ui.Text(c, title).FontSize(min(21, w*.111)).FontWeight(650).LineHeight(1.22).TextColor(ink).
				MaxWidth(w - 20).MaxLines(3).TextAlign(ui.Center)
		})
	}
}

func (a *App) poster(c *ui.Context, g *Game, w, h, r float32) {
	frame := ui.Box(c).Size(w, h).Shrink(0).Radius(r).Clip().Background(palette(c).ice)
	// Only the selected detail needs its art before the first layout pass.
	// A grid cell can be exactly the same width as the poster in the dialog.
	detail := a.sheetOpen && a.sheet == "detail" && a.selected == g.ID
	if len(a.lib.Games) > 8 && !detail && !frame.InViewMargin(400, 0) {
		return
	}
	frame.Children(func() {
		if cover := a.art(g, false); cover != nil {
			place(ui.Image(c, cover)).Fit(ui.Cover)
		} else {
			bookCover(c, g.Title, w)
		}
		place(ui.Box(c)).Radius(r).Border(.7, ui.RGBA(27, 62, 107, .11))
	})
}

func (a *App) gameMenu(g *Game) func(*ui.Menu) {
	return func(m *ui.Menu) {
		act := a.shelfAction(g)
		if !a.ready[g.ID] && !act.running {
			act.label += "…"
		}
		if m.Item(act.label).Disabled(act.disabled).Chosen() {
			a.startFromShelf(g)
		}
		if m.Item("作品详情").Chosen() {
			a.openSheet("detail", g)
		}
		if m.Item(a.featureLabel(g)).Chosen() {
			a.feature(g)
		}
		if m.Item("我的收藏").Checked(g.Favorite).Chosen() {
			a.favorite(g)
		}
		m.Submenu("游玩进度", func(sm *ui.Menu) {
			for i, n := range states {
				if sm.Item(n).Checked(g.State == i).Chosen() {
					a.setProgress(g, i)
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

// Keep launch and favorite beside the details button. Nesting buttons in
// MyGo hides the inner controls from the accessibility tree.
func (a *App) quickAction(c *ui.Context, g *Game, act shelfAction) ui.Element {
	p := palette(c)
	label := act.label + " · " + g.Title
	b := base(c.Key("quick"), label).Size(34, 34).Radius(17).Disabled(act.disabled)
	b.Description(act.route)
	tip := act.label
	if a.ready[g.ID] {
		tip += " · " + act.route
	}
	b.Tooltip(tip)
	fg, bg := p.blue, p.sky
	if !a.ready[g.ID] {
		fg, bg = p.body, p.ice
	}
	if b.Hovered() || b.FocusVisible() {
		fg, bg = white, ui.Hex("#2067D2")
	}
	if b.Pressed() {
		bg = ui.Hex("#1655B7")
	}
	return b.Background(bg).OnClick(func() { a.startFromShelf(g) }).Children(func() {
		icon(c, act.icon, 17, fg)
	})
}

func (act shelfAction) caption(g *Game, hover bool) string {
	if act.running {
		return act.label
	}
	if hover {
		return act.route
	}
	label := g.Brand
	if label == "" && g.Folder != "" {
		if folder := filepath.Base(g.Folder); folder != g.Title {
			label = folder
		}
	}
	if g.State != 0 {
		if label == "" {
			return states[g.State]
		}
		return states[g.State] + " · " + label
	}
	if label == "" {
		return act.route
	}
	return label
}

func (a *App) card(c *ui.Context, s metrics, g *Game) {
	w := s.card
	h := w * 1.5
	p := palette(c)
	act := a.shelfAction(g)
	card := ui.Box(c.Key(g.ID)).Size(w, h+52).Shrink(0).ContextMenu(a.gameMenu(g))
	card.Children(func() {
		b := base(c.Key("detail"), "详情 · "+g.Title).Column().Fill().AlignItems(ui.Stretch).Justify(ui.Start).Radius(12)
		hover := card.Hovered() || b.FocusVisible() || card.FocusWithin() && !b.Focused()
		t := card.AnimateWith("lift", blend(hover), fast.Duration, fast.Ease)
		b.Description(act.route).Tooltip(g.Title).OnClick(func() { a.openSheet("detail", g) }).Children(func() {
			box := ui.Box(c).Size(w, h).Shrink(0).Radius(12).Shadow(0, 3+3*t, 9+7*t, 0, ui.RGBA(20, 50, 95, .11+t*.07)).Translate(0, -3*t)
			box.Children(func() { a.poster(c, g, w, h, 12) })
			fg := p.ink
			if hover {
				fg = p.blue
			}
			ui.Column(c).Width(w-40).Height(52).Justify(ui.Center).Padding(6, 0, 0).Gap(3).Children(func() {
				txt(c, g.Title, 14.4, 610, fg).TruncateMiddle()
				txt(c, act.caption(g, hover), 12.5, 460, p.body)
			})
		})
		a.quickAction(c, g, act).Absolute().Bottom(6).Right(0)
		if hover || g.Favorite {
			a.heart(c.Key("favorite"), g, 30, true).Absolute().Right(9).Top(9)
		}
	})
}

func (a *App) listItem(c *ui.Context, s metrics, g *Game) {
	p := palette(c)
	act := a.shelfAction(g)
	row := ui.Row(c.Key(g.ID)).Height(88).Shrink(0).Padding(0, 12, 0, 0).Gap(12).Radius(12).ContextMenu(a.gameMenu(g))
	if row.Hovered() || row.FocusWithin() {
		row.Background(p.ice)
	}
	row.Children(func() {
		b := base(c.Key("detail"), g.Title).Justify(ui.Start).PaddingX(12).Radius(10).Gap(16).Height(88).Grow(1).Shrink(1).MinWidth(0)
		b.Description("作品详情 · " + act.route).Tooltip(g.Title).OnClick(func() { a.openSheet("detail", g) }).Children(func() {
			a.poster(c, g, 46, 69, 6)
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				txt(c, g.Title, 15, 600, p.ink).TruncateMiddle()
				if g.Brand != "" {
					txt(c, g.Brand, 12.7, 450, p.muted)
				}
			})
			txt(c, states[g.State], 13, 500, p.body).Width(64).Shrink(0)
			if s.main > 820 {
				txt(c, dateText(g.Last), 12.8, 480, p.muted).Width(106).Shrink(0)
			}
			label, col := act.route, p.blue
			if act.running {
				label = act.label
			} else if !a.ready[g.ID] {
				col = p.muted
			}
			txt(c, label, 12.8, 530, col).Width(116).Shrink(0)
		})
		a.heart(c.Key("favorite"), g, 33, true)
		a.quickAction(c, g, act)
	})
}

func (a *App) history(c *ui.Context, rows []*Game, s metrics) {
	// Only the matching plays determine date boundaries. A virtual row may
	// be built on its own or before the row immediately above it.
	if a.viewport.games == nil {
		a.viewport.games = make(map[string]*Game, len(rows))
	}
	games := a.viewport.games
	clear(games)
	for _, g := range rows {
		games[g.ID] = g
	}
	history := a.lib.History
	matches := a.viewport.matches[:0]
	for i, p := range history {
		if games[p.GameID] != nil {
			matches = append(matches, i)
		}
	}
	a.viewport.matches = matches
	key := func(i int) any {
		if len(matches) == 0 {
			return -1
		}
		j := matches[i]
		p := history[j]
		// Two launches of the same game may share a timestamp. The position
		// from the end also stays the same when a new play is prepended.
		return fmt.Sprintf("play-%d-%d-%s", len(history)-j, p.Start, p.GameID)
	}
	a.virtualList(c, s, 0, max(1, len(matches))).ItemKey(key).Rows(func(row ui.ListRow) {
		if len(matches) == 0 {
			a.empty(c, s)
			return
		}
		i := row.Index
		p := history[matches[i]]
		g := games[p.GameID]
		day, clock := dayAndTime(p.Start)
		previous := ""
		if i > 0 {
			previous, _ = dayAndTime(history[matches[i-1]].Start)
		}
		if day != previous {
			txt(c, day, 16, 650, palette(c).ink).Margin(6, 0, 12)
		}
		b := base(c.Key("play"), g.Title).Height(74).Justify(ui.Start).Gap(15).Radius(10).PaddingX(12)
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
	})
}
