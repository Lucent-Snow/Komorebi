package main

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestDiscovery(t *testing.T) {
	root := t.TempDir()
	put(t, root, "sample/unins000.exe", "MZ")
	put(t, root, "sample/delfile.exe", "MZ")
	put(t, root, "sample/installer.exe", "MZ")
	put(t, root, "sample/windbell.pfs", "pf8")
	put(t, root, "sample/windbell.exe", "MZ")
	put(t, root, "sample/cover.jpg", "xx")
	put(t, root, "Ocean/DATA/game.exe", "MZ")
	put(t, root, "wrong/game.exe", "plain text")
	put(t, root, "wrong/game.pfs", "pf7")
	put(t, root, "mac.app/Contents/Info.plist", "data")
	if err := os.Symlink(root, filepath.Join(root, "wrong", "loop")); err != nil {
		t.Fatal(err)
	}
	r := discover([]string{root, filepath.Join(root, "sample")})
	if len(r.Items) != 3 {
		t.Fatal(len(r.Items), r)
	}
	l := &Library{Version: 1}
	var original *Game
	for _, g := range r.Items {
		if g.ArtID == "102" {
			original = g
			if g.Mode != native || !suffix(g.Executable, "windbell.exe") || g.Cover == "" {
				t.Fatal(g)
			}
		}
		if _, _, err := l.add(g, ""); err != nil {
			t.Fatal(err)
		}
		if _, changed, _ := l.add(g, ""); changed {
			t.Fatal("duplicate")
		}
	}
	if original == nil {
		t.Fatal("unrecognized")
	}
	if len(l.Games) != 3 {
		t.Fatal(l.Games)
	}
}

func TestImportCatalog(t *testing.T) {
	root := t.TempDir()
	inv := put(t, root, "source.json", `{"items":[{"name":"风铃"},{"name":"Ocean"},{"name":"Ocean"},{"name":"setup"}]}`)
	put(t, root, "game/windbell.pfs", "pf8")
	l := &Library{Version: schema}
	r := Runtime{Data: root}
	for i := 0; i < 2; i++ {
		if err := importCatalog(l, r, inv, "", filepath.Join(root, "game"), ""); err != nil {
			t.Fatal(err)
		}
	}
	if len(l.Games) != 2 || l.Games[0].files() || !l.Games[1].files() {
		t.Fatal(l)
	}
	if l.Featured != l.Games[1].ID {
		t.Fatal(l.Featured)
	}
}

func TestRoundtrip(t *testing.T) {
	root := t.TempDir()
	l, err := loadLibrary(root)
	if err != nil {
		t.Fatal(err)
	}
	g := newGame(works[0])
	l.Games = []*Game{g}
	g.Favorite = true
	g.State = 1
	put(t, root, "a/game.exe", "MZok")
	exe := filepath.Join(root, "a", "game.exe")
	incoming := discover([]string{exe}).Items[0]
	if first, _, err := l.add(incoming, g.ID); err != nil || first != g || !sameFile(g.Executable, exe) {
		t.Fatal(err, g)
	}
	l.finish(g.ID, wine, time.Now(), 15*time.Minute)
	if err := l.save(root); err != nil {
		t.Fatal(err)
	}
	l, err = loadLibrary(root)
	if err != nil {
		t.Fatal(err)
	}
	if l.game(g.ID).State != 2 || len(l.filtered("fav", "Ocean", nil)) != 1 || len(l.filtered("recent", "Paper Studio", nil)) != 1 || len(l.filtered("local", "", nil)) != 0 || l.History[0].Seconds != 900 {
		t.Fatal(l)
	}
	l.remove(g.ID)
	if len(l.History) > 0 || len(l.Games) > 0 || !regular(exe) {
		t.Fatal(l)
	}
	put(t, root, "library.json", "invalid data")
	if _, err := loadLibrary(root); err == nil {
		t.Fatal("accepted corrupt library")
	}
}

func TestWriteFailurePreservesFile(t *testing.T) {
	p := put(t, t.TempDir(), "library.json", "old")
	if err := atomicFile(p, func(w io.Writer) error { w.Write([]byte("new")); return errors.New("stop") }); err == nil {
		t.Fatal("expected write error")
	}
	b, _ := os.ReadFile(p)
	if string(b) != "old" {
		t.Fatal(string(b))
	}
}

func TestSaveBackup(t *testing.T) {
	root := t.TempDir()
	g := Game{ID: "sample", Mode: native, Folder: root}
	path := put(t, root, "savedata/game/slot01.dat", "12345")
	other := put(t, root, "elsewhere", "not a save")
	os.Symlink(other, filepath.Join(root, "savedata", "link"))
	rt := Runtime{Data: t.TempDir()}
	out, err := rt.backup(g, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 1 || z.File[0].Name != "game/slot01.dat" || !regular(path) {
		t.Fatal(z.File)
	}
}

func TestLaunchSafety(t *testing.T) {
	dir := t.TempDir()
	g := Game{Title: "A game", ID: "test", Folder: dir, Mode: wine, Executable: put(t, dir, "Game; $(example).exe", "MZ")}
	r := Runtime{Data: t.TempDir(), Player: "/usr/bin/true", Core: put(t, dir, "tampered", "bad")}
	cmd, err := r.command(g, "/usr/bin/true")
	if err != nil || len(cmd.Args) != 2 || cmd.Args[1] != g.Executable || cmd.Dir != dir {
		t.Fatal(err, cmd)
	}
	g.Mode = native
	g.Archive = put(t, dir, "game.pfs", "pf8")
	if _, err = r.command(g, ""); err == nil || !strings.Contains(err.Error(), "已验证") {
		t.Fatal(err)
	}
}

func TestEngineClues(t *testing.T) {
	for _, k := range []struct{ name, want string }{
		{"Data.Xp3", "KiriKiri / XP3"}, {"UnityPlayer.dll", "Unity"}, {"GameExe.dat", "Windows"},
		{"SiglusEngine.exe", "SiglusEngine"}, {"nscript.dat", "NScripter"}, {"reallive.exe", "RealLive"},
		{"startup.tjs", "KiriKiri / XP3"}, {"BGI.exe", "BGI / Ethornell"}, {"data/empty", "Windows"},
	} {
		t.Run(k.name, func(t *testing.T) {
			d := t.TempDir()
			put(t, d, "play.exe", "MZ")
			put(t, d, k.name, "")
			g, e := inspect(d, "")
			if e != nil || g == nil || g.Engine != k.want || g.Probe != "" || g.Mode != wine {
				t.Fatal(g, e)
			}
		})
	}
	d := t.TempDir()
	put(t, d, "play.exe", "MZ")
	put(t, d, "renpy/file", "")
	put(t, d, "game/file", "")
	if g, e := inspect(d, ""); e != nil || g == nil || g.Engine != "Ren’Py" {
		t.Fatal(g, e)
	}
}

func TestReconnect(t *testing.T) {
	d := t.TempDir()
	put(t, d, "play.exe", "MZ")
	put(t, d, "play.pfs", "pf8")
	shelf := newGame(byID("102"))
	shelf.Note = "第二章"
	shelf.Favorite = true
	other := newGame(Work{})
	l := Library{Version: 1, Games: []*Game{shelf, other}}
	g, err := inspect(d, "")
	if err != nil || g == nil {
		t.Fatal(err)
	}
	g.Probe = "recognized"
	linked, changed, err := l.add(g, shelf.ID)
	if err != nil || !changed || linked != shelf || linked.Note != "第二章" || !linked.Favorite || linked.Probe != "recognized" || linked.Engine != "ARTEMIS / PF8" || len(l.Games) != 2 {
		t.Fatal(linked, err)
	}
	if _, changed, err := l.add(g, other.ID); err == nil || changed || other.Folder != "" {
		t.Fatal("duplicate ownership")
	}
}

func TestMovedFolderAndDetach(t *testing.T) {
	root := t.TempDir()
	one := filepath.Join(root, "Windbell")
	two := filepath.Join(root, "new")
	put(t, one, "windbell.exe", "MZ")
	put(t, one, "windbell.pfs", "pf8")
	put(t, one, "savedata/slot001", "my-save")
	original, err := inspect(one, "")
	if err != nil || original == nil {
		t.Fatal(err)
	}
	l := Library{Version: 1, Games: []*Game{original}}
	l.finish(original.ID, native, time.Now(), time.Minute)
	original.Note = "读到序章"
	if err = os.Rename(one, two); err != nil {
		t.Fatal(err)
	}
	for _, detach := range []bool{false, true} {
		if detach {
			original.detach()
			if original.files() || len(original.choices()) != 0 || !regular(filepath.Join(two, "savedata/slot001")) {
				t.Fatal("unlinked copy")
			}
		}
		moved, err := inspect(two, "")
		if err != nil || moved == nil {
			t.Fatal(err)
		}
		g, changed, err := l.add(moved, "")
		if err != nil || !changed || g != original || len(l.Games) != 1 || len(l.History) != 1 || g.Seconds != 60 || !g.files() || g.Note != "读到序章" {
			t.Fatal(g, err)
		}
	}
}
