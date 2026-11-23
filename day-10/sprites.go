package main

// sprites.go — the pieces in pixel art, 8×8 pixels drawn with half blocks (8 columns,
// 4 rows): '#' the body, '*' a festive detail; the outline is computed around them.

var sprites = map[byte][8]string{
	'k': {
		"...**...",
		"..****..",
		"...**...",
		".######.",
		"..####..",
		"..####..",
		".######.",
		"........",
	},
	'q': {
		".*.**.*.",
		".######.",
		"..####..",
		"...##...",
		"..####..",
		"..####..",
		".######.",
		"........",
	},
	'r': {
		"........",
		".#.##.#.",
		".######.",
		"..####..",
		"..####..",
		"..####..",
		".######.",
		"........",
	},
	'b': {
		"...**...",
		"..####..",
		"..##.#..",
		"..####..",
		"...##...",
		"..####..",
		".######.",
		"........",
	},
	'n': {
		"...##...",
		"..####..",
		".##*##..",
		"######..",
		"...###..",
		"..####..",
		".######.",
		"........",
	},
	'p': {
		"........",
		"...##...",
		"..####..",
		"...##...",
		"..####..",
		"..####..",
		".######.",
		"........",
	},
}

// the Christmas palette
var (
	lightSq   = rgb{238, 233, 219} // snow
	darkSq    = rgb{54, 104, 70}   // pine
	lastMv    = rgb{236, 196, 70}  // gold
	selSq     = rgb{120, 186, 120}
	checkSq   = rgb{214, 50, 48}
	cursorC   = rgb{90, 150, 230}
	whiteBody = rgb{252, 249, 240}
	whiteLine = rgb{70, 48, 34}
	whiteMark = rgb{205, 38, 48} // red, like a bauble
	blackBody = rgb{34, 30, 33}
	blackLine = rgb{228, 204, 146} // champagne
	blackMark = rgb{232, 184, 64}  // gold
)

// pixel returns the color of a pixel of a piece, and false where the square shows through.
func pixel(pc byte, x, y int) (rgb, bool) {
	sp := sprites[lower(pc)]
	at := func(x, y int) byte {
		if x < 0 || y < 0 || x > 7 || y > 7 {
			return '.'
		}
		return sp[y][x]
	}
	body, line, mark := whiteBody, whiteLine, whiteMark
	if isBlack(pc) {
		body, line, mark = blackBody, blackLine, blackMark
	}
	switch at(x, y) {
	case '#':
		return body, true
	case '*':
		return mark, true
	}
	for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		if at(x+d[0], y+d[1]) != '.' {
			return line, true // the outline: it shows on any square
		}
	}
	return rgb{}, false
}

// drawPiece draws a piece in its square: a sprite in the big squares (8×4), a glyph
// on a contrasting pad in the smaller ones.
func drawPiece(c *Canvas, x, y, sw, sh int, pc byte, bg rgb) {
	if sw == 8 && sh == 4 {
		for row := 0; row < 4; row++ {
			for col := 0; col < 8; col++ {
				top, okT := pixel(pc, col, 2*row)
				bot, okB := pixel(pc, col, 2*row+1)
				if !okT {
					top = bg
				}
				if !okB {
					bot = bg
				}
				if okT || okB {
					c.SetBG(x+col, y+row, '▀', RGB(top.r, top.g, top.b), bot.bg())
				}
			}
		}
		return
	}
	cx, cy := x+sw/2, y+sh/2
	fg, pad := Bold(RGB(252, 249, 240)), rgb{110, 62, 40}
	if isBlack(pc) {
		fg, pad = RGB(25, 20, 22), rgb{226, 190, 100}
	}
	if sw >= 4 {
		c.SetBG(cx-1, cy, '▐', pad.fg(), bg.bg())
		c.SetBG(cx+1, cy, '▌', pad.fg(), bg.bg())
	}
	c.SetBG(cx, cy, glyph[lower(pc)], fg, pad.bg())
}

func (c rgb) fg() string { return RGB(c.r, c.g, c.b) }
