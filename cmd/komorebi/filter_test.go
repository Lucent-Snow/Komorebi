package main

import (
	"slices"
	"testing"
)

func TestSearchNormalizationAndUpdate(t *testing.T) {
	dir := t.TempDir()
	g := newGame(works[0])
	g.Title = "シ\u3099ャスミン ＡＢＣ"
	l := &Library{Version: schema, Games: []*Game{g}}
	for _, q := range []string{"ジャスミン", "abc", "ＡＢＣ", "Ocean Studio", "oceanletter", "シ\u3099ャスミン", "Paper 2026"} {
		if len(l.filtered("library", q, nil)) != 1 {
			t.Errorf("no match for %q", q)
		}
	}
	g.Title = "新名称"
	if err := l.save(dir); err != nil {
		t.Fatal(err)
	}
	if len(l.filtered("library", "ジャスミン", nil)) != 0 || len(l.filtered("library", "新名称", nil)) != 1 {
		t.Fatal("renaming left stale search text")
	}
}

func TestShelfSortDoesNotChangeStoredOrder(t *testing.T) {
	a, b, c := newGame(works[0]), newGame(works[0]), newGame(works[1])
	a.Title, b.Title, c.Title = "BoOk", "book", "A"
	l := &Library{Version: schema, Games: []*Game{a, b, c}, Sort: 3}
	if !slices.Equal(l.filtered("library", "", nil), []*Game{c, a, b}) {
		t.Fatal("sort should be stable")
	}
	l.Sort = 0
	if !slices.Equal(l.filtered("library", "", nil), []*Game{a, b, c}) {
		t.Fatal("replaced stored order")
	}
	if len(l.search) != 0 {
		t.Fatal("no search text should be built without a query")
	}
}
