package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOptionalTitles(t *testing.T) {
	dir := t.TempDir()
	if w, err := loadTitles(dir); err != nil || len(w) != 0 {
		t.Fatal(w, err)
	}
	file := filepath.Join(dir, "titles.local.json")
	for _, bad := range []string{`[{"ID":"../fake","Title":"x"}]`, `[{"ID":"12","Title":"x"},{"ID":"12","Title":"y"}]`, `[{}]`} {
		if err := os.WriteFile(file, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadTitles(dir); err == nil {
			t.Fatal("invalid title accepted")
		}
	}
	if err := os.WriteFile(file, []byte(`[{"ID":"9001","Title":"纸灯","Keys":["paper-lamp"]}]`), 0600); err != nil {
		t.Fatal(err)
	}
	list, err := loadTitles(dir)
	if err != nil || len(list) != 1 || list[0].Title != "纸灯" {
		t.Fatal(list, err)
	}
	g := newGame(list[0])
	l := Library{Version: 1, Games: []*Game{g}}
	if err := l.valid(); err != nil || g.ArtID != "9001" {
		t.Fatal("lost artwork ID")
	}
}
