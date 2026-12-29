package main

import (
	"context"
	"errors"
	"os/exec"
	"time"

	"github.com/Lucent-Snow/Komorebi/internal/playtest"
)

// These are the normal player's exit statuses, independent of --probe.
const (
	playerNoFrame   = 4
	playerCancelled = 5
	fixedTrial      = "实测书架仅使用本次副本，更换游戏请新建副本"
)

func (r Runtime) validateTrial(g Game) error {
	if g.Alternate != "" || g.Prefix != "" || (g.Mode != native && g.Mode != wine) {
		return errors.New(fixedTrial)
	}
	return playtest.ValidateCopy(r.Data, g.ID, g.Folder)
}

type gameResult struct {
	start                                    time.Time
	elapsed, observed                        time.Duration
	exitCode                                 int
	diagnosis                                string
	startErr, exitErr, observeErr, recordErr error
}

// All disk checks, the process and the optional Wine observer run on the
// worker. Neither callback may directly modify UI state from this goroutine.
func (r Runtime) runGame(g Game, bin string, test bool, started func(time.Time, int), waiting func(context.CancelFunc)) (out gameResult) {
	var trial playtest.Session
	if test {
		trial, out.startErr = playtest.Start(r.Data, g.ID, g.Folder, g.Mode, g.DoubleResolution, g.ExtraArchive != "")
		if out.startErr != nil {
			return out
		}
		defer func() {
			// A stopped or unavailable observer cannot certify an exit. Leave
			// the run unfinished, making it ineligible as report evidence.
			if out.observeErr == nil {
				started := out.startErr == nil && !out.beforeFrame(g.Mode)
				if g.Mode == wine && out.exitErr != nil && out.diagnosis != "" && out.elapsed < 10*time.Second {
					started = false
				}
				out.recordErr = trial.Finish(r.Data, started)
			}
		}()
	}
	var cmd *exec.Cmd
	if test {
		cmd, out.startErr = r.playtestCommand(g, bin)
	} else {
		cmd, out.startErr = r.command(g, bin)
	}
	if out.startErr != nil {
		return out
	}
	var hint wineHint
	if g.Mode == wine {
		cmd.Stderr = &hint
		// A launcher may pass stderr to its child. Give the pipe a bounded
		// time to drain without setting a limit on the game itself.
		cmd.WaitDelay = 2 * time.Second
	}
	if out.startErr = cmd.Start(); out.startErr != nil {
		return out
	}
	out.start = time.Now()
	started(out.start, cmd.Process.Pid)
	out.exitErr = cmd.Wait()
	out.elapsed = time.Since(out.start)
	out.exitCode = cmd.ProcessState.ExitCode()
	if g.Mode != wine {
		return out
	}
	out.diagnosis = hint.message()
	if errors.Is(out.exitErr, exec.ErrWaitDelay) {
		out.elapsed = max(0, out.elapsed-cmd.WaitDelay)
		if !test {
			// A shared prefix may contain unrelated sessions. Do not monitor
			// or stop them, or take an open pipe as proof that a game ended.
			out.observeErr = exec.ErrWaitDelay
			return out
		}
		out.exitErr = nil // The process succeeded. Check its private prefix below.
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out.observed, out.observeErr = r.waitForWine(ctx, g, cmd, test, func() { waiting(cancel) })
	return out
}

func (r gameResult) beforeFrame(mode string) bool {
	return mode == native && (r.exitCode == playerNoFrame || r.exitCode == playerCancelled)
}

func (r gameResult) feedback(mode string) (string, bool) {
	switch {
	case r.startErr != nil:
		return "启动失败 · " + r.startErr.Error(), false
	case r.observeErr != nil:
		return "无法确认游戏是否结束，请退出游戏后点击「确认已退出」", false
	case r.beforeFrame(mode):
		if r.exitCode == playerCancelled {
			return "已取消启动", false
		}
		return "未能显示游戏画面，请检查原生设置和资源版本", false
	case r.exitErr != nil && r.diagnosis != "" && r.elapsed < 10*time.Second:
		return r.diagnosis, false
	case r.exitErr != nil && r.elapsed < 10*time.Second:
		return "启动未成功，请检查游戏版本或运行环境", false
	case mode == wine && r.elapsed < 2*time.Second:
		if r.diagnosis != "" {
			return r.diagnosis, false
		}
		if r.observed >= 3*time.Second {
			return "Wine 已退出，无法确定实际游玩时长", false
		}
		return "Wine 主程序很快退出，未统计时长", false
	case r.exitErr != nil:
		return "游戏意外结束，已记录本次时长", true
	default:
		return "本次游玩 " + clockText(int64(r.elapsed.Seconds())), true
	}
}

func (a *App) beginGame(g Game) {
	rt, win, bin, test := a.rt, a.win, a.lib.WinePath, a.testProfile
	a.busy = "正在启动…"
	a.sheetOpen = false
	go func() {
		p := &playing{ID: g.ID, Mode: g.Mode}
		out := rt.runGame(g, bin, test, func(start time.Time, pid int) {
			win.Update(func() {
				a.busy = ""
				p.Since, p.PID = start, pid
				a.active = p
				if a.lib.Minimize {
					p.Hidden = true
					win.Minimize()
				}
			})
		}, func(cancel context.CancelFunc) {
			win.Update(func() {
				if a.active == p {
					p.stopWaiting = cancel
				}
			})
		})
		win.Update(func() {
			if p.Hidden {
				a.show()
			}
			a.endGame(g, p, out)
		})
	}()
}

func (a *App) endGame(g Game, p *playing, result gameResult) {
	a.refreshGame(g.ID)
	a.busy = ""
	a.active = nil
	if result.observeErr != nil {
		p.stopWaiting, p.unconfirmed = nil, true
		a.active = p // Lock launches and backups, but allow quitting the shelf.
	}
	message, keep := result.feedback(g.Mode)
	if result.recordErr != nil {
		message += " · " + result.recordErr.Error()
	}
	a.message = message
	if keep {
		a.lib.finish(g.ID, g.Mode, result.start, result.elapsed)
		a.persist()
	}
}

func (a *App) mustWait() bool {
	return a.busy != "" || a.active != nil && !a.active.unconfirmed
}
