package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The two executables used below are temporary shell fixtures, never Wine.
func wineStub(t *testing.T, dir, name, script string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func wineWaitFixture(t *testing.T, server string) (Runtime, Game, *exec.Cmd) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "plays", "sample")
	r := Runtime{Data: filepath.Join(root, "profile")}
	exe := put(t, root, "game/Example Game/Test.exe", "MZ")
	g := Game{Mode: wine, Folder: filepath.Dir(exe), Executable: exe}
	bin := filepath.Join(t.TempDir(), "Fixture With Spaces", "bin")
	runner := wineStub(t, bin, "wine", "exit 0")
	if server != "" {
		wineStub(t, bin, "wineserver", server)
	}
	cmd, err := r.playtestCommand(g, runner)
	if err != nil {
		t.Fatal(err)
	}
	// Supply a completed process without executing even the Wine stand-in.
	success := exec.Command("/usr/bin/true")
	if err := success.Run(); err != nil {
		t.Fatal(err)
	}
	cmd.ProcessState = success.ProcessState
	return r, g, cmd
}

func TestWineWaitOnlyUsesPrivatePrefix(t *testing.T) {
	t.Setenv("WINEPREFIX", t.TempDir())
	r, g, cmd := wineWaitFixture(t, `
[ "$#" = 1 ] && [ "$1" = "-w" ] || exit 31
[ "$WINEPREFIX" = "$EXPECTED_PREFIX" ] || exit 32
[ "$PWD" = "$EXPECTED_BIN" ] || exit 33
`)
	t.Setenv("EXPECTED_PREFIX", filepath.Join(r.Data, "Wine", "default"))
	t.Setenv("EXPECTED_BIN", canonical(filepath.Dir(cmd.Path)))
	ctx := context.Background()
	notify := func() { t.Error("unexpected notice for an idle prefix") }
	if elapsed, err := r.waitForWine(ctx, g, cmd, true, notify); err != nil || elapsed <= 0 {
		t.Fatal("expected a successful prefix wait", elapsed, err)
	}
	if elapsed, err := r.waitForWine(ctx, g, cmd, false, notify); err != nil || elapsed != 0 {
		t.Fatal("waited on ordinary Wine", elapsed, err)
	}
	cmd.Env = append(cmd.Env, "WINEPREFIX="+t.TempDir())
	if _, err := r.waitForWine(ctx, g, cmd, true, nil); !errors.Is(err, errWineWaitUnavailable) {
		t.Fatal("accepted an unrelated prefix", err)
	}
}

func TestWineWaitRejectsUntrustedSibling(t *testing.T) {
	for _, bad := range []string{"PATH only", "game", "profile", "sibling copy", "linked bin", "linked wine", "linked wineserver", "linked ancestor"} {
		t.Run(bad, func(t *testing.T) {
			r, g, cmd := wineWaitFixture(t, "")
			dir := filepath.Dir(cmd.Path)
			other := t.TempDir()
			server := wineStub(t, other, "wineserver", "exit 0")
			t.Setenv("PATH", other)
			link := func(from, to string) {
				t.Helper()
				if err := os.Symlink(from, to); err != nil {
					t.Fatal(err)
				}
			}
			switch bad {
			case "game", "profile", "sibling copy":
				base := g.Folder
				if bad == "profile" {
					base = filepath.Join(r.Data, "bin")
				} else if bad == "sibling copy" {
					base = filepath.Join(filepath.Dir(filepath.Dir(r.Data)), "other", "bin")
				}
				cmd.Path = wineStub(t, base, "wine", "exit 0")
				wineStub(t, base, "wineserver", "exit 0")
			case "linked bin":
				wineStub(t, other, "wine", "exit 0")
				link(other, filepath.Join(dir, "alias"))
				cmd.Path = filepath.Join(dir, "alias", "wine")
			case "linked wine":
				link(cmd.Path, filepath.Join(other, "wine"))
				cmd.Path = filepath.Join(other, "wine")
			case "linked wineserver":
				link(server, filepath.Join(dir, "wineserver"))
			case "linked ancestor":
				wineStub(t, dir, "wineserver", "exit 0")
				link(filepath.Dir(dir), filepath.Join(g.Folder, "alias"))
				cmd.Path = filepath.Join(g.Folder, "alias", "bin", "wine")
			}
			cmd.Args[0] = cmd.Path
			if _, err := r.waitForWine(context.Background(), g, cmd, true, nil); !errors.Is(err, errWineWaitUnavailable) {
				t.Fatal("did not reject an untrusted observer", err)
			}
		})
	}
}

func TestWineWaitKeepsExitStatus(t *testing.T) {
	r, g, cmd := wineWaitFixture(t, "exit 47")
	ctx := context.Background()
	var exit *exec.ExitError
	if _, err := r.waitForWine(ctx, g, cmd, true, nil); !errors.As(err, &exit) || exit.ExitCode() != 47 || !cmd.ProcessState.Success() {
		t.Fatal("observer failure changed or hid the launch status", err)
	}
	failed := exec.Command("/usr/bin/false")
	if err := failed.Run(); err == nil || failed.ProcessState == nil {
		t.Fatal("expected an unsuccessful process")
	}
	cmd.ProcessState = failed.ProcessState
	if _, err := r.waitForWine(ctx, g, cmd, true, nil); !errors.As(err, &exit) || exit.ExitCode() != 47 || cmd.ProcessState.Success() {
		t.Fatal("skipped the observer or replaced a failed launch status", err)
	}
}

func TestWineWaitCancelOnlyObserver(t *testing.T) {
	r, g, cmd := wineWaitFixture(t, "exec /bin/sleep 10")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	observer, err := r.wineObserver(ctx, g, cmd)
	if err != nil {
		t.Fatal(err)
	}
	notices := 0
	elapsed, err := runWineObserver(ctx, observer, 25*time.Millisecond, func() {
		notices++
		cancel()
	})
	if !errors.Is(err, context.Canceled) || notices != 1 || elapsed < 25*time.Millisecond || !cmd.ProcessState.Success() || observer.ProcessState == nil {
		t.Fatal("did not notify once and reap the observer", elapsed, notices, err)
	}
}
