package main

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

var (
	white = ui.RGB(255, 255, 255)
	fast  = ui.Animation{Duration: time.Millisecond * 155, Ease: ui.EaseOut}
)
var drawings = map[string]string{
	"moon":     `<path d="M20.5 14.5A9 9 0 0 1 9.5 3.3a9 9 0 1 0 11 11.2Z"/><path d="M17 3v6m-3-3h6"/>`,
	"library":  `<path d="M4 4v16M8 4v16m4-16v16m3-15 5 14"/>`,
	"home":     `<path d="m3 10 9-7 9 7v9a2 2 0 0 1-2 2h-4v-7H9v7H5a2 2 0 0 1-2-2Z"/>`,
	"heart":    `<path d="M12 20.7C9 18.1 2.3 14.2 2.3 8.6A5.1 5.1 0 0 1 12 6.1a5.1 5.1 0 0 1 9.7 2.5c0 5.6-6.7 9.5-9.7 12.1Z"/>`,
	"liked":    `<path fill="currentColor" d="M12 20.7C9 18.1 2.3 14.2 2.3 8.6A5.1 5.1 0 0 1 12 6.1a5.1 5.1 0 0 1 9.7 2.5c0 5.6-6.7 9.5-9.7 12.1Z"/>`,
	"time":     `<path d="M3 5v5h5M3.3 9.5a9 9 0 1 1 1 7M12 7v5l3 2"/>`,
	"clock":    `<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>`,
	"screen":   `<rect x="2.5" y="4" width="19" height="13" rx="2.5"/><path d="M8 20h8M12 17v3"/>`,
	"bookmark": `<path d="M6 4a1.5 1.5 0 0 1 1.5-1.5h9A1.5 1.5 0 0 1 18 4v17l-6-4-6 4Z"/>`,
	"check":    `<path d="m5 12 4 4 10-10"/>`,
	"done":     `<circle cx="12" cy="12" r="9.3"/><path d="m7.7 12.2 3 3 5.8-6.2"/>`,
	"pause":    `<circle cx="12" cy="12" r="9.3"/><path d="M10 9v6m4-6v6"/>`,
	"go":       `<circle cx="12" cy="12" r="9.3"/><path d="M10 8.5v7l5.5-3.5Z"/>`,
	"play":     `<path fill="currentColor" stroke="none" d="M6 4.65Q6 2 8.5 3.4l12.1 7.1q2.2 1.5 0 3L8.5 20.6Q6 22 6 19.35Z"/>`,
	"search":   `<circle cx="10.5" cy="10.5" r="7"/><path d="m16 16 5 5"/>`,
	"add":      `<path d="M5 12h14M12 5v14"/>`,
	"close":    `<path d="m6 6 12 12M18 6 6 18"/>`,
	"down":     `<path d="m6 9 6 6 6-6"/>`,
	"right":    `<path d="m9 6 6 6-6 6"/>`,
	"back":     `<path d="m15 6-6 6 6 6"/>`,
	"more":     `<g stroke="none" fill="currentColor"><circle cx="4.5" cy="12" r="1.8"/><circle cx="12" cy="12" r="1.8"/><circle cx="19.5" cy="12" r="1.8"/></g>`,
	"sort":     `<path d="M3 6h11M3 11h8m-8 5h5M17 5v14m-4-4 4 4 4-4"/>`,
	"grid":     `<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>`,
	"list":     `<path d="M4 6h1m4 0h11M4 12h1m4 0h11M4 18h1m4 0h11"/>`,
	"folder":   `<path d="M3 18V6a2 2 0 0 1 2-2h5l2 3h7a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2ZM3 10h18"/>`,
	"link":     `<path d="m9 15 6-6m-4-2 2-2a4.25 4.25 0 0 1 6 6l-2 2M7 11l-2 2a4.25 4.25 0 0 0 6 6l2-2"/>`,
	"photo":    `<rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8" cy="8" r="1.5"/><path d="m3 17 5-5 4 4 4-6 5 5"/>`,
	"backup":   `<path d="M3 15v4a1.5 1.5 0 0 0 1.5 1.5h15A1.5 1.5 0 0 0 21 19v-4M12 3v12m-5-5 5 5 5-5"/>`,
	"edit":     `<path d="m4 16 13-13 4 4-13 13-5 1Zm10-10 4 4"/>`,
	"trash":    `<path d="M3 6h18M9 6V3h6v3m4 0-1 14H6L5 6m5 4v6m4-6v6"/>`,
	"settings": `<circle cx="12" cy="12" r="3.3"/><path d="m9.8 2.5-.6 2.3-1.9 1.1L5 5.3 2.8 9l1.7 1.7v2.6L2.8 15 5 18.7l2.3-.6 1.9 1.1.6 2.3h4.4l.6-2.3 1.9-1.1 2.3.6 2.2-3.7-1.7-1.7v-2.6L21.2 9 19 5.3l-2.3.6-1.9-1.1-.6-2.3Z"/>`,
	"sun":      `<circle cx="12" cy="12" r="4.5"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.4 1.4m11.2 11.2L19 19M5 19l1.4-1.4M17.6 6.4 19 5"/>`,
	"spark":    `<path d="M9 4.5Q9.7 12 17 13Q9.7 14 9 21.5Q8 14 1 13Q8 12 9 4.5Z M18 2v6m-3-3h6"/>`,
	"chip":     `<rect x="5" y="5" width="14" height="14" rx="3"/><path d="M9 2v3m6-3v3M9 19v3m6-3v3M2 9h3m-3 6h3m14-6h3m-3 6h3"/><rect x="9" y="9" width="6" height="6" rx="1"/>`,
	"book":     `<path d="M12 6Q8 3 2.5 4v14Q8 17 12 20Q16 17 21.5 18V4Q16 3 12 6V20"/>`,
	"info":     `<circle cx="12" cy="12" r="9"/><path d="M12 11v5m0-9v.5"/>`,
}
var svgIcons = func() map[string]*ui.SVG {
	m := map[string]*ui.SVG{}
	for k, path := range drawings {
		m[k] = ui.MustParseSVG([]byte(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8">%s</svg>`, path)))
	}
	return m
}()

func icon(c *ui.Context, id string, size float32, color ui.Color) ui.Element {
	return ui.Icon(c, svgIcons[id]).Size(size, size).TextColor(color).Shrink(0)
}

func txt(c *ui.Context, s string, sz float32, weight int, col ui.Color) ui.Element {
	return ui.Text(c, s).FontSize(sz).FontWeight(weight).TextColor(col).SingleLine()
}

func base(c *ui.Context, label string) ui.Element {
	return ui.ButtonBase(c).Label(label).Cursor(ui.CursorPointer).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
}

func ico(c *ui.Context, name, label string, size float32, fg ui.Color) ui.Element {
	b := base(c, label).Size(32, 32).Radius(8).Tooltip(label)
	if b.Hovered() {
		b.Background(ui.RGBA(118, 156, 208, .14))
		fg = palette(c).blue
	}
	if b.Pressed() {
		b.Background(palette(c).sky)
	}
	return b.Transition(tint).Children(func() { iconFeedback(b, icon(c, name, size, fg)) })
}

func action(c *ui.Context, name, label string, primary bool) ui.Element {
	b := base(c, label).Padding(0, 14).Height(35).Gap(6).Radius(9)
	fg := palette(c).body
	if primary {
		fg = white
		b.Background(ui.Hex("#2067D2")).Shadow(0, 2, 6, 0, ui.RGBA(32, 105, 218, .17))
		if b.Hovered() {
			b.Background(ui.Hex("#1959B8"))
		}
		if b.Pressed() {
			b.Background(ui.Hex("#174CA0"))
		}
	} else {
		b.Background(palette(c).face).Border(1, palette(c).edge)
		if b.Hovered() {
			b.Background(palette(c).ice)
			fg = palette(c).blue
		}
		if b.Pressed() {
			b.Background(palette(c).sky)
		}
	}
	return b.Transition(tint).Children(func() {
		if name != "" {
			iconFeedback(b, icon(c, name, 16, fg))
		}
		txt(c, label, 13.2, 550, fg)
	})
}

func dot(c *ui.Context, sz float32, color ui.Color) {
	ui.Box(c).Size(sz, sz).Radius(sz / 2).Background(color)
}

func line(c *ui.Context)            { ui.Box(c).Height(1).Background(palette(c).edge).Shrink(0) }
func place(e ui.Element) ui.Element { return e.Absolute().Top(0).Left(0).Right(0).Bottom(0) }
func blend(t bool) float32 {
	if t {
		return 1
	}
	return 0
}
