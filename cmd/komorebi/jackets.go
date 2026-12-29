package main

import "github.com/egoist/mygo/ui"

// The same title gets the same illustration in the grid, list and details.
// Reuse small vector scenes, including when a thumbnail is resized.
func jacketScene(shapes string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="160" height="128" viewBox="0 0 160 128" fill="currentColor">` + shapes + `</svg>`))
}

var jackets = [...]struct {
	tint ui.Color
	art  *ui.SVG
}{
	{ui.Hex("#CF7866"), jacketScene(`
		<circle cx="112" cy="48" r="26" fill="#FFF6CF"/>
		<path d="M0 49Q38 30 88 60T160 62V128H0Z" opacity=".33"/>
		<path d="M160 53Q124 58 76 81T0 75V128H160Z" opacity=".52"/>
		<path d="M0 66Q30 69 70 94T160 98V128H0Z"/>
		<path d="M78 20Q114 12 155 17Q129 20 78 20ZM54 44L119 39L93 44Z" fill="#fff" opacity=".5"/>
		<path d="M24 25q6 -2 9 2q2 -6 9 -7M51 34q5 -1 8 3q2 -5 7 -6M34 10q5 0 6 3q3 -4 7 -4" fill="none" stroke="currentColor" stroke-width="1.5"/>
	`)},
	{ui.Hex("#258B88"), jacketScene(`
		<circle cx="57" cy="45" r="21" fill="#FFFCDB"/>
		<path d="M0 38L29 54L41 49L61 59L91 41L105 46L160 20V128H0Z" opacity=".32"/>
		<path d="M0 60L43 77L64 73L93 84L160 58V128H0Z" opacity=".53"/>
		<path d="M0 77Q35 72 69 95T160 87V128H0Z"/>
		<path d="M12 28Q24 22 35 25T62 24Q32 31 12 28ZM70 12Q87 7 110 10Q86 16 70 12Z" fill="#fff" opacity=".42"/>
		<path d="M112 35l-9 24h5l-11 20h8L92 99h40l-13 -21h7l-10 -19h5ZM140 6l-12 33h6l-14 26h8l-17 31h52l-12 -26h8l-15 -32h6ZM12 45L2 68h5L-5 90h33L17 68h5Z"/>
	`)},
	{ui.Hex("#438E8C"), jacketScene(`
		<circle cx="118" cy="30" r="20" fill="#FFF6CF"/>
		<path d="M0 48Q40 30 88 64T160 57V128H0Z" opacity=".34"/>
		<path d="M0 76Q50 78 90 60T160 70V128H0Z" opacity=".6"/>
		<path d="M0 89Q46 58 110 86T160 79V128H0Z"/>
		<path d="M37 78L41 40H45L49 77ZM116 87L118 59H121L124 87Z" fill="#fff" opacity=".82"/>
		<path d="M43 40L42 11L48 15L45 40L71 53L64 56L43 44L21 60L18 53Z" fill="#fff"/>
		<path d="M119 60L129 43L131 48L121 60L132 75L127 74L119 62L101 61L102 57Z" fill="#fff"/>
		<path d="M8 16Q17 11 31 16L13 18ZM59 29Q80 25 86 31L62 31Z" fill="#fff" opacity=".52"/>
	`)},
	{ui.Hex("#8064AF"), jacketScene(`
		<path d="M111 14A24 24 0 1 0 136 44A22 22 0 0 1 111 14M38 7l2 7 7 2-7 2-2 7-2-7-7-2 7-2ZM74 37l1 5 5 1-5 1-1 5-1-5-5-1 5-1Z" fill="#FFF9DF"/>
		<path d="M0 67L14 54L63 77L105 63L122 67L160 49V128H0Z" opacity=".38"/>
		<path d="M0 74L28 63L72 88L113 89L160 76V128H0Z" opacity=".57"/>
		<path d="M0 95L14 89L24 94L41 81L54 89V99L70 106L92 99V89L100 82L111 89V96L122 91V83L133 76L146 84V90L160 84V128H0Z"/>
		<path d="M40 89h4v5h-4ZM99 90h3v4h-3ZM131 85h4v4h-4Z" fill="#FFE3A0"/>
		<path d="M15 38h2v2h-2ZM74 12h2v2h-2ZM44 50h2v2h-2ZM134 12h2v2h-2Z" fill="#fff"/>
	`)},
	{ui.Hex("#6A82AC"), jacketScene(`
		<circle cx="59" cy="42" r="23" fill="#FFFAE3"/>
		<path d="M0 57L20 42L47 50L82 39L117 59L138 47L160 51V128H0Z" opacity=".35"/>
		<path d="M0 76Q51 56 93 66T160 62V128H0Z" opacity=".65"/>
		<path d="M0 88H160V128H0Z"/>
		<path d="M10 80H148V73Q148 66 138 66H10Z" fill="#FFFCF2"/>
		<path d="M17 70h10v5H17ZM31 70h10v5H31ZM45 70h10v5H45ZM59 70h10v5H59ZM73 70h10v5H73ZM87 70h10v5H87ZM101 70h10v5H101ZM115 70h10v5H115ZM133 70h8l4 5h-12ZM10 78h137v2H10Z"/>
		<path d="M15 88V28M5 33H25M126 88V19M115 24H137M0 32Q53 55 126 24L160 20" fill="none" stroke="currentColor" stroke-width="2"/>
		<path d="M0 102Q52 94 102 106T160 100V128H0Z" fill="#D9EEFF" opacity=".35"/>
		<path d="M23 15h2v2h-2ZM44 44h3v3h-3ZM75 15h3v3h-3ZM100 26h3v3h-3ZM148 46h3v3h-3ZM90 85h2v2h-2ZM26 96h3v3h-3Z" fill="#fff"/>
	`)},
	{ui.Hex("#298F85"), jacketScene(`
		<circle cx="46" cy="46" r="23" fill="#FFFADB"/>
		<path d="M0 55L25 63L46 58L75 70L100 56L138 71L160 48V128H0Z" opacity=".3"/>
		<path d="M0 68Q60 95 97 82T160 71V128H0Z" opacity=".56"/>
		<path d="M0 91Q45 75 82 100T160 86V128H0Z"/>
		<path d="M0 6Q90 26 160 8M108 15V37" stroke="currentColor" stroke-width="2.5" fill="none"/>
		<path d="M84 60C86 28 128 28 132 60Q108 66 84 60Z" fill="#E9FFF8"/>
		<path d="M94 51Q96 44 102 43" fill="none" stroke="#fff" stroke-width="5" stroke-linecap="round"/>
		<circle cx="109" cy="60" r="5"/>
		<path d="M109 60V75" stroke="currentColor" stroke-width="1.5"/>
		<path d="M105 72Q103 82 91 88L103 94Q111 86 113 73Z" fill="#FFD29F"/>
		<path d="M30 10Q23 19 41 25Q42 18 30 10ZM65 15Q64 25 54 28Q54 20 65 15ZM160 7Q148 8 142 28Q162 22 160 7Z"/>
	`)},
	{ui.Hex("#397AB8"), jacketScene(`
		<circle cx="110" cy="42" r="23" fill="#FFF7D6"/>
		<path d="M0 59L23 45L49 55L75 47L114 62L160 40V80H0Z" opacity=".32"/>
		<path d="M0 70H160V128H0Z" opacity=".62"/>
		<path d="M0 92Q46 84 94 99T160 99V128H0Z"/>
		<path d="M8 16Q25 12 35 13L69 15Q29 19 8 16ZM61 27L86 24L107 26Z" fill="#fff" opacity=".68"/>
		<path d="M55 29L32 75H55ZM59 44L73 75H59ZM27 79H79L72 85H37Z" fill="#fff"/>
		<path d="M85 74h49M100 78h24M93 84h17M21 91h51M52 96h33" stroke="#fff" opacity=".78"/>
	`)},
	{ui.Hex("#476099"), jacketScene(`
		<circle cx="36" cy="38" r="20" fill="#FFF8CB"/>
		<path d="M0 66Q28 52 59 64T117 54L160 57V128H0Z" opacity=".4"/>
		<path d="M0 71H160V128H0Z" opacity=".76"/>
		<path d="M0 106Q54 112 86 91T160 71V128H0Z"/>
		<path d="M98 81L104 37H118L124 79Z" fill="#fff"/>
		<path d="M101 41H121V38H101ZM105 35V26H117V35ZM101 26L111 16L121 26ZM102 55L120 49L121 57L101 63Z"/>
		<path d="M108 28h6v6h-6ZM108 81V70Q111 67 114 70V81Z" fill="#FFE491"/>
		<path d="M108 31L18 57L16 32Z" fill="#FFF9D6" opacity=".32"/>
		<path d="M19 79H45M30 84H60M11 92H37M46 96H52" fill="none" stroke="#fff" opacity=".8"/>
		<path d="M80 9l2 5 5 2-5 2-2 5-2-5-5-2 5-2ZM145 27l1 3 3 1-3 1-1 3-1-3-3-1 3-1Z" fill="#FFF9DF"/>
	`)},
}

func bookCover(c *ui.Context, title string, w float32) {
	var n uint32
	for _, r := range title {
		n = n*31 + uint32(r)
	}
	j := jackets[n%uint32(len(jackets))]
	p := palette(c)
	sky := jackets[(n>>8)%uint32(len(jackets))].tint
	top, base := p.face.Mix(sky, .12), p.face.Mix(j.tint, .5)
	ink, tint := p.ink.Mix(j.tint, .26), j.tint
	if c.Theme().Dark {
		top, base = p.ice.Mix(sky, .26), p.face.Mix(j.tint, .82)
		ink, tint = p.ink, p.paper.Mix(j.tint, .34)
	}
	place(ui.Box(c)).Gradient(top, base, 165)
	ui.Image(c, j.art).TextColor(tint).Size(w, w*.8).Absolute().Bottom(0)
	if w > 90 {
		ui.Box(c).Absolute().Top(38).Left(10).Width(w - 20).Height(w*.75 - 38).Center().Children(func() {
			ui.Text(c, title).FontSize(min(21, w*.111)).FontWeight(650).LineHeight(1.22).TextColor(ink).
				MaxWidth(w - 20).MaxLines(3).TextAlign(ui.Center)
		})
	}
}
