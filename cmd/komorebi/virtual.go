package main

import "github.com/egoist/mygo/ui"

type viewportFilter struct {
	page, query   string
	sort          int
	installedOnly bool
}

// Results are invalidated by saves and by the focus-time filesystem check.
// Scrolling or hovering does not change library membership or search order.
type shelfResults struct {
	lib    *Library
	key    viewportFilter
	rows   []*Game
	counts navCounts
}

func (a *App) shelfRows() []*Game {
	key := viewportFilter{a.page, a.query, a.lib.Sort, a.lib.InstalledOnly}
	if a.results.lib != a.lib {
		a.results = shelfResults{lib: a.lib, counts: a.sidebarCounts()}
	}
	if a.results.key != key || a.results.rows == nil {
		a.results.key = key
		a.results.rows = a.lib.filtered(key.page, key.query, a.ready)
		if a.results.rows == nil {
			a.results.rows = []*Game{}
		}
	}
	return a.results.rows
}

// Each layout keeps its own measured row heights. A grid row has several
// games, a list row one, and history rows are plays rather than games.
type shelfViewport struct {
	grid, list, history ui.ListState
	filter              viewportFilter
	cols                int

	// Reuse the history index buffers, rebuilding their contents whenever
	// the view runs so removals and filtering never leave stale matches.
	games   map[string]*Game
	matches []int
}

func (v *shelfViewport) layout(cols int) *ui.ListState {
	switch cols {
	case 0:
		return &v.history
	case 1:
		return &v.list
	default:
		return &v.grid
	}
}

func (a *App) virtualList(c *ui.Context, s metrics, cols, count int) ui.Element {
	v := &a.viewport
	state := v.layout(cols)
	filter := viewportFilter{a.page, a.query, a.lib.Sort, a.lib.InstalledOnly}
	switch {
	case v.filter != filter:
		// Changing the result set resets both the pixel and the row anchor.
		a.scroller.Y = 0
		state.ScrollTo(0, ui.Start)
	case v.cols != cols:
		// Preserve the first visible game when a resize regroups the grid.
		// Row zero holds the scrolling hero and toolbar in both layouts.
		first, _ := v.layout(v.cols).Visible()
		if first > 0 && v.cols > 0 && cols > 0 && a.scroller.Y > 0 {
			state.ScrollTo(1+(first-1)*v.cols/cols, ui.Start)
		} else if v.layout(v.cols) != state {
			state.ScrollTo(0, ui.Start)
		}
	}
	v.filter, v.cols = filter, cols
	return ui.List(c.Key("scroll"), state, count).TrackScroll(&a.scroller).Grow(1).Padding(0, s.pad, 46)
}

func (a *App) shelf(c *ui.Context, rows []*Game, s metrics) {
	if a.page == "recent" && len(a.lib.Games) > 0 {
		a.history(c, rows, s)
		return
	}
	cols := s.cols
	if a.lib.List {
		cols = 1
	}
	key := func(i int) any {
		if i == 0 {
			return -1
		}
		return rows[(i-1)*cols].ID
	}
	count := 1 + (len(rows)+cols-1)/cols
	a.virtualList(c, s, cols, count).ItemKey(key).Rows(func(row ui.ListRow) {
		if row.Index == 0 {
			if len(a.lib.Games) == 0 {
				a.welcome(c, s)
				return
			}
			if a.page == "library" && a.query == "" && len(rows) > 0 {
				a.hero(c, s, a.featuredGame(rows))
			}
			a.shelfHeader(c, s, len(rows))
			if len(rows) == 0 {
				a.empty(c, s)
			}
			return
		}
		i := (row.Index - 1) * cols
		if cols == 1 {
			a.listItem(c, s, rows[i])
			return
		}
		ui.Row(c).Gap(s.gap).Margin(0, 0, 23, 0).AlignItems(ui.Start).Shrink(0).Children(func() {
			for _, g := range rows[i:min(i+cols, len(rows))] {
				a.card(c, s, g)
			}
		})
	})
}

func (a *App) featuredGame(rows []*Game) *Game {
	if a.lib.Pinned != "" {
		if g := a.lib.game(a.lib.Pinned); g != nil && (!a.lib.InstalledOnly || a.ready[g.ID]) {
			return g
		}
	}
	if g := a.lib.game(a.lib.Featured); g != nil && (!a.lib.InstalledOnly || a.ready[g.ID]) {
		return g
	}
	for _, g := range rows {
		if a.ready[g.ID] {
			return g
		}
	}
	return rows[0]
}
