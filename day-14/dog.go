package main

// dog.go — Médor in pixel art: 18×10 pixels, drawn with half blocks (5 rows).
// b brown, d dark brown, w white, k black, p pink tongue, c red collar, . transparent.

var poses = map[string][10]string{
	"walkA": {
		"..............dd..",
		".............dbbbb",
		".............bkbbb",
		"d............bbbbk",
		".d...........cwww.",
		"..bbbbbbbbbbbcbb..",
		"..bbbbbbbbbbbbbb..",
		"..bbbwwwwwwwbbb...",
		"..b..b.....b..b...",
		"..k..k.....k..k...",
	},
	"walkB": {
		"..............dd..",
		".............dbbbb",
		"d............bkbbb",
		".d...........bbbbk",
		"..d..........cwww.",
		"..bbbbbbbbbbbcbb..",
		"..bbbbbbbbbbbbbb..",
		"..bbbwwwwwwwbbb...",
		"...bb.......bb....",
		"...kk.......kk....",
	},
	"sitA": {
		"..............dd..",
		".............dbbbb",
		".............bkbbb",
		".............bbbbk",
		".............cwwwp",
		"..........bbbcbb..",
		"........bbbbbbbb..",
		"......bbbbbbwwbb..",
		"d.bbbbbbbbb.bb....",
		".dkkkk......kk....",
	},
	"sitB": {
		"..............dd..",
		".............dbbbb",
		".............bkbbb",
		".............bbbbk",
		".............cwwwp",
		"..........bbbcbb..",
		"d.......bbbbbbbb..",
		".d....bbbbbbwwbb..",
		"..bbbbbbbbb.bb....",
		"..kkkk......kk....",
	},
	"sniff": {
		"..................",
		"..................",
		"d.................",
		".d................",
		"..bbbbbbbbbbbdd...",
		"..bbbbbbbbbbcbbbb.",
		"..bbbwwwwwwwcbkbb.",
		"..b..b.....b.bbbbk",
		"..b..b.....b..www.",
		"..k..k.....k......",
	},
	"squat": {
		"..............dd..",
		"d............dbbbb",
		".d...........bkbbb",
		"..d..........bbbbk",
		"...b.........cwww.",
		"...bbbbbbbbbbcbb..",
		"...bbbbbbbbbbbbb..",
		"..bbbbwwwwwwbbb...",
		".bbb........b.b...",
		".kkk........k.k...",
	},
}

const dogW = 18

var dogPalette = map[byte][3]int{
	'b': {165, 105, 50}, 'd': {95, 58, 28}, 'w': {245, 235, 220},
	'k': {25, 20, 20}, 'p': {240, 120, 150}, 'c': {210, 30, 45},
}

// poseFor picks the picture for a state; frame animates walking and wagging.
func poseFor(state, frame int) [10]string {
	switch state {
	case sitting, chewing:
		if frame%4 < 2 {
			return poses["sitB"]
		}
		return poses["sitA"]
	case sniffing:
		return poses["sniff"]
	case squatting:
		return poses["squat"]
	}
	if frame%4 < 2 {
		return poses["walkB"]
	}
	return poses["walkA"]
}

// drawDog draws Médor with his paws on row ground, facing right when dir > 0.
func drawDog(c *Canvas, x, ground, state, frame int, dir float64) {
	p := poseFor(state, frame)
	top := ground - 4
	for r := 0; r < 5; r++ {
		for i := 0; i < dogW; i++ {
			src := i
			if dir < 0 {
				src = dogW - 1 - i // facing left: mirror the picture
			}
			hi, lo := p[2*r][src], p[2*r+1][src]
			ch, okH := dogPalette[hi]
			cl, okL := dogPalette[lo]
			switch {
			case okH && okL:
				c.SetBG(x+i, top+r, '▀', RGB(ch[0], ch[1], ch[2]), BgRGB(cl[0], cl[1], cl[2]))
			case okH:
				c.Set(x+i, top+r, '▀', RGB(ch[0], ch[1], ch[2]))
			case okL:
				c.Set(x+i, top+r, '▄', RGB(cl[0], cl[1], cl[2]))
			}
		}
	}
}

// drawScenery: a tree and a lamppost, for the dog.
func drawScenery(c *Canvas, W, ground int) {
	if W < 40 {
		return
	}
	tx := W * 3 / 4
	c.Sprite(tx, ground-4, " ▄██▄\n▐████▌\n ▀██▀", RGB(50, 140, 60))
	c.Text(tx+2, ground-1, "▐▌", RGB(110, 70, 35))
	c.Text(tx+2, ground, "▐▌", RGB(110, 70, 35))
	lx := W / 4
	c.Text(lx, ground-4, "╭─●", RGB(70, 70, 80))
	for y := ground - 3; y <= ground; y++ {
		c.Text(lx, y, "│", RGB(70, 70, 80))
	}
	c.Set(lx+2, ground-4, '●', Bold(RGB(255, 230, 150)))
}
