package gamedir

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func fixture(t testing.TB, dir, path, data string) string {
	t.Helper()
	name := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestHasHeaderRequiresALocalFile(t *testing.T) {
	dir := t.TempDir()
	path := fixture(t, dir, "book.exe", "MZ")
	if !HasHeader(path, "MZ") || HasHeader(path, "MZlong") || HasHeader(dir, "MZ") || IsLocalFile(nil) {
		t.Fatal("invalid header or file type")
	}
	link := filepath.Join(dir, "link.exe")
	if err := os.Symlink(path, link); err != nil {
		t.Skip("symlinks unavailable")
	}
	if HasHeader(link, "MZ") {
		t.Fatal("read through a replacement symlink")
	}
}

func TestMatcherBoundaries(t *testing.T) {
	d := t.TempDir()
	put := func(path, data string) string { return fixture(t, d, path, data) }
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

func TestUtilitiesDoNotHideChildGames(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"BHVC.EXE", "ファイル破損チェックツール.exe", "Helper64.exe", "Settings.exe",
		"UnityCrashHandler64.exe", "crashpad_handler.exe", "unins000.exe", "SeTuP.exe",
		"VC_redist.x64.exe", "アンインストール.exe", "安裝.exe", "卸載.exe",
	} {
		path := fixture(t, dir, name, "MZ")
		if _, err := Inspect(dir, path); err == nil {
			t.Errorf("accepted forced utility %q", name)
		}
	}
	exe := fixture(t, dir, "Story/Story.EXE", "MZ")
	s := Discover([]string{dir})
	if len(s.Items) != 1 || s.Items[0].Executable != canonical(exe) {
		t.Fatalf("expected only the child game, got %+v", s)
	}
}

func TestExecutableRanking(t *testing.T) {
	for _, test := range []struct {
		folder string
		exes   []string
		want   string
	}{
		{"Star × Sea", []string{"Game.exe", "StarSea.exe", "STARxSEA.EXE"}, "STARxSEA.EXE"},
		{"Star Sea", []string{"A.exe", "Star_Sea_ChS.exe"}, "Star_Sea_ChS.exe"},
		{"Cloud", []string{"Game.exe", "Cloud_cn.exe"}, "Cloud_cn.exe"},
		{"Night", []string{"Night_chs.exe", "night.EXE"}, "night.EXE"},
		{"Book", []string{"BHVC.exe", "BHVCStory.exe", "Launcher.exe"}, "BHVCStory.exe"},
		{"Shelf", []string{"ファイル破損チェックツール.exe", "読書.exe"}, "読書.exe"},
		{"Choice", []string{"B.exe", "A.exe"}, "A.exe"},
	} {
		t.Run(test.folder, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), test.folder)
			for _, name := range test.exes {
				fixture(t, dir, name, "MZ")
			}
			g, err := Inspect(dir, "")
			if err != nil || g == nil || filepath.Base(g.Executable) != test.want {
				t.Fatalf("wanted %s, got %+v, %v", test.want, g, err)
			}
		})
	}
}

func TestArchivePairingAndExplicitChoices(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Sea")
	other := fixture(t, dir, "Cloud.exe", "MZ")
	otherArchive := fixture(t, dir, "cloud.pfs", "pf8")
	main := fixture(t, dir, "sea.EXE", "MZ")
	mainArchive := fixture(t, dir, "sea.PFS", "pf8")
	localized := fixture(t, dir, "Sea_cn.exe", "MZ")
	for _, test := range []struct{ input, exe, archive, mode string }{
		{dir, main, mainArchive, native},
		{other, other, otherArchive, wine},
		{otherArchive, other, otherArchive, native},
		{main, main, mainArchive, wine},
		{mainArchive, main, mainArchive, native},
		{localized, localized, mainArchive, wine},
	} {
		s := Discover([]string{test.input})
		if len(s.Items) != 1 {
			t.Fatalf("expected one candidate, got %+v", s)
		}
		g := s.Items[0]
		if g.Executable != canonical(test.exe) || g.Archive != canonical(test.archive) || g.Mode != test.mode {
			t.Errorf("input %s: got %+v", filepath.Base(test.input), g)
		}
	}
}

func TestArchiveOnlyWithLocalArt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Sea")
	fixture(t, dir, "addon.pfs", "pf8")
	fixture(t, dir, "BHVC.exe", "MZ")
	main := fixture(t, dir, "sea.PFS", "pf8")
	cover := fixture(t, dir, "Cover.JPG", "")
	banner := fixture(t, dir, "Banner.WebP", "")
	g, err := Inspect(dir, "")
	if err != nil || g == nil || g.Mode != native || g.Archive != main || g.Executable != "" ||
		g.Cover != cover || g.Banner != banner {
		t.Fatal(g, err)
	}
}

func TestIgnoreSymlinkClues(t *testing.T) {
	dir := t.TempDir()
	exe := fixture(t, dir, "story.exe", "MZ")
	fixture(t, dir, "RenPY/example", "")
	link := filepath.Join(dir, "game.exe")
	if err := os.Symlink(exe, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(dir, link); err == nil {
		t.Fatal("accepted a symlink as a forced executable")
	}
	if err := os.Symlink(dir, filepath.Join(dir, "game")); err != nil {
		t.Fatal(err)
	}
	g, err := Inspect(dir, "")
	if err != nil || g == nil || g.Engine != "Windows" {
		t.Fatal(g, err)
	}
	if err := os.Remove(filepath.Join(dir, "game")); err != nil {
		t.Fatal(err)
	}
	fixture(t, dir, "GaMe/example", "")
	if g, err := Inspect(dir, ""); err != nil || g == nil || g.Engine != "Ren’Py" {
		t.Fatal(g, err)
	}
}

// No stems match. Comparing each executable with every archive is unnecessary.
func BenchmarkInspectManyFiles(b *testing.B) {
	dir := b.TempDir()
	for i := range 40 {
		fixture(b, dir, fmt.Sprintf("chapter%03d.pfs", i), "pf8")
		fixture(b, dir, fmt.Sprintf("story%03d.exe", i), "MZ")
	}
	for i := range 256 {
		fixture(b, dir, fmt.Sprintf("sprite%03d.png", i), "")
	}
	for b.Loop() {
		g, err := Inspect(dir, "")
		if err != nil || g == nil {
			b.Fatal(g, err)
		}
	}
}

func BenchmarkDiscoverNoGames(b *testing.B) {
	dir := b.TempDir()
	for i := range 24 {
		for j := range 16 {
			fixture(b, dir, fmt.Sprintf("%d/page%03d.dat", i, j), "")
		}
	}
	paths := []string{dir}
	for b.Loop() {
		if s := Discover(paths); len(s.Items)+len(s.Problems) != 0 {
			b.Fatal(s)
		}
	}
}

func TestDecomposedKanaAndFullWidthFolder(t *testing.T) {
	exe, _ := chooseFiles("シ\u3099ャスミンＡ", []string{"Other.exe", "ジャスミンa.exe"}, nil)
	if exe != "ジャスミンa.exe" {
		t.Fatal("equivalent title did not match", exe)
	}
}
