package main

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProfileLockCLI(t *testing.T) {
	// Run only non-windowed entry points in a child test process.
	if flag.Arg(0) == "profile-test" {
		os.Args = []string{"Komorebi", "-profile", "profile"}
		switch flag.Arg(1) {
		case "verify":
			os.Args = append(os.Args, "-verify")
		case "local":
			os.Args = append(os.Args, "-local", "sample")
		case "catalog":
			os.Args = append(os.Args, "-catalog", "catalog.json")
		default:
			t.Fatal("invalid child mode")
		}
		flag.CommandLine = flag.NewFlagSet("Komorebi", flag.ExitOnError)
		main()
		return
	}

	root := t.TempDir()
	profile := filepath.Join(root, "profile")
	put(t, root, "sample/game.exe", "MZ")
	put(t, root, "catalog.json", `{"items":[]}`)
	run := func(mode string) (string, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProfileLockCLI$", "--", "profile-test", mode)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "HOME="+root, "XDG_CONFIG_HOME="+root)
		output, err := cmd.CombinedOutput()
		return string(output), err
	}
	// The test binary has no bundled player. Verification still must not
	// create a profile or try to acquire its lock.
	if out, err := run("verify"); err == nil || !strings.Contains(out, "内置播放器") {
		t.Fatal("unexpected verification result", err, out)
	}
	if _, err := os.Stat(profile); !os.IsNotExist(err) {
		t.Fatal("verification created a profile", err)
	}
	l := Library{Version: schema, Games: []*Game{newGame(works[0])}}
	id := l.Games[0].ID
	t.Run("in use", func(t *testing.T) {
		lock, err := lockProfile(profile)
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Close()
		if err = l.save(profile); err != nil {
			t.Fatal(err)
		}
		for _, mode := range []string{"local", "catalog"} {
			if out, err := run(mode); err == nil || !strings.Contains(out, errProfileBusy.Error()) {
				t.Fatal("concurrent import was not refused", mode, err, out)
			}
		}
		other, err := lockProfile(filepath.Join(root, "other"))
		if err != nil {
			t.Fatal("blocked a separate profile", err)
		}
		other.Close()
		read, err := loadLibrary(profile)
		if err != nil || len(read.Games) != 1 || read.game(id) == nil {
			t.Fatal("read-only access failed or blocked import changed data", err)
		}
	})
	if out, err := run("local"); err != nil {
		t.Fatal("import after release", err, out)
	}
	got, err := loadLibrary(profile)
	if err != nil || len(got.Games) != 2 || got.game(id) == nil {
		t.Fatal("import lost the existing game", err)
	}
}
