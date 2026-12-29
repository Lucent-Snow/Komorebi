package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImportArtworkDirectory(t *testing.T) {
	profile, src, outside := t.TempDir(), t.TempDir(), t.TempDir()
	inv := put(t, src, "catalog.json", `{"items":[{"name":"Ocean"}]}`)
	const cover, hero = "101-library_600x900.jpg", "101-library_hero.jpg"
	put(t, src, cover, "cover")
	put(t, src, hero, "hero")
	original := put(t, outside, cover, "keep")
	dir := filepath.Join(profile, "Artwork")
	if err := os.Symlink(outside, dir); err != nil {
		t.Fatal(err)
	}
	load := func() error {
		return importCatalog(&Library{Version: schema}, Runtime{Data: profile}, inv, src, "", "")
	}
	if err := load(); err == nil {
		t.Error("accepted a linked artwork directory")
	}
	if data, err := os.ReadFile(original); err != nil || string(data) != "keep" {
		t.Error("changed an external file", err)
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 1 {
		t.Error("created external files", err)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := load(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{cover: "cover", hero: "hero"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != want {
			t.Fatal("local artwork missing", err)
		}
	}
}
