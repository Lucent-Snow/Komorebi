package main

import "github.com/egoist/mygo/ui"

type colors struct {
	ink, body, muted, light, edge, paper, face, ice, blue, azure, sky, coral ui.Color
	navTop, navBottom, navLine, selection, pressed, navHover, blush          ui.Color
	scene                                                                    *ui.SVG
}

var day = colors{
	ink: ui.Hex("#15243D"), body: ui.Hex("#405370"), muted: ui.Hex("#718199"), light: ui.Hex("#8597B1"), edge: ui.Hex("#DFE7F1"),
	paper: ui.Hex("#FCFDFF"), face: white, ice: ui.Hex("#F1F6FC"), blue: ui.Hex("#2372E7"), azure: ui.Hex("#3083F3"), sky: ui.Hex("#E3EFFF"), coral: ui.Hex("#E94F6E"),
	navTop: ui.Hex("#F2F7FE"), navBottom: ui.Hex("#EAF3FF"), navLine: ui.Hex("#DFEAF8"), selection: ui.Hex("#DCEBFF"), pressed: ui.Hex("#CFE4FF"), navHover: ui.RGBA(255, 255, 255, .82), blush: ui.Hex("#FFF1F5"), scene: skyArt,
}
var moon = colors{
	ink: ui.Hex("#EAF2FF"), body: ui.Hex("#C3D1E8"), muted: ui.Hex("#9CAEC9"), light: ui.Hex("#849BBD"), edge: ui.Hex("#314463"),
	paper: ui.Hex("#101A2C"), face: ui.Hex("#20314B"), ice: ui.Hex("#192941"), blue: ui.Hex("#80BBFF"), azure: ui.Hex("#297AF0"), sky: ui.Hex("#253F63"), coral: ui.Hex("#FF829E"),
	navTop: ui.Hex("#17243B"), navBottom: ui.Hex("#19263C"), navLine: ui.Hex("#263955"), selection: ui.Hex("#233F66"), pressed: ui.Hex("#335685"), navHover: ui.RGBA(124, 169, 243, .14), blush: ui.Hex("#472B45"), scene: nightArt,
}

func makeTheme(t *ui.Theme, p colors) *ui.Theme {
	result := *t
	result.Background = p.paper
	result.Surface = p.face
	result.Text = p.ink
	result.TextMuted = p.muted
	result.Border = p.edge
	result.Accent = p.azure
	result.AccentText = white
	return &result
}

var dayTheme = makeTheme(ui.LightTheme(), day)
var moonTheme = makeTheme(ui.DarkTheme(), moon)

func palette(c *ui.Context) *colors {
	if c.Theme().Dark {
		return &moon
	}
	return &day
}
