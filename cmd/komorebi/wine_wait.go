package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"
)

var errWineWaitUnavailable = errors.New("无法确认独立 Wine 环境或同目录的 wineserver")

// waitForWine is called after cmd.Wait. Even a failed launcher may have
// handed the game off to another Windows process. Never wait on a shared prefix.
// The returned interval includes Wine's idle shutdown delay, not just play time.
func (r Runtime) waitForWine(ctx context.Context, g Game, cmd *exec.Cmd, testProfile bool, onWaiting func()) (time.Duration, error) {
	if (!testProfile && g.SteamAppID == 0) || g.Mode != wine {
		return 0, nil
	}
	if cmd == nil || cmd.ProcessState == nil {
		return 0, errWineWaitUnavailable
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	var observer *exec.Cmd
	var err error
	if testProfile {
		observer, err = r.wineObserver(ctx, g, cmd)
	} else {
		observer, err = r.steamObserver(ctx, g, cmd)
	}
	if err != nil {
		return 0, err
	}
	return runWineObserver(ctx, observer, 3*time.Second, onWaiting)
}

func (r Runtime) wineObserver(ctx context.Context, g Game, cmd *exec.Cmd) (*exec.Cmd, error) {
	caseDir := filepath.Dir(r.Data)
	if filepath.Base(r.Data) != "profile" || filepath.Dir(g.Folder) != filepath.Join(caseDir, "game") ||
		g.SteamAppID != 0 || g.Prefix != "" || g.Alternate != "" || cmd.Dir != g.Folder ||
		!slices.Equal(cmd.Args, []string{cmd.Path, g.Executable}) {
		return nil, errWineWaitUnavailable
	}
	if _, err := checkedDir(caseDir, false, "game", filepath.Base(g.Folder)); err != nil {
		return nil, errWineWaitUnavailable
	}
	prefix, err := checkedDir(r.Data, false, "Wine", "default")
	if err != nil || !slices.Contains(cmd.Environ(), "WINEPREFIX="+prefix) {
		return nil, errWineWaitUnavailable
	}

	// Do not search PATH or execute helpers supplied by the game or a sibling copy.
	excluded := caseDir
	if parent := filepath.Dir(caseDir); filepath.Base(parent) == "plays" {
		excluded = parent
	}
	server := wineServerSibling(cmd.Path, excluded)
	if server == "" {
		return nil, errWineWaitUnavailable
	}
	// The context controls only this new wait client. It is never attached to
	// the launcher, the server daemon or their process group.
	observer := exec.CommandContext(ctx, server, "-w")
	observer.Dir = filepath.Dir(server)
	observer.Env = append(observer.Environ(), "WINEPREFIX="+prefix)
	return observer, nil
}

func wineServerSibling(bin, excluded string) string {
	if !filepath.IsAbs(bin) || filepath.Clean(bin) != bin || wineProgram(bin) != bin {
		return ""
	}
	dir := filepath.Dir(bin)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0002 != 0 {
		return ""
	}
	root, err := os.Stat(excluded)
	if err != nil {
		return ""
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil || withinWineCopy(dir, root) || (dir != real && withinWineCopy(real, root)) {
		return ""
	}
	server := filepath.Join(real, "wineserver")
	for _, path := range []string{bin, server} {
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 || st.Mode().Perm()&0002 != 0 {
			return ""
		}
	}
	return server
}

// Inspect both the selected and resolved paths. Comparing file identities also
// covers aliases that differ only by case on a case-insensitive volume.
func withinWineCopy(dir string, root os.FileInfo) bool {
	for {
		info, err := os.Stat(dir)
		if err != nil || os.SameFile(info, root) {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// Notify the UI once, on the calling worker, only if the prefix is still busy.
func runWineObserver(ctx context.Context, observer *exec.Cmd, notifyAfter time.Duration, onWaiting func()) (time.Duration, error) {
	start := time.Now()
	if err := observer.Start(); err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, errWineWaitUnavailable
	}
	done := make(chan error, 1)
	go func() { done <- observer.Wait() }()
	timer := time.NewTimer(notifyAfter)
	defer timer.Stop()
	var err error
	select {
	case err = <-done:
	case <-timer.C:
		if onWaiting != nil && ctx.Err() == nil {
			onWaiting()
		}
		err = <-done
	}
	elapsed := time.Since(start)
	if err != nil {
		if ctx.Err() != nil {
			return elapsed, ctx.Err()
		}
		return elapsed, fmt.Errorf("等待 Wine 结束时出错 %w", err)
	}
	return elapsed, nil
}
