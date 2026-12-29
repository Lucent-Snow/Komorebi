package main

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Keep motion tied to an interaction. Pose and content changes can run in
// paint-only frames, without rebuilding a shelf or retriggering its search.
var (
	// Covers and panels move in points only. MyGo can fold a translation
	// into the geometry of the shadow and rounded clip. Scaling those large
	// surfaces would require transforming them on every frame.
	lift       = ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: .085, Precision: .065}}
	pop        = ui.Animation{Spring: ui.SpringOptions{Duration: 275 * time.Millisecond, Bounce: .26}}
	drift      = ui.Animation{Duration: 380 * time.Millisecond, Ease: ui.EaseOut}
	tint       = ui.ElementTransition{Duration: 135 * time.Millisecond, Colors: true}
	revealPage = ui.ElementTransition{
		Duration: 195 * time.Millisecond, Colors: true,
		Enter: &ui.Motion{Y: 7, Opacity: .58},
	}
	revealHeart = ui.ElementTransition{
		Duration: 150 * time.Millisecond, ExitDuration: 100 * time.Millisecond, Colors: true,
		Enter: &ui.Motion{Scale: .8, Y: 3}, Exit: &ui.Motion{Scale: .9},
	}
	revealSheet = ui.ElementTransition{
		Duration: 155 * time.Millisecond, ExitDuration: 120 * time.Millisecond, Colors: true,
		Enter: &ui.Motion{}, Exit: &ui.Motion{Y: 5},
	}
)

func iconFeedback(button, glyph ui.Element) {
	p := ui.Pose{}
	if !button.IsDisabled() {
		if button.Pressed() {
			p.Scale = .85
		} else if button.Hovered() || button.FocusVisible() {
			p.Scale = 1.12
		}
	}
	glyph.AnimatePose(p, pop).ContentTransition(ui.ContentTransition{Animation: &pop})
}

func liftCover(box ui.Element, hover, pressed bool) {
	p := ui.Pose{}
	if pressed {
		p.Y = 2
	} else if hover {
		p.Y = -6
	}
	box.AnimatePose(p, lift)
}

// DialogBase mounts the panel together with its backdrop. Move just the
// panel as it opens. The backdrop keeps intercepting clicks across the window.
func sheetMotion(c *ui.Context, backdrop, panel ui.Element) {
	backdrop.Transition(revealSheet)
	if c.Instant() || c.Preferences().ReduceMotion {
		return
	}
	opened := ui.Local(panel, "open", func() bool { return false })
	pose := ui.Pose{}
	if !*opened {
		pose = ui.Pose{Y: 16}
		*opened = true
		c.Invalidate()
	}
	panel.AnimatePose(pose, lift)
}
