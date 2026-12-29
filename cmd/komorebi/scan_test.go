package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Lucent-Snow/Komorebi/internal/artemis"
)

func TestProbeProgress(t *testing.T) {
	games := []*Game{
		{Folder: "first", Mode: native, Executable: "first.exe"},
		{Folder: "second", Mode: native, Executable: "second.exe"},
		{Folder: "third", Mode: native},
	}
	check := func(ctx context.Context, folder string) string {
		if folder == "first" {
			return artemis.Recognized
		}
		return artemis.Rejected
	}
	var updates [][2]int
	probeArchives(t.Context(), games, check, func(done, total int) {
		updates = append(updates, [2]int{done, total})
	})
	if !slices.Equal(updates, [][2]int{{0, 3}, {1, 3}, {2, 3}, {3, 3}}) {
		t.Fatal(updates)
	}
	if games[0].Probe != artemis.Recognized || games[0].Mode != native ||
		games[1].Probe != artemis.Rejected || games[1].Mode != wine ||
		games[2].Probe != artemis.Rejected || games[2].Mode != native {
		t.Fatal("incorrect probe status or launch route")
	}
}

// Cancel during a synchronous walk without relying on disk speed or sleeps.
type cancelDuringWalk struct {
	context.Context
	cancel    context.CancelFunc
	remaining int
}

func (c *cancelDuringWalk) Err() error {
	c.remaining--
	if c.remaining == 0 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestCancelDiscoveryDuringEnumeration(t *testing.T) {
	dir := t.TempDir()
	first := put(t, dir, "first/story.exe", "MZ")
	collection := filepath.Join(dir, "collection")
	const siblings, files = 8, 64
	for i := range siblings {
		put(t, collection, fmt.Sprintf("%d/story.exe", i), "MZ")
	}
	for i := range files {
		put(t, collection, fmt.Sprintf("0/%d.exe", i), "MZ")
	}
	paths := []string{first, collection}
	a := newApp(&Library{Version: schema}, Runtime{Data: dir})
	job := a.beginScan()
	defer job.cancel()
	// The first candidate has been found, and the large child is still being
	// checked. Allow a few checks to unwind, but not a pass over its siblings.
	walk := &cancelDuringWalk{Context: job.ctx, cancel: a.cancelScan, remaining: files}
	got := discoverContext(walk, paths)
	if job.ctx.Err() == nil || walk.remaining <= -siblings {
		t.Fatal("cancellation did not stop the walk", walk.remaining)
	}
	if len(got.Items) != 0 || got.Skipped != 0 || len(got.Problems) != 0 {
		t.Fatal("canceled scan returned a partial batch", got)
	}
	a.finishScan(job, got, "")
	if a.mustWait() || len(a.lib.Games) != 0 || regular(filepath.Join(dir, "library.json")) {
		t.Fatal("canceled discovery kept the shelf busy or imported a partial batch")
	}
	if retry := discover(paths); len(retry.Items) != siblings+1 {
		t.Fatal("incomplete retry", retry)
	}
}

func TestCancelActiveProbe(t *testing.T) {
	dir := t.TempDir()
	a := newApp(&Library{Version: schema}, Runtime{Data: dir})
	job := a.beginScan()
	games := []*Game{newGame(works[0]), newGame(works[1]), newGame(works[0])}
	started := make(chan struct{})
	finished := make(chan struct{})
	calls, completed := 0, 0
	go func() {
		defer close(finished)
		probeArchives(job.ctx, games, func(ctx context.Context, folder string) string {
			calls++
			if calls == 2 {
				close(started)
				select {
				case <-ctx.Done():
				case <-time.After(5 * time.Second):
					t.Error("active check did not receive cancellation")
				}
				return artemis.Timeout
			}
			return artemis.Recognized
		}, func(done, total int) { completed = done })
	}()
	select {
	case <-started:
	case <-finished:
		t.Fatal("second check did not start")
	}
	a.scanProgress(job, 1, 3)
	if !a.canCancelScan() || a.busy != "探测 1/3" {
		t.Fatal(a.busy)
	}
	a.cancelScan()
	a.cancelScan()
	a.scanProgress(job, 2, 3)
	if !a.scanning() || a.canCancelScan() || a.busy != "正在取消…" {
		t.Fatal(a.busy)
	}
	<-finished
	if calls != 2 || completed != 1 || games[1].Probe != "" {
		t.Fatal("canceled check counted or next check started", calls, completed)
	}
	a.finishScan(job, Scan{Items: games}, "")
	if a.scanning() || a.busy != "" || len(a.lib.Games) != 0 || regular(filepath.Join(dir, "library.json")) {
		t.Fatal("partial batch imported or scan still running")
	}
}

func TestCancelBeforeScanCommit(t *testing.T) {
	dir := t.TempDir()
	g := newGame(works[0])
	a := newApp(&Library{Version: schema, Games: []*Game{g}}, Runtime{Data: dir})
	job := a.beginScan()
	result := discover([]string{put(t, dir, "source/ocean.exe", "MZ")})
	if len(result.Items) != 1 {
		t.Fatal("missing fictional candidate")
	}
	// The entire result is ready but the window has not processed it yet.
	a.cancelScan()
	a.finishScan(job, result, g.ID)
	if g.Folder != "" || a.scanning() || a.sheetOpen {
		t.Fatal("canceled relink committed")
	}
	retry := a.beginScan()
	a.scanProgress(job, 1, 1)
	a.finishScan(job, result, g.ID)
	if !a.canCancelScan() || a.busy != "正在识别…" || g.Folder != "" {
		t.Fatal("old callback changed the new scan")
	}
	a.finishScan(retry, result, g.ID)
	if a.scanning() || a.busy != "" || retry.ctx.Err() == nil || !g.files() {
		t.Fatal("retry did not complete")
	}
}
