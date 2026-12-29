package main

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The tests advance the same clock that drives the window. A hover must
// have intermediate pixels, stop on its own and leave the hit target still.
func TestMotionAndRest(t *testing.T) {
	a := navigationFixture(t)
	for _, reduced := range []bool{false, true} {
		a.navigate("library")
		tt := ui.NewTesterWith(a.view, 920, 625, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
		rest := func() {
			t.Helper()
			tt.Advance(750 * time.Millisecond)
			if tt.FramePending() {
				t.Fatal("motion did not settle", reduced)
			}
		}
		rest()
		name := "详情 · " + a.lib.Games[0].Title
		pos, ok := tt.Find(name)
		if !ok {
			t.Fatal(name)
		}
		tt.Move(pos.X+pos.W/2, pos.Y+pos.H/2)
		if tt.FramePending() == reduced {
			t.Fatal("wrong hover scheduling", reduced)
		}
		start := bytes.Clone(tt.Image().Pix)
		tt.Advance(65 * time.Millisecond)
		mid := bytes.Clone(tt.Image().Pix)
		// Check the animation on the virtual clock, before the tooltip timer.
		tt.Advance(235 * time.Millisecond)
		if tt.FramePending() {
			t.Fatal("cover still requesting frames after 300 ms", reduced)
		}
		rest()
		if !reduced && (bytes.Equal(start, mid) || bytes.Equal(mid, tt.Image().Pix)) {
			t.Fatal("no intermediate hover")
		}
		if after, ok := tt.Find(name); !ok || after != pos {
			t.Fatal("hover moved the click target", pos, after)
		}
		navClick(t, tt, name)
		if tt.FramePending() == reduced {
			t.Fatal("wrong dialog scheduling", reduced)
		}
		tt.Advance(55 * time.Millisecond)
		tt.Key(0, ui.KeyEscape)
		if a.sheetOpen {
			t.Fatal("could not dismiss an opening panel")
		}
		rest()
		tt.Move(10, 10)
		tt.Key(ui.Cmd, ui.Key2)
		tt.Advance(52 * time.Millisecond)
		tt.Key(ui.Cmd, ui.Key1)
		rest()
		if a.page != "library" {
			t.Fatal("page changed after a transition was interrupted")
		}
	}
}
