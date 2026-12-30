package main

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Lucent-Snow/Komorebi/internal/steamlib"
)

type steamLookup struct{ done bool }

// A detected ID is a suggestion, never an automatic launch preference.
// Work only on the selected installation, and discard stale panel results.
func (a *App) loadSteamDraft() {
	g := a.draft
	a.steam = steamDraft{executable: g.Executable}
	if a.testProfile || !g.steamEligible() || a.sheet != "edit" {
		return
	}
	if g.SteamAppID != 0 {
		a.steam.enabled = true
		a.steam.appID = g.steamID()
		return
	}
	dir := filepath.Dir(g.Folder)
	if !strings.EqualFold(filepath.Base(dir), "common") || !strings.EqualFold(filepath.Base(filepath.Dir(dir)), "steamapps") {
		return
	}
	job := &steamLookup{}
	a.steam.lookup = job
	load := func() {
		item, ok := steamlib.FromFolder(g.Folder)
		apply := func() {
			if a.steam.lookup != job || !a.sheetOpen || a.sheet != "edit" || a.draft.ID != g.ID ||
				a.draft.Executable != g.Executable || a.draft.Folder != g.Folder {
				return
			}
			job.done = true
			if ok {
				a.steam.appID = strconv.FormatUint(uint64(item.AppID), 10)
			}
		}
		if a.win == nil {
			apply()
		} else {
			a.win.Update(apply)
		}
	}
	if a.win == nil {
		load()
	} else {
		go load()
	}
}

func (a *App) beginSteamCheck(g Game) {
	if a.busy != "" || a.active != nil || !a.steamSelected(&g) || g.Mode != wine || a.win == nil {
		return
	}
	a.busy = "正在检查 Steam 连接与许可…"
	a.sheetOpen = false
	rt, win := a.rt, a.win
	go func() {
		_, err := rt.steamCommand(g) // Only the checker runs. Never start the returned game command.
		win.Update(func() {
			a.busy = ""
			if err != nil {
				a.message = err.Error()
				return
			}
			a.message = "Steam 已连接，本作许可有效 · 未启动游戏"
		})
	}()
}
