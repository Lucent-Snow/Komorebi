package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Measure the actual merge, including the atomic library save. The games are
// already discovered. Each iteration starts from the same shelf.
func BenchmarkImportBatch(b *testing.B) {
	root, profile := b.TempDir(), b.TempDir()
	const existing, incoming = 250, 32
	games := make([]*Game, existing+incoming)
	for i := range games {
		id := strconv.Itoa(i)
		folder := filepath.Join(root, id)
		if err := os.Mkdir(folder, 0700); err != nil {
			b.Fatal(err)
		}
		games[i] = &Game{ID: id, Title: id, Folder: folder}
	}
	scan := Scan{Items: games[existing:]}
	b.ReportAllocs()
	for b.Loop() {
		l := &Library{Version: schema, Games: games[:existing:existing]}
		a := &App{lib: l, rt: Runtime{Data: profile}, ready: make(map[string]bool)}
		a.integrate(scan, "")
		if len(l.Games) != len(games) {
			b.Fatal("incomplete merge", a.message)
		}
	}
}

func TestImportBatchPhysicalIdentity(t *testing.T) {
	root := t.TempDir()
	primary, alternate, other := t.TempDir(), t.TempDir(), t.TempDir()
	g := &Game{ID: "first", Title: "First", Folder: primary, Alternate: alternate}
	second := &Game{ID: "second", Title: "Second", Folder: other}
	l := &Library{Version: schema, Games: []*Game{g, second}}
	folders := make(importFolders)
	for i, path := range []string{primary, alternate} {
		link := filepath.Join(root, strconv.Itoa(i))
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		item := &Game{ID: "alias", Title: "Alias", Folder: link}
		if linked, changed, err := l.addInBatch(item, "", folders); err != nil || changed || linked != g {
			t.Fatal("duplicate physical folder", err)
		}
		if _, _, err := l.addInBatch(item, second.ID, folders); err == nil || second.Folder != other {
			t.Fatal("accepted another game's folder")
		}
	}
	missing := filepath.Join(root, "unavailable")
	if !folders.same(missing, root+"/./unavailable") || folders.same(missing, other) || folders.same("", "") {
		t.Fatal("lost clean-path or missing-folder semantics")
	}
	if err := os.Symlink(other, missing); err != nil {
		t.Fatal(err)
	}
	if folders.same(missing, other) || !make(importFolders).same(missing, other) || !sameFile(missing, other) {
		t.Fatal("directory lookups should be stable for one batch only")
	}
}

func TestImportBatchAliasAndRollback(t *testing.T) {
	root := canonical(t.TempDir())
	moved := put(t, root, "first/windbell.exe", "MZ")
	newGameFile := put(t, root, "second/start.exe", "MZ")
	ambiguous := put(t, root, "third/ocean.exe", "MZ")
	g := newGame(byID("102"))
	g.Folder = filepath.Join(root, "missing")
	g.Note = "旧记录"
	first, second := newGame(byID("101")), newGame(byID("101"))
	l := &Library{Version: schema, Games: []*Game{g, first, second}, Featured: second.ID, InstalledOnly: true}
	a := newApp(l, Runtime{Data: put(t, root, "blocked", "file")})
	old := *g
	scan := discover([]string{moved, newGameFile, ambiguous})
	if len(scan.Items) != 3 {
		t.Fatal("missing candidates")
	}
	// A duplicate of a newly imported folder in the same batch.
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(filepath.Dir(newGameFile), alias); err != nil {
		t.Fatal(err)
	}
	scan.Items = append(scan.Items, &Game{ID: "extra", Title: "Duplicate", Folder: alias})
	a.integrate(scan, "")
	if !strings.Contains(a.message, "无法写入") || len(l.Games) != 3 || l.Games[0] != g || *g != old || l.Featured != second.ID || !l.InstalledOnly || a.ready[g.ID] {
		t.Fatal("failed write changed existing associations")
	}
	a.rt.Data = t.TempDir()
	a.integrate(scan, "")
	if len(l.Games) != 4 || l.Featured != g.ID || g.Note != old.Note || g.Executable != moved || first.Folder != "" || second.Folder != "" || !a.ready[g.ID] {
		t.Fatal("relink, duplicate, or ambiguous title handling changed", a.message)
	}
	saved, err := loadLibrary(a.rt.Data)
	if err != nil || len(saved.Games) != 4 || saved.Games[0].Executable != newGameFile {
		t.Fatal("incorrect saved merge", err)
	}
}
