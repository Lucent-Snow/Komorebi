package main

import (
	"fmt"
	"testing"
)

// Use the same multilingual records for both the unfiltered and search paths.
func BenchmarkLibraryFilter(b *testing.B) {
	l := &Library{Version: schema}
	for i := range 1000 {
		g := newGame(works[i%len(works)])
		g.Note = fmt.Sprintf("第 %d 章", i)
		g.State = i % len(states)
		l.Games = append(l.Games, g)
	}
	for _, tc := range []struct {
		name, page, query string
		want              int
	}{
		{"All", "library", "", 1000}, {"Progress", "s2", "", 200}, {"Search", "library", "Ocean Paper", 500}, {"NoMatch", "library", "月夜", 0},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if got := len(l.filtered(tc.page, tc.query, nil)); got != tc.want {
					b.Fatalf("got %d, want %d", got, tc.want)
				}
			}
		})
	}
}
