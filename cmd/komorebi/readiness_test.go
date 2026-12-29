package main

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func BenchmarkOfflineLibrary(b *testing.B) {
	for _, n := range []int{1000, 10000} {
		dir := b.TempDir()
		l := &Library{Version: schema}
		for i := range n {
			id := strconv.Itoa(i)
			folder := filepath.Join(dir, id)
			l.Games = append(l.Games, &Game{ID: id, Title: id, Folder: folder, Mode: wine, Executable: filepath.Join(folder, "game.exe")})
		}
		b.Run("synchronous/"+strconv.Itoa(n), func(b *testing.B) {
			for b.Loop() {
				newApp(l, Runtime{Data: dir})
			}
		})
		b.Run("window/"+strconv.Itoa(n), func(b *testing.B) {
			for b.Loop() {
				newWindowApp(l, Runtime{Data: dir})
			}
		})
		b.Run("snapshot/"+strconv.Itoa(n), func(b *testing.B) {
			for b.Loop() {
				fileSnapshot(l.Games)
			}
		})
	}
}

// Hold callbacks to reproduce slow drives and out-of-order completions without
// a GUI, sleeps, or any dependency on the speed of the local filesystem.
func readinessFixture(t *testing.T, games ...*Game) (*App, func() func()) {
	t.Helper()
	a := newWindowApp(&Library{Version: schema, Games: games}, Runtime{Data: t.TempDir()})
	updates := make(chan func(), 4)
	a.checks.onMain = func(fn func()) { updates <- fn }
	return a, func() func() {
		t.Helper()
		select {
		case fn := <-updates:
			return fn
		case <-time.After(5 * time.Second):
			t.Fatal("missing file check")
			return nil
		}
	}
}

func TestReadinessFocus(t *testing.T) {
	dir := t.TempDir()
	g := &Game{ID: "sample", Folder: dir, Mode: wine, Executable: filepath.Join(dir, "sample.exe")}
	a, next := readinessFixture(t, g, newGame(works[0]))
	a.page = "local"
	if len(a.shelfRows()) != 1 || g.files() {
		t.Fatal("initial shelf should use the association, not check the disk")
	}
	a.refresh()
	apply := next()
	a.refresh()
	if a.checks.refocus || !a.ready[g.ID] {
		t.Fatal("initial focus queued a duplicate scan or worker touched the cache")
	}
	apply()
	if len(a.shelfRows()) != 0 || a.results.counts[navLocal] != 0 {
		t.Fatal("missing file still listed as local")
	}
	put(t, dir, "sample.exe", "MZ")
	a.checks.last = time.Time{}
	a.refresh()
	next()()
	if len(a.shelfRows()) != 1 || a.results.counts[navLocal] != 1 {
		t.Fatal("remounted file not shown")
	}
	a.checks.last = time.Time{}
	a.refresh()
	next()()
	if a.results.lib == nil {
		t.Fatal("unchanged status discarded the shelf cache")
	}
}

func TestReadinessLateResults(t *testing.T) {
	dir := canonical(t.TempDir())
	g := &Game{ID: "first", Title: "First", Folder: dir, Mode: wine, Executable: filepath.Join(dir, "old.exe")}
	other := &Game{ID: "second", Title: "Second", Folder: dir, Mode: native, Archive: filepath.Join(dir, "missing.pfs")}
	a, next := readinessFixture(t, g, other)
	a.refresh()
	oldScan := next()
	if !a.removeGame(other.ID) {
		t.Fatal("remove failed")
	}
	edit := *g
	edit.Executable = filepath.Join(dir, "unavailable.exe")
	if !a.saveGame(g, edit) {
		t.Fatal("edit failed")
	}
	oldEdit := next()
	put(t, dir, "new.exe", "MZ")
	a.integrate(discover([]string{dir}), g.ID)
	a.refreshGame(g.ID)
	if !g.files() || len(a.checks.queued) != 1 {
		t.Fatal("relink not coalesced with the single-game update")
	}
	oldEdit()
	if !a.ready[g.ID] {
		t.Fatal("the earlier edit replaced the relink")
	}
	next()()
	oldScan()
	if _, ok := a.ready[other.ID]; ok || !a.ready[g.ID] {
		t.Fatal("stale scan overrode a removal or relink")
	}
}

func TestReadinessEndGame(t *testing.T) {
	dir := t.TempDir()
	g := &Game{ID: "a", Folder: dir, Mode: wine, Executable: put(t, dir, "a.exe", "MZ")}
	other := &Game{ID: "b", Folder: dir, Mode: wine, Executable: put(t, dir, "b.exe", "MZ")}
	a, next := readinessFixture(t, g, other)
	for _, f := range []string{g.Executable, other.Executable} {
		if err := os.Remove(f); err != nil {
			t.Fatal(err)
		}
	}
	a.endGame(*g, &playing{}, gameResult{startErr: os.ErrNotExist})
	next()()
	if a.ready[g.ID] || !a.ready[other.ID] {
		t.Fatal("session completion should refresh only the affected file")
	}
	a.checks.last = time.Time{}
	a.refresh()
	apply := next()
	a.checks.last = time.Time{}
	a.refresh()
	a.refresh()
	put(t, dir, "b.exe", "MZ")
	apply()
	next()()
	if !a.ready[other.ID] || a.checks.stale != nil || a.checks.refocus {
		t.Fatal("focus during a slow check did not coalesce to one follow-up")
	}
}
