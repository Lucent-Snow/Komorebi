package gamedir

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestMatcherBoundaries(t *testing.T) {
	d := t.TempDir()
	put := func(path, data string) string {
		name := filepath.Join(d, path)
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	install := put("game/setup.exe", "MZ")
	exe := put("game/fiction.EXE", "MZ")
	put("game/launcher.exe", "MZ")
	put("game/addon.pfs", "pf8")
	archive := put("game/fiction.PFS", "pf8")
	put("bad/data.pfs", "pf7")
	put("bad/test.exe", "plain")
	put("deep/a/b/game.exe", "MZ")
	put("prefix/other.exe", "MZ")
	put(".hidden/game.exe", "MZ")
	scan := Discover([]string{d, exe})
	if len(scan.Items) != 1 || scan.Items[0].Executable != canonical(exe) || scan.Items[0].Archive != canonical(archive) {
		t.Fatal("selection or search depth")
	}
	if result := Discover([]string{install}); len(result.Items) != 0 {
		t.Fatal("selected installer")
	}
	if _, err := Inspect(filepath.Join(d, "game"), install); err == nil {
		t.Fatal("forced installer")
	}
	if _, err := Inspect(filepath.Join(d, "bad"), exe); err == nil {
		t.Fatal("cross-directory executable")
	}
	if g := Discover([]string{exe}).Items[0]; g.Mode != wine {
		t.Fatal(g.Mode)
	}
	if g := Discover([]string{archive}).Items[0]; g.Mode != native {
		t.Fatal(g.Mode)
	}
}

func TestBatchIsBounded(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 206; i++ {
		d := filepath.Join(dir, fmt.Sprint(i))
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "game.exe"), []byte("MZ"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := Discover([]string{dir})
	if len(r.Items) != 200 || r.Skipped != 6 {
		t.Fatal(len(r.Items), r.Skipped)
	}
}
