package steamlib

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func install(t *testing.T, root, id, dir string) string {
	t.Helper()
	folder := filepath.Join(root, "steamapps", "common", dir)
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprintf(`"AppState" {
	"appid" %q "name" "Paper \"Cloud\"" "StateFlags" "4" "installdir" %q
	"UserConfig" { "name" "ignored" "appid" "999" "installdir" "other" }
	"InstalledDepots" { "5" { "manifest" "unused" } }
}`, id, dir)
	write(t, filepath.Join(root, "steamapps", "appmanifest_"+id+".acf"), text)
	return folder
}

func TestScanAndLookup(t *testing.T) {
	root, extra, legacy := t.TempDir(), t.TempDir(), t.TempDir()
	a := install(t, root, "24", "风与纸")
	b := install(t, extra, "12", "Paper Cloud")
	c := install(t, legacy, "36", "Cloud")
	install(t, root, "48", "Not indexed")
	index := fmt.Sprintf("\uFEFF"+`"LibraryFolders" { // fictional
	"0" { "path" %q "apps" { "24" "128" } }
	"1" { "path" %q "label" "" "apps" { "12" "256" } }
	"2" %q
	"TimeNextStatsReport" "0"
}`, root, extra, legacy)
	write(t, filepath.Join(root, "steamapps", "libraryfolders.vdf"), index)
	got, err := Scan(root)
	want := []Install{
		{12, `Paper "Cloud"`, systemPath(b)},
		{24, `Paper "Cloud"`, systemPath(a)},
		{36, `Paper "Cloud"`, systemPath(c)},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Scan = %#v, %v", got, err)
	}
	if g, ok := Lookup(root, b); !ok || g != want[0] {
		t.Fatal("missing external install")
	}
	if g, ok := LookupID(root, 24); !ok || g != want[1] {
		t.Fatal("missing primary install")
	}
	if err := os.Mkdir(filepath.Join(a, "child"), 0700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "steamapps", "common", filepath.Base(a))
	write(t, filepath.Join(other, "steam_appid.txt"), "24")
	alias := filepath.Join(filepath.Dir(a), "Alias")
	if err := os.Symlink(a, alias); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", other, alias, filepath.Dir(a), filepath.Join(a, "child"), a + "/child/.."} {
		if _, ok := Lookup(root, path); ok {
			t.Fatal("matched an unrelated folder")
		}
	}
}

func TestAmbiguous(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	first := install(t, root, "11", "One")
	install(t, other, "11", "Two")
	shared := install(t, root, "12", "Shared")
	install(t, root, "13", "Shared")
	install(t, root, "14", "Only")
	write(t, filepath.Join(root, "steamapps", "libraryfolders.vdf"), fmt.Sprintf(`"libraryfolders" {"1" %q}`, other))
	got, err := Scan(root)
	if err != nil || len(got) != 1 || got[0].AppID != 14 {
		t.Fatal(got, err)
	}
	for _, f := range []string{first, shared} {
		if _, ok := Lookup(root, f); ok {
			t.Fatal("ambiguous root")
		}
	}
	if _, ok := LookupID(root, 11); ok {
		t.Fatal("ambiguous ID")
	}
}

func TestRefuseLinks(t *testing.T) {
	for _, name := range []string{"steamapps", "steamapps/common", "steamapps/common/One", "steamapps/appmanifest_10.acf", "steamapps/libraryfolders.vdf", "hardlink"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dir := install(t, root, "10", "One")
			write(t, filepath.Join(root, "steamapps", "libraryfolders.vdf"), `"libraryfolders" {}`)
			if name == "hardlink" {
				if err := os.Link(filepath.Join(root, "steamapps", "appmanifest_10.acf"), filepath.Join(root, "other")); err != nil {
					t.Fatal(err)
				}
			} else {
				src := filepath.Join(root, name)
				dst := filepath.Join(t.TempDir(), "target")
				if err := os.Rename(src, dst); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(dst, src); err != nil {
					t.Fatal(err)
				}
			}
			if items, _ := Scan(root); len(items) > 0 {
				t.Fatal("followed a link")
			}
			if _, ok := Lookup(root, dir); ok {
				t.Fatal("linked install accepted")
			}
		})
	}
}

func TestInvalidData(t *testing.T) {
	const good = `"AppState" {"appid" "15" "installdir" "One" "name" "Book" "StateFlags" "4"}`
	for _, s := range []string{"0", "-1", "+1", "01", " 1", "1 ", "2147483648", "4294967296", "１", "1.0"} {
		if appID(s) != 0 {
			t.Errorf("accepted ID %q", s)
		}
	}
	if appID("1") != 1 || appID("2147483647") != 2147483647 {
		t.Fatal("ID boundaries")
	}
	for _, s := range []string{good + " {}", good[:len(good)-1], "\x00" + good, good + "\xff",
		strings.Replace(good, "One", "../One", 1), strings.Replace(good, "One", `..\\One`, 1),
		strings.Replace(good, "One", "/other", 1), strings.Replace(good, "One", "..", 1),
		strings.Replace(good, "4", "2", 1), strings.Replace(good, "4", "5", 1), strings.Replace(good, "15", "16", 1),
		strings.Replace(good, "appid", "other", 1), strings.Replace(good, "appid", `APPID" "15" "appid`, 1),
		strings.Replace(good, "name", `installdir" "Two" "name`, 1), strings.Replace(good, "Book", "", 1),
		strings.Replace(good, "AppState", "Other", 1),
	} {
		if _, _, ok := manifest(s, 15); ok {
			t.Errorf("accepted %q", s)
		}
	}
	for _, s := range []string{`"libraryfolders" {"0" {"path" "one" "PATH" "two"}}`, `"libraryfolders" {"0" "a" "0" "b"}`,
		`"libraryfolders" {"0" {"apps" "fake"}}`, `"libraryfolders" {"0" { #include "file" }}`,
		`"libraryfolders" {` + strings.Repeat(`"x" {`, 20) + strings.Repeat("}", 21)} {
		if _, ok := libraries(s); ok {
			t.Errorf("accepted malformed index %q", s)
		}
	}
	root := t.TempDir()
	install(t, root, "15", "One")
	write(t, filepath.Join(root, "steamapps", "appmanifest_15.acf"), strings.Replace(good, "4", "6", 1))
	if g, ok := LookupID(root, 15); !ok || g.Title != "Book" {
		t.Fatal("installed primary title missing without index")
	}
	write(t, filepath.Join(root, "steamapps", "appmanifest_15.acf"), strings.Repeat(" ", 256<<10)+good)
	if items, err := Scan(root); err != nil || len(items) > 0 {
		t.Fatal("oversized manifest", err)
	}
	write(t, filepath.Join(root, "steamapps", "libraryfolders.vdf"), `"libraryfolders" {`)
	if items, err := Scan(root); err == nil || len(items) > 0 {
		t.Fatal("used a truncated index")
	}
}

func TestMountFilter(t *testing.T) {
	v := volumes{{"/", true}, {"/volumes/local", true}, {"/volumes/remote", false}, {"/disk/remote", false}}
	for _, path := range []string{"/Volumes/Missing/app", "/Volumes/REMOTE/app", "/disk/remote/app", "/Volumes/LocalCopy/app"} {
		if v.allows(path) {
			t.Fatal("unsafe volume", path)
		}
	}
	if !v.allows("/Volumes/Local/app") || !v.allows("/disk/local") {
		t.Fatal("local volume rejected")
	}
}

func TestFromFolderDoesNotFollowOtherLibraries(t *testing.T) {
	root, extra := t.TempDir(), t.TempDir()
	folder := install(t, root, "98", "Wind Bell")
	install(t, extra, "98", "Other")
	write(t, filepath.Join(root, "steamapps", "libraryfolders.vdf"), fmt.Sprintf(`"libraryfolders" {"1" %q}`, extra))
	write(t, filepath.Join(folder, "steam_appid.txt"), "100")
	install(t, root, "99", "Wind")
	if got, ok := FromFolder(folder); !ok || got.AppID != 98 {
		t.Fatal(got, ok)
	}
	for _, path := range []string{"", "relative", filepath.Dir(folder), filepath.Join(folder, "inside"), folder + "/../Wind Bell"} {
		if _, ok := FromFolder(path); ok {
			t.Fatal("accepted unrelated path")
		}
	}
	install(t, root, "101", "Wind Bell")
	if _, ok := FromFolder(folder); ok {
		t.Fatal("accepted conflicting manifests")
	}
}
