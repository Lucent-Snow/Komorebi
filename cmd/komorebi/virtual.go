package main

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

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
	plays  []shelfPlay
}

type shelfPlay struct {
	Play
	game       *Game
	occurrence int
}

// Keep just the matching plays and their games. The temporary ID lookup
// goes away after a query, as do the filtered games with no surviving play.
func (r *shelfResults) indexHistory() {
	games := make(map[string]*Game)
	for _, p := range r.lib.History {
		games[p.GameID] = nil
	}
	rows := make([]*Game, 0, min(len(games), len(r.rows)))
	for _, g := range r.rows {
		if _, ok := games[g.ID]; ok {
			games[g.ID] = g
			rows = append(rows, g)
		}
	}
	r.rows = rows
	// A repeated play must still have a unique row key. Inserting a new
	// session, including at the history limit, leaves other keys intact.
	seen := make(map[Play]int)
	for _, p := range r.lib.History {
		if g := games[p.GameID]; g != nil {
			r.plays = append(r.plays, shelfPlay{p, g, seen[p]})
			seen[p]++
		}
	}
}

func (a *App) shelfRows() []*Game {
	key := viewportFilter{a.page, a.query, a.lib.Sort, a.lib.InstalledOnly}
	if a.results.lib != a.lib || a.results.counts[navRecent] != len(a.lib.History) ||
		a.results.counts[navLibrary] != len(a.lib.Games) {
		a.results = shelfResults{lib: a.lib, counts: a.sidebarCounts()}
	}
	if a.results.key != key || a.results.rows == nil {
		a.viewport.rebuilt = true
		a.results.key = key
		a.results.plays = nil
		a.results.rows = a.lib.filtered(key.page, key.query, a.ready)
		if key.page == "recent" {
			a.results.indexHistory()
		}
		if a.results.rows == nil {
			a.results.rows = []*Game{}
		}
	}
	return a.results.rows
}

type shelfViewport struct {
	list         ui.ListState
	filter       viewportFilter
	cols, keyCol int
	rebuilt      bool
	focus        shelfFocus
}

// Bind only the control using the keyboard. A handle per card would be
// retained by the window long after a virtual row went out of view.
type shelfFocus struct {
	handle     ui.Handle
	game, part string
	restore    bool
}

func (f *shelfFocus) restoring(g *Game, part string) bool {
	return f.restore && f.game == g.ID && f.part == part
}

func (f *shelfFocus) control(b ui.Element, g *Game, part string) ui.Element {
	if f.restoring(g, part) && !b.IsDisabled() {
		f.restore = false
		b.Focus()
	}
	if b.FocusVisible() {
		b.Bind(&f.handle)
		f.game, f.part = g.ID, part
	}
	return b
}

func (a *App) virtualList(c *ui.Context, s metrics, cols, count int) ui.Element {
	v := &a.viewport
	first, last := 0, -1
	if v.cols != cols || v.rebuilt {
		first, last = v.list.Visible()
	}
	v.focus.restore = false
	switch {
	case v.filter != a.results.key:
		if v.cols != cols {
			v.list = ui.ListState{Handle: v.list.Handle}
		}
		a.scroller.Y = 0
		v.keyCol = 0
		v.list.ScrollTo(0, ui.Start)
	case v.cols != cols:
		// Preserve the inset of a partially scrolled banner. When a game
		// anchors the list, discard old height estimates and remap the row.
		if first != 0 || a.scroller.Y == 0 {
			v.list = ui.ListState{Handle: v.list.Handle}
		}
		v.keyCol = 0
		if v.cols > 0 && cols > 0 {
			target := (first - 1) * v.cols
			if !a.sheetOpen && v.focus.handle.Focused(c) {
				i := slices.IndexFunc(a.results.rows, func(g *Game) bool { return g.ID == v.focus.game })
				if i >= max(0, target) && i < last*v.cols {
					v.focus.restore = true
					target = i
				}
			}
			if target >= 0 {
				v.list.ScrollTo(1+target/cols, ui.Start)
			}
		}
	case v.rebuilt && first > 0 && cols > 1 && a.scroller.Y > 0:
		// A game may land in a different column after inserts and removals.
		// Key the regrouped rows by that column so MyGo keeps the same inset.
		id := v.list.Key(first)
		i := slices.IndexFunc(a.results.rows, func(g *Game) bool { return g.ID == id })
		if i >= 0 {
			v.keyCol = i % cols
		}
	}
	v.filter, v.cols, v.rebuilt = a.results.key, cols, false
	return ui.List(c.Key("scroll"), &v.list, count).TrackScroll(&a.scroller).Grow(1).Padding(0, s.pad, 46)
}

func (a *App) shelf(c *ui.Context, rows []*Game, s metrics) {
	if a.page == "recent" && len(a.lib.Games) > 0 {
		a.history(c, s)
		return
	}
	cols := s.cols
	if a.lib.List {
		cols = 1
	}
	count := 1 + (len(rows)+cols-1)/cols
	list := a.virtualList(c, s, cols, count)
	keyCol := a.viewport.keyCol
	key := func(i int) any {
		if i == 0 {
			return -1
		}
		return rows[min((i-1)*cols+keyCol, len(rows)-1)].ID
	}
	list.ItemKey(key).Rows(func(row ui.ListRow) {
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
