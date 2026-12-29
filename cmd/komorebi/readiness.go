package main

import (
	"os"
	"time"

	"github.com/Lucent-Snow/Komorebi/internal/gamedir"
)

// Only the selected route's path crosses the worker boundary. Launches still
// call Game.files directly and never rely on the shelf's optimistic cache.
type fileTarget struct {
	path string
	dir  bool
}

func (g *Game) fileTarget() fileTarget {
	if g.Folder == "" {
		return fileTarget{}
	}
	switch g.Mode {
	case native:
		return fileTarget{path: g.Archive}
	case wine:
		return fileTarget{path: g.Executable}
	case mac:
		return fileTarget{path: g.Application, dir: true}
	}
	return fileTarget{path: g.Folder, dir: true}
}

func (t fileTarget) exists() bool {
	if t.path == "" {
		return false
	}
	if t.dir {
		info, err := os.Stat(t.path)
		return err == nil && info.IsDir() && !gamedir.IsDataless(info)
	}
	return regular(t.path)
}

type fileCheck struct {
	id     string
	target fileTarget
	ready  bool
}

// All scheduling and cache updates happen on the UI thread. Allow one shelf
// pass and one small update concurrently, so a sleeping drive does not hold up
// an unrelated edit. Each map exists only while its worker is active.
type readiness struct {
	onMain  func(func())
	last    time.Time
	stale   map[string]bool
	queued  map[string]*Game
	refocus bool
}

func (a *App) refresh() {
	q := &a.checks
	if q.onMain == nil { // Deterministic offscreen views.
		a.results = shelfResults{}
		a.ready = make(map[string]bool, len(a.lib.Games))
		for _, g := range a.lib.Games {
			a.ready[g.ID] = g.files()
		}
		return
	}
	if time.Since(q.last) < 2*time.Second {
		return
	}
	if q.stale != nil || q.queued != nil {
		q.refocus = true
		return
	}
	q.last = time.Now()
	q.stale = make(map[string]bool)
	a.checkFiles(a.lib.Games, true)
}

func (a *App) refreshGame(id string) {
	if g := a.lib.game(id); g != nil {
		a.refreshLinks([]*Game{g})
	}
}

func (a *App) refreshLinks(games []*Game) {
	q := &a.checks
	for _, g := range games {
		if q.onMain == nil {
			a.ready[g.ID] = g.files()
			a.results = shelfResults{}
			continue
		}
		if q.stale != nil {
			q.stale[g.ID] = true
		}
		if q.queued != nil {
			q.queued[g.ID] = g
		}
		target := g.fileTarget()
		if _, known := a.ready[g.ID]; !known || target.path == "" {
			a.ready[g.ID] = target.path != ""
			a.results = shelfResults{}
		}
	}
	if q.onMain != nil && q.queued == nil {
		q.queued = make(map[string]*Game)
		a.checkFiles(games, false)
	}
}

func fileSnapshot(games []*Game) []fileCheck {
	var batch []fileCheck
	for _, g := range games {
		if t := g.fileTarget(); t.path != "" {
			if batch == nil {
				batch = make([]fileCheck, 0, len(games))
			}
			batch = append(batch, fileCheck{id: g.ID, target: t})
		}
	}
	return batch
}

func (a *App) checkFiles(games []*Game, full bool) {
	batch := fileSnapshot(games)
	if len(batch) == 0 {
		a.applyFiles(nil, full)
		return
	}
	win, onMain := a.win, a.checks.onMain
	go func() {
		for i := range batch {
			if win != nil && win.IsDestroyed() {
				return
			}
			batch[i].ready = batch[i].target.exists()
		}
		onMain(func() {
			if win == nil || !win.IsDestroyed() {
				a.applyFiles(batch, full)
			}
		})
	}()
}

func (a *App) applyFiles(batch []fileCheck, full bool) {
	q := &a.checks
	changed := false
	for _, r := range batch {
		if full && q.stale[r.id] || !full && q.queued[r.id] != nil {
			continue
		}
		if old, ok := a.ready[r.id]; ok && old != r.ready {
			a.ready[r.id] = r.ready
			changed = true
		}
	}
	if changed {
		a.results = shelfResults{}
		if a.win != nil {
			a.win.Invalidate()
		}
	}
	if full {
		q.stale = nil
	} else {
		pending := q.queued
		q.queued = nil
		if len(pending) > 0 {
			games := make([]*Game, 0, len(pending))
			for id, g := range pending {
				if _, ok := a.ready[id]; ok {
					games = append(games, g)
				}
			}
			a.refreshLinks(games)
		}
	}
	if q.refocus && q.stale == nil && q.queued == nil {
		q.refocus = false
		a.refresh()
	}
}
