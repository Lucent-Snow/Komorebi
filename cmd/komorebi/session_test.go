package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Lucent-Snow/Komorebi/internal/playtest"
	"github.com/egoist/mygo/ui"
)

func TestSessionChecksTheActualCommand(t *testing.T) {
	const id = "abcdef123456"
	repo := t.TempDir()
	root := filepath.Join(repo, ".local", "plays", id)
	rt := Runtime{Data: filepath.Join(root, "profile")}
	if err := os.MkdirAll(rt.Data, 0700); err != nil {
		t.Fatal(err)
	}
	put(t, root, "case.json", `{"GameID":"fictional"}`)
	exe := put(t, root, "game/Book/book.exe", "MZ")
	g := Game{ID: "fictional", Mode: wine, Folder: filepath.Dir(exe), Executable: exe}
	bin := t.TempDir()
	starts := 0
	run := func(script string) gameResult {
		return rt.runGame(g, wineStub(t, bin, "wine", script), true, func(time.Time, int) { starts++ }, func(context.CancelFunc) { t.Fatal("unexpected wait") })
	}
	// The profile is valid, but an unsaved launch setting points outside
	// the default prefix. No external program should be started.
	g.Prefix = t.TempDir()
	result := run("exit 0")
	if starts != 0 || result.startErr == nil || result.recordErr != nil {
		t.Fatal("playtest command validation was bypassed", result)
	}
	if _, s, err := playtest.Evidence(repo, id, "wine"); err != nil || s.State != "failed" {
		t.Fatal("failed attempt", s, err)
	}
	g.Prefix = ""
	server := wineStub(t, bin, "wineserver", `test "$1" = "-w" && test -d "$WINEPREFIX"`)
	result = run("echo '0000:err:module:import_dll Library MFC42.DLL not found' >&2; exit 1")
	if text, log := result.feedback(wine); log || !strings.Contains(text, "MFC42") || result.recordErr != nil || starts != 1 {
		t.Fatal("a missing dependency must not count as play", result)
	}
	if _, s, err := playtest.Evidence(repo, id, "wine"); err != nil || s.State != "failed" {
		t.Fatal("dependency failure", s, err)
	}
	result = run("echo '0000:err:module:import_dll Library MFC42.DLL not found' >&2; exit 0")
	if _, s, err := playtest.Evidence(repo, id, "wine"); err != nil || s.State != "failed" {
		t.Fatal("the wrapper hid a dependency failure", s, err)
	}
	if text, keep := result.feedback(wine); keep || !strings.Contains(text, "MFC42") || result.recordErr != nil || starts != 2 {
		t.Fatal("misleading feedback for a wrapper returning zero", result)
	}
	if err := os.Remove(server); err != nil {
		t.Fatal(err)
	}
	result = run("exit 0")
	if !errors.Is(result.observeErr, errWineWaitUnavailable) || result.recordErr != nil {
		t.Fatal("missing server", result)
	}
	if _, _, err := playtest.Evidence(repo, id, "wine"); err == nil {
		t.Fatal("unobserved exit produced evidence")
	}
	if r := run("exit 0"); r.startErr == nil || starts != 3 {
		t.Fatal("overwrote an unobserved exit")
	}
	if err := result.trial.Acknowledge(rt.Data); err != nil {
		t.Fatal(err)
	}
	wineStub(t, bin, "wineserver", `test "$1" = "-w" && test -d "$WINEPREFIX"`)
	result = run("exit 0")
	if result.observeErr != nil || result.recordErr != nil || result.exitErr != nil || starts != 4 {
		t.Fatal("observer failed", result)
	}
	if _, s, err := playtest.Evidence(repo, id, "wine"); err != nil || s.State != "ended" {
		t.Fatal("missing verified exit", s, err)
	}
}

func TestInterruptedTrialReopensLocked(t *testing.T) {
	rt, g := testCopy(t)
	bin := t.TempDir()
	wineStub(t, bin, "wineserver", "exit 4")
	r := rt.runGame(g, wineStub(t, bin, "wine", "exit 7"), true, func(time.Time, int) {}, func(context.CancelFunc) {})
	if r.observeErr == nil || r.exitCode != 7 || r.exitErr == nil {
		t.Fatal("lost the launcher or observer status", r)
	}
	s, err := playtest.Pending(rt.Data, g.ID)
	if err != nil || s.State != "running" || s != r.trial {
		t.Fatal("no pending record", s, err)
	}
	a := newApp(&Library{Version: schema, Games: []*Game{&g}}, rt)
	a.testProfile = true
	a.restorePending(s)
	if a.active == nil || !a.active.unconfirmed || a.mustWait() {
		t.Fatal("reopening unlocked the shelf")
	}
	a.acknowledgeExit(&playing{unconfirmed: true})
	a.backup(&g, g.Folder)
	a.launch(&g, true)
	if a.busy != "" || a.active == nil || a.active.trial != s {
		t.Fatal("stale confirmation unlocked the shelf")
	}
	a.acknowledgeExit(a.active)
	if newer, err := playtest.Pending(rt.Data, g.ID); err != nil || newer != (playtest.Session{}) || a.active != nil || len(a.lib.History) != 0 {
		t.Fatal("manual confirmation changed more than pending status", newer, err)
	}
}

func TestQuickOrdinaryWineExitSurvivesReopening(t *testing.T) {
	dir := t.TempDir()
	rt := Runtime{Data: t.TempDir()}
	g := Game{ID: "book", Title: "Fiction", Mode: wine, Folder: dir, Executable: put(t, dir, "book.exe", "MZ")}
	bin := wineStub(t, t.TempDir(), "wine", "exit 0")
	r := rt.runGame(g, bin, false, func(time.Time, int) {}, func(context.CancelFunc) { t.Fatal("shared observer") })
	if r.startErr != nil || r.observeErr == nil || r.exitErr != nil {
		t.Fatal("mistook a wrapper exit for a confirmed exit", r)
	}
	a := newApp(&Library{Version: schema, Games: []*Game{&g}}, rt)
	a.endGame(g, &playing{ID: g.ID, Mode: wine}, r)
	l, err := loadLibrary(rt.Data)
	if err != nil || l.PendingWine != g.ID || len(l.History) != 0 {
		t.Fatal("did not preserve the pending wrapper", l, err)
	}
	reopened := newApp(l, rt)
	reopened.restorePending(playtest.Session{})
	if reopened.active == nil || !reopened.active.unconfirmed {
		t.Fatal("lost the pending wrapper")
	}
	reopened.acknowledgeExit(reopened.active)
	l, err = loadLibrary(rt.Data)
	if err != nil || l.PendingWine != "" || len(l.History) != 0 || reopened.active != nil {
		t.Fatal("manual confirmation failed", l, err)
	}
}

func TestSlowWineDependencyFailure(t *testing.T) {
	r := gameResult{elapsed: 40 * time.Second, exitErr: errors.New("fixture"), diagnosis: "MFC42"}
	if msg, keep := r.feedback(wine); keep || !strings.Contains(msg, r.diagnosis) || !r.launchFailure(wine) {
		t.Fatal("slow missing dependency counted as play")
	}
}

func TestSessionHistoryAndWaiting(t *testing.T) {
	a := navigationFixture(t)
	g := a.lib.Games[1]
	n := len(a.lib.History)
	game := *g
	for _, code := range []int{playerNoFrame, playerCancelled} {
		a.endGame(game, &playing{}, gameResult{elapsed: 60 * time.Second, exitCode: code, exitErr: errors.New("fixture")})
		if len(a.lib.History) != n || a.message == "" || a.active != nil {
			t.Fatal("before-first-frame failure counted as play")
		}
	}
	start := time.Unix(500, 0)
	a.endGame(game, &playing{}, gameResult{start: start, elapsed: 12 * time.Second, observed: 7 * time.Second})
	if len(a.lib.History) != n+1 || a.lib.History[0].Seconds != 12 {
		t.Fatal("included server shutdown in play time")
	}
	cancelled := false
	p := &playing{ID: g.ID, Mode: wine, stopWaiting: func() { cancelled = true }}
	a.active = p
	tt := ui.NewTester(a.view, 920, 625)
	navClick(t, tt, "停止等待")
	if !cancelled || !a.mustWait() {
		t.Fatal("unlock before the observer exits")
	}
	a.endGame(game, p, gameResult{observeErr: context.Canceled})
	if a.active == nil || !p.unconfirmed || a.mustWait() {
		t.Fatal("expected to allow quitting only")
	}
	a.backup(g, g.Folder)
	if a.busy != "" || len(a.lib.History) != n+1 {
		t.Fatal("backup or play count after cancelled observation")
	}
	tt.Frame()
	navClick(t, tt, "确认已退出")
	if a.active != nil || len(a.lib.History) != n+1 {
		t.Fatal("manual acknowledgement must only unlock the library")
	}
}
