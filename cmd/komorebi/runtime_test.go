package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func wineFixture(t *testing.T) (Runtime, Game) {
	t.Helper()
	root := t.TempDir()
	exe := put(t, root, "game/試作 One/風 ; $(example).EXE", "MZ")
	return Runtime{Data: filepath.Join(root, "profile")}, Game{
		ID: "sample", Title: "示例", Mode: wine, Folder: filepath.Dir(exe), Executable: exe,
	}
}

func TestWineCommandRequiresLocalExecutable(t *testing.T) {
	r, g := wineFixture(t)
	other := put(t, t.TempDir(), "sample.exe", "MZ")
	link := filepath.Join(g.Folder, "link.exe")
	if err := os.Symlink(other, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{other, link, put(t, g.Folder, "sample.dll", "MZ"), put(t, g.Folder, "sub/game.exe", "MZ")} {
		g.Executable = path
		if _, err := r.command(g, "/usr/bin/true"); err == nil {
			t.Errorf("accepted %s", filepath.Base(path))
		}
	}
	if directory(r.Data) {
		t.Error("created Wine prefix for an invalid command")
	}
}

func TestWinePrefixRejectsDirectoryLinks(t *testing.T) {
	for _, at := range []string{"Wine", "Wine/default"} {
		t.Run(at, func(t *testing.T) {
			r, g := wineFixture(t)
			other := t.TempDir()
			link := filepath.Join(r.Data, at)
			if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(other, link); err != nil {
				t.Fatal(err)
			}
			if _, err := r.command(g, "/usr/bin/true"); err == nil {
				t.Error("accepted a link to a shared prefix")
			}
			if directory(filepath.Join(other, "default")) {
				t.Error("created a prefix outside this profile")
			}
		})
	}
}

func TestWineBackupRejectsDirectoryLinks(t *testing.T) {
	for _, route := range []string{"game", "prefix", "backup"} {
		t.Run(route, func(t *testing.T) {
			r, g := wineFixture(t)
			other := t.TempDir()
			var link string
			switch route {
			case "game":
				put(t, other, "saves/slot.dat", "outside")
				link = filepath.Join(g.Folder, "game")
			case "prefix":
				g.Alternate, g.Prefix = g.Folder, t.TempDir()
				g.Brand, g.Original = "Studio", "Sample"
				put(t, other, "AppData/Roaming/Studio/Sample/slot.dat", "outside")
				link = filepath.Join(g.Prefix, "drive_c", "users", "player")
			case "backup":
				put(t, g.Folder, "save/slot.dat", "sample")
				link = filepath.Join(r.Data, "Backups")
			}
			if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(other, link); err != nil {
				t.Fatal(err)
			}
			if _, err := r.backup(g, time.Now()); err == nil {
				t.Error("followed a directory link")
			}
			if directory(filepath.Join(other, g.ID)) {
				t.Error("wrote outside the profile")
			}
		})
	}
}

func TestWineAlternateBackup(t *testing.T) {
	r, g := wineFixture(t)
	g.Alternate, g.Prefix = g.Folder, t.TempDir()
	g.Brand, g.Original = "Studio", "Sample"
	users := filepath.Join(g.Prefix, "drive_c", "users")
	put(t, users, "player/AppData/Roaming/Studio/Sample/game/slot.dat", "sample")
	put(t, users, "player/AppData/Roaming/Studio/Other/slot.dat", "other")
	put(t, g.Folder, "save/slot.dat", "other")
	path, err := r.backup(g, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != "game/slot.dat" {
		t.Fatal("mixed saves from different locations")
	}
}

func TestWineProgramPrefersBundledCLI(t *testing.T) {
	bundle := filepath.Join(t.TempDir(), "Example Wine.app")
	cli := filepath.Join(bundle, "Contents/Resources/wine/bin/wine64")
	helper := filepath.Join(filepath.Dir(cli), "wineserver")
	for _, path := range []string{cli, helper, filepath.Join(bundle, "Contents/MacOS/wine")} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if wineProgram(bundle) != cli || wineProgram(cli) != cli || wineProgram(helper) != "" {
		t.Error("did not distinguish the Wine CLI from other bundled executables")
	}
}

func TestWineCommandExit(t *testing.T) {
	r, g := wineFixture(t)
	// Only the two system test utilities run, with the synthetic filename as argv[1].
	for _, tc := range []struct {
		bin     string
		success bool
	}{{"/usr/bin/true", true}, {"/usr/bin/false", false}} {
		cmd, err := r.command(g, tc.bin)
		if err != nil || !slices.Equal(cmd.Args, []string{tc.bin, g.Executable}) || cmd.Dir != g.Folder {
			t.Fatal("unexpected Wine argument or working directory", err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); (err == nil) != tc.success || !cmd.ProcessState.Exited() || cmd.ProcessState.Success() != tc.success {
			t.Fatal("lost child exit status", err)
		}
	}
}

func TestWineLocaleAndProfile(t *testing.T) {
	inherited := t.TempDir()
	t.Setenv("WINEPREFIX", inherited)
	t.Setenv("LC_ALL", "C")
	t.Setenv("LANG", "C")
	for _, tc := range []struct{ setting, want string }{
		{"", "zh_CN.UTF-8"}, {"ja_JP.UTF-8", "ja_JP.UTF-8"},
		{"en_US.UTF-8", "en_US.UTF-8"}, {"invalid", "zh_CN.UTF-8"},
	} {
		r, g := wineFixture(t)
		g.WineLocale = tc.setting
		lib := Library{Version: schema, Games: []*Game{&g}}
		if err := lib.save(r.Data); err != nil {
			t.Fatal(err)
		}
		saved, err := loadLibrary(r.Data)
		if err != nil {
			t.Fatal(err)
		}
		cmd, err := r.playtestCommand(*saved.game(g.ID), "/usr/bin/true")
		if err != nil {
			t.Fatal(err)
		}
		prefix := filepath.Join(r.Data, "Wine", "default")
		env := cmd.Environ()
		for _, kv := range []string{"LANG=" + tc.want, "LC_ALL=" + tc.want, "WINEPREFIX=" + prefix, "PWD=" + g.Folder} {
			if !slices.Contains(env, kv) {
				t.Errorf("missing child setting %s", kv)
			}
		}
		if !directory(prefix) || slices.Contains(env, "WINEPREFIX="+inherited) || os.Getenv("WINEPREFIX") != inherited || os.Getenv("LC_ALL") != "C" {
			t.Error("did not isolate the Wine process environment")
		}
	}
}

func TestWineAlternateCommand(t *testing.T) {
	r, g := wineFixture(t)
	g.Alternate, g.Prefix, g.WineLocale = t.TempDir(), t.TempDir(), "ja_JP.UTF-8"
	g.Executable = put(t, g.Alternate, "中文 示例.exe", "MZ")
	devices := filepath.Join(g.Prefix, "dosdevices")
	if err := os.Mkdir(devices, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := r.command(g, "/usr/bin/true"); err == nil {
		t.Fatal("accepted a missing drive mapping")
	}
	if err := os.Symlink(g.Alternate, filepath.Join(devices, "t:")); err != nil {
		t.Fatal(err)
	}
	cmd, err := r.command(g, "/usr/bin/true")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/true", "explorer", "/desktop=Komorebi,1280x800", `T:\` + filepath.Base(g.Executable)}
	if cmd.Dir != g.Alternate || !slices.Equal(cmd.Args, want) ||
		!slices.Contains(cmd.Environ(), "WINEPREFIX="+g.Prefix) || !slices.Contains(cmd.Environ(), "LC_ALL=zh_CN.UTF-8") {
		t.Error("lost the separately prepared Chinese Wine configuration")
	}
	if _, err := r.playtestCommand(g, "/usr/bin/true"); err == nil {
		t.Error("used an external installation for a clone playtest")
	}
}

func TestPlaytestCommandRejectsExternalPaths(t *testing.T) {
	r, g := wineFixture(t)
	other := t.TempDir()
	outside := put(t, other, "external.exe", "MZ")
	for _, change := range []func(*Game){
		func(g *Game) { g.Prefix = other },
		func(g *Game) { g.Alternate = other; g.Executable = outside },
		func(g *Game) { g.Executable = outside },
		func(g *Game) { g.Folder = other; g.Executable = outside },
	} {
		game := g
		change(&game)
		if _, err := r.playtestCommand(game, "/usr/bin/true"); err == nil {
			t.Error("accepted a non-clone path")
		}
	}
	g.Mode = native
	g.Archive = put(t, g.Folder, "base.pfs", "pf8")
	g.ExtraArchive = filepath.Join(g.Folder, "linked.pfs")
	if err := os.Symlink(put(t, other, "external.pfs", "pf8"), g.ExtraArchive); err != nil {
		t.Fatal(err)
	}
	if _, err := r.playtestCommand(g, ""); err == nil || !strings.Contains(err.Error(), "副本根目录") {
		t.Fatal("linked resource reached the native player check", err)
	}
}

func TestBackupOutsideGame(t *testing.T) {
	_, g := wineFixture(t)
	put(t, g.Folder, "game/saves/slot.dat", "sample")
	r := Runtime{Data: filepath.Join(g.Folder, "game", "saves", "profile")}
	if _, err := r.backup(g, time.Now()); err == nil || directory(r.Data) {
		t.Error("backup should not create files inside the save directory")
	}
}
