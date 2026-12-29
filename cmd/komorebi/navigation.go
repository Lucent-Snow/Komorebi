package main

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

type route struct{ key, icon, title string }

const (
	navLibrary = iota
	navFavorites
	navRecent
	navLocal
	navProgress // Progress pages follow Game.State, starting with 未分类.
)

var navigation = [...]route{
	navLibrary:   {"library", "library", "游戏库"},
	navFavorites: {"fav", "heart", "我的收藏"},
	navRecent:    {"recent", "time", "游玩记录"},
	navLocal:     {"local", "screen", "本机游戏"},
	navProgress:  {"s0", "book", states[0]},
	{"s1", "bookmark", states[1]},
	{"s2", "go", states[2]},
	{"s3", "done", states[3]},
	{"s4", "pause", states[4]},
}

func (a *App) navIndex() int {
	for i, n := range navigation {
		if n.key == a.page {
			return i
		}
	}
	return navLibrary
}

func (a *App) title() string { return navigation[a.navIndex()].title }

type navCounts [len(navigation)]int

// Counts describe the destination before a search. History lists sessions,
// so two visits to one game count as two records.
func (a *App) sidebarCounts() navCounts {
	counts := navCounts{navLibrary: len(a.lib.Games), navRecent: len(a.lib.History)}
	for _, g := range a.lib.Games {
		if g.Favorite {
			counts[navFavorites]++
		}
		if a.ready[g.ID] {
			counts[navLocal]++
		}
		if g.State >= 0 && g.State < len(counts)-navProgress {
			counts[navProgress+g.State]++
		}
	}
	return counts
}

func (a *App) clearQuery() {
	a.query = ""
	a.scroller.Y = 0
}

func (a *App) searchLibrary(c *ui.Context) {
	query := a.query
	a.navigate("library")
	a.query = query
	if a.lib.InstalledOnly {
		a.lib.InstalledOnly = false
		a.persist()
	}
	a.search.SelectAll(c)
}

func (a *App) shortcuts(c *ui.Context) {
	if a.sheetOpen {
		return
	}
	c.OnShortcut(ui.Cmd, ui.KeyO, func() { a.askFolder("") })
	c.OnShortcut(ui.Cmd, ui.KeyComma, func() { a.openSheet("settings", nil) })
	if len(a.lib.Games) == 0 {
		return
	}
	c.OnShortcut(ui.Cmd, ui.KeyF, func() { a.search.SelectAll(c) })
	c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyF, func() { a.searchLibrary(c) })
	if a.query != "" {
		c.OnShortcut(0, ui.KeyEscape, a.clearQuery)
	}
	for i, item := range navigation {
		c.OnShortcut(ui.Cmd, ui.Key1+ui.Key(i), func() {
			if i >= navProgress {
				a.progressOpen = true
			}
			a.navigate(item.key)
		})
	}
}

// Move only the highlight. The buttons keep their layout and hit targets
// as the animation changes direction or the window resizes.
func (a *App) navGroup(c *ui.Context, first, end, selected int, height, gap float32) {
	group := ui.Column(c).Gap(gap).Shrink(0)
	row := min(max(first, selected), end-1) - first
	at := group.AnimateTo("row", float32(row), fast)
	opacity := group.AnimateTo("selection", blend(selected >= first && selected < end), fast)
	group.Children(func() {
		if opacity > 0 {
			ui.Box(c.Key("selection")).Absolute().Left(0).Right(0).Top(at * (height + gap)).Height(height).
				Radius(10).Background(palette(c).selection.Alpha(opacity)).ZIndex(-1).PassThrough()
		}
		for i := first; i < end; i++ {
			a.navItem(c, i, a.results.counts[i], height)
		}
	})
}

func (a *App) progressNav(c *ui.Context, selected int, height, gap float32) {
	p := palette(c)
	part := ui.CollapsibleBase(c.Key("progress"), &a.progressOpen)
	t := part.Progress()
	b := part.Trigger.Label("游玩进度").Cursor(ui.CursorPointer).AlignItems(ui.Center).FillWidth().Height(height).Radius(10).PaddingX(13)
	fg := p.body
	if selected >= navProgress && t < 1 {
		fg = p.body.Mix(p.blue, 1-t)
		b.Background(p.selection.Alpha(1 - t))
	} else if b.Hovered() {
		b.Background(p.navHover)
	}
	if b.Pressed() {
		b.Background(p.pressed)
	}
	if selected >= navProgress && !a.progressOpen {
		b.Description(navigation[selected].title).Current(ui.CurrentPage)
	}
	b.Children(func() {
		icon(c, "right", 18.5, fg).Rotate(90 * t)
		txt(c, "游玩进度", 14.4, 530, fg).Margin(0, 0, 0, 10)
		if selected >= navProgress && t < 1 {
			ui.Spacer(c)
			txt(c, navigation[selected].title, 12.5, 550, p.blue.Alpha(1-t))
		}
	})
	panel := part.Panel(func() {
		a.navGroup(c, navProgress, len(navigation), selected, height-2, gap)
	})
	if panel.Valid() {
		panel.Padding(0, 0, 0, 8).Disabled(!a.progressOpen).DimDisabled(false).AccessHidden(!a.progressOpen)
	}
}

func (a *App) navItem(c *ui.Context, i, count int, height float32) {
	p := palette(c)
	item := navigation[i]
	selected := a.page == item.key
	b := base(c.Key(item.key), item.title).Justify(ui.Start).FillWidth().Height(height).Radius(10).PaddingX(13)
	b.KeyShortcuts(ui.Cmd, ui.Key1+ui.Key(i)).Tooltip(item.title + "  ⌘" + strconv.Itoa(i+1))
	digits, unit := strconv.Itoa(count), " 部作品"
	if i == navRecent {
		unit = " 条记录"
	}
	b.Description(digits + unit)
	fg, number := p.body, p.muted
	weight := 480
	if selected {
		b.Current(ui.CurrentPage)
		fg, number, weight = p.blue, p.blue, 620
	} else if b.Hovered() {
		b.Background(p.navHover)
		fg = p.ink
	}
	if b.Pressed() {
		b.Background(p.pressed)
	}
	b.OnClick(func() { a.navigate(item.key) }).Children(func() {
		name := item.icon
		if selected && i == navFavorites {
			name = "liked"
		}
		icon(c, name, 18.5, fg)
		txt(c, item.title, 14.4, weight, fg).Margin(0, 0, 0, 10)
		if count > 0 {
			ui.Spacer(c)
			txt(c, digits, 12.5, 550, number)
		}
	})
}

type shelfView int

const (
	regularGrid shelfView = iota
	compactGrid
	listView
)

var shelfViews = [...]struct {
	label string
	icon  *ui.SVG
}{
	regularGrid: {"封面网格", svgIcons["grid"]},
	compactGrid: {"紧凑网格", ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="currentColor"><path d="M3 3h4v4H3zM10 3h4v4h-4zM17 3h4v4h-4zM3 10h4v4H3zM10 10h4v4h-4zM17 10h4v4h-4zM3 17h4v4H3zM10 17h4v4h-4zM17 17h4v4h-4z"/></svg>`))},
	listView:    {"列表视图", svgIcons["list"]},
}

func (a *App) shelfView() shelfView {
	if a.lib.List {
		return listView
	}
	if a.lib.Compact {
		return compactGrid
	}
	return regularGrid
}

func (a *App) changeView(mode shelfView) {
	if a.shelfView() == mode {
		return
	}
	a.lib.List = mode == listView
	if !a.lib.List {
		a.lib.Compact = mode == compactGrid
	}
	a.persist()
}

func (a *App) viewPicker(c *ui.Context) {
	p := palette(c)
	mode := a.shelfView()
	ui.Row(c).Role(ui.RoleRadioGroup).Label("书架布局").Background(p.ice).Radius(9).Padding(3).Gap(1).Children(func() {
		for i, option := range shelfViews {
			active := mode == shelfView(i)
			b := base(c, option.label).Size(32, 26).Radius(6).Tooltip(option.label).Role(ui.RoleRadio).Checked(active)
			fg := p.muted
			if active {
				b.Background(p.face).Shadow(0, 1, 3, 0, ui.RGBA(42, 72, 115, .13))
				fg = p.blue
			} else if b.Hovered() {
				fg = p.ink
			}
			b.OnClick(func() { a.changeView(shelfView(i)) }).Children(func() {
				ui.Icon(c, option.icon).Size(16, 16).TextColor(fg)
			})
		}
	})
}
