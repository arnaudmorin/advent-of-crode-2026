package main

// ui.go — the board, the mouse and the side panel.

import (
	"fmt"
	"math/rand"
	"os"
	"strings"
	"time"
)

var glyph = map[byte]rune{'k': '♚', 'q': '♛', 'r': '♜', 'b': '♝', 'n': '♞', 'p': '♟'}

type rgb struct{ r, g, b int }

func (c rgb) bg() string { return BgRGB(c.r, c.g, c.b) }
func (c rgb) mix(o rgb, t float64) rgb {
	return rgb{c.r + int(float64(o.r-c.r)*t), c.g + int(float64(o.g-c.g)*t), c.b + int(float64(o.b-c.b)*t)}
}

type rect struct{ x, y, w, h int }

func (r rect) has(x, y int) bool { return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h }

func ui(s store, color string) {
	t, err := OpenTerm(true)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer t.Close()
	var deadline <-chan time.Time
	if d, err := time.ParseDuration(maxDuration); err == nil && d > 0 {
		deadline = time.After(d)
	}

	st := s.load()
	seen := s.modTime()
	if color != "hotseat" {
		s.here(color)
	}
	sel, cursor := -1, 12 // e2
	if color == "black" {
		cursor = 52 // e7
	}
	promo := [2]int{-1, -1} // a pawn waiting for its promotion
	var promoRects map[byte]rect
	msg, msgUntil := "", time.Time{}
	say := func(m string) { msg, msgUntil = m, time.Now().Add(3*time.Second) }
	tick := time.NewTicker(150 * time.Millisecond)
	presence := time.NewTicker(2 * time.Second)
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	type flake struct{ x, y, v float64 }
	var flakes []flake
	for i := 0; i < 60; i++ {
		flakes = append(flakes, flake{rng.Float64() * 200, rng.Float64() * 60, 0.05 + rng.Float64()*0.15})
	}

	mover := func(p Pos) string { // who plays from this screen
		if color == "hotseat" {
			return map[bool]string{true: "white", false: "black"}[p.White]
		}
		return color
	}
	move := func(m Move) {
		var why string
		st = s.update(func(x *State) bool {
			p, _ := ParseFEN(x.FEN)
			why = play(x, mover(p), m)
			return why == ""
		})
		seen = s.modTime()
		sel, promo = -1, [2]int{-1, -1}
		if why != "" {
			say("✗ " + why)
		}
	}

	for {
		p, _ := ParseFEN(st.FEN)
		legal := p.Legal()
		myTurn := st.Result == "" && mover(p) == map[bool]string{true: "white", false: "black"}[p.White]

		// layout: squares as big as the terminal allows (pixel-art pieces from 100×36),
		// a candy-cane frame around the board, the panel on the right
		sw, sh := 8, 4
		if t.H < 8*4+4 || t.W < 8*8+36 {
			sw, sh = 6, 3
		}
		if t.H < 8*3+4 || t.W < 8*6+36 {
			sw, sh = 4, 2
		}
		if t.H < 8*2+4 || t.W < 8*4+30 {
			sw, sh = 3, 1
		}
		ox, oy := 4, 2
		flip := color == "black"
		toScreen := func(s int) (int, int) {
			f, r := s%8, s/8
			if flip {
				return ox + (7-f)*sw, oy + r*sh
			}
			return ox + f*sw, oy + (7-r)*sh
		}
		fromScreen := func(x, y int) int {
			if x < ox || y < oy || x >= ox+8*sw || y >= oy+8*sh {
				return -1
			}
			f, r := (x-ox)/sw, (y-oy)/sh
			if flip {
				return sq(7-f, r)
			}
			return sq(f, 7-r)
		}
		targets := map[int]bool{}
		if sel >= 0 {
			for _, m := range legal {
				if m.From == sel {
					targets[m.To] = true
				}
			}
		}

		// what happens when a square is chosen (click, or Enter on the cursor)
		choose := func(s int) {
			if promo[0] >= 0 {
				return
			}
			if sel >= 0 && targets[s] {
				if lower(p.B[sel]) == 'p' && (s/8 == 7 || s/8 == 0) {
					promo = [2]int{sel, s} // which piece? the panel asks
					return
				}
				move(Move{From: sel, To: s})
				return
			}
			if p.own(p.B[s]) && myTurn {
				sel = s
				return
			}
			if p.B[s] != '.' && !myTurn && st.Result == "" && color != "hotseat" {
				say("wait for your turn")
			}
			sel = -1
		}
		restart := func() {
			st = s.update(func(x *State) bool {
				if color == "hotseat" || x.Restart[other(color)] { // both asked: a new game
					*x = newState()
					return true
				}
				x.Restart[color] = !x.Restart[color]
				return true
			})
			seen = s.modTime()
			sel, promo = -1, [2]int{-1, -1}
			if st.Restart[color] {
				say("you want a new game: " + other(color) + " has to press r too")
			} else if len(st.Moves) == 0 {
				say("♞ a new game!")
			}
		}

		select {
		case k := <-t.Keys:
			switch {
			case k.Kind == KeyCtrlC || k.R == 'q' || k.Kind == KeyEsc && promo[0] < 0:
				return
			case k.Kind == KeyEsc:
				promo = [2]int{-1, -1}
			case promo[0] >= 0 && strings.ContainsRune("qrbn", k.R):
				move(Move{From: promo[0], To: promo[1], Promo: byte(k.R)})
			case promo[0] >= 0 && k.Kind == KeyEnter:
				move(Move{From: promo[0], To: promo[1], Promo: 'q'})
			case k.R == 'r':
				restart()
			case k.Kind == KeyMouse:
				if promo[0] >= 0 {
					for pc, r := range promoRects {
						if r.has(k.X, k.Y) {
							move(Move{From: promo[0], To: promo[1], Promo: pc})
						}
					}
					continue
				}
				if s := fromScreen(k.X, k.Y); s >= 0 {
					cursor = s
					choose(s)
				}
			case k.Kind == KeyEnter || k.R == ' ':
				choose(cursor)
			case k.Kind == KeyUp, k.Kind == KeyDown, k.Kind == KeyLeft, k.Kind == KeyRight:
				d := map[int][2]int{KeyUp: {0, 1}, KeyDown: {0, -1}, KeyLeft: {-1, 0}, KeyRight: {1, 0}}[k.Kind]
				df, dr := d[0], d[1]
				if flip {
					df, dr = -df, -dr
				}
				if onBoard(cursor%8+df, cursor/8+dr) {
					cursor = sq(cursor%8+df, cursor/8+dr)
				}
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case <-presence.C:
			if color != "hotseat" {
				s.here(color)
			}
		case <-deadline:
			return
		case <-tick.C:
		}
		if mt := s.modTime(); mt != seen { // the other player moved
			seen = mt
			before := st.FEN
			st = s.load()
			if st.FEN != before {
				sel, promo = -1, [2]int{-1, -1}
			}
		}

		// ---- drawing
		c := NewCanvas(t.W, t.H)
		c.Fill(BgRGB(16, 22, 34)) // a winter night
		for i := range flakes {   // and its snow
			f := &flakes[i]
			f.y += f.v
			if f.y >= float64(t.H) {
				f.y, f.x = 0, rng.Float64()*float64(t.W)
			}
			c.Set(int(f.x), int(f.y), '·', RGB(190, 200, 225))
		}
		// the candy-cane frame
		for x := ox - 2; x < ox+8*sw+2; x++ {
			for _, y := range []int{oy - 1, oy + 8*sh} {
				col := rgb{214, 40, 48}
				if ((x-ox)/2)%2 == 0 {
					col = rgb{248, 244, 236}
				}
				c.SetBG(x, y, ' ', "", col.bg())
			}
		}
		for y := oy - 1; y <= oy+8*sh; y++ {
			for _, x := range []int{ox - 2, ox - 1, ox + 8*sw, ox + 8*sw + 1} {
				col := rgb{214, 40, 48}
				if (y-oy)%2 == 0 {
					col = rgb{248, 244, 236}
				}
				c.SetBG(x, y, ' ', "", col.bg())
			}
		}
		checked := -1
		if p.InCheck() {
			checked = p.king(p.White)
		}
		for s := 0; s < 64; s++ {
			x, y := toScreen(s)
			bg := lightSq
			if (s%8+s/8)%2 == 0 {
				bg = darkSq
			}
			switch {
			case s == checked:
				bg = checkSq
			case s == sel:
				bg = selSq
			case s == st.Last[0] || s == st.Last[1]:
				bg = bg.mix(lastMv, 0.55)
			}
			if s == cursor {
				bg = bg.mix(cursorC, 0.35)
			}
			for dy := 0; dy < sh; dy++ {
				for dx := 0; dx < sw; dx++ {
					c.SetBG(x+dx, y+dy, ' ', "", bg.bg())
				}
			}
			if pc := p.B[s]; pc != '.' {
				drawPiece(c, x, y, sw, sh, pc, bg)
				if targets[s] { // a capture: red corners
					c.SetBG(x, y, '◤', RGB(200, 30, 40), bg.bg())
					c.SetBG(x+sw-1, y+sh-1, '◢', RGB(200, 30, 40), bg.bg())
				}
			} else if targets[s] {
				dot := bg.mix(rgb{40, 60, 40}, 0.45)
				c.SetBG(x+sw/2-1+sw%2, y+sh/2, '●', dot.fg(), bg.bg())
			}
		}
		for i := 0; i < 8; i++ { // coordinates, on the frame's outside
			f, r := i, 7-i
			if flip {
				f, r = 7-i, i
			}
			c.Set(ox+i*sw+sw/2, oy+8*sh+1, rune('a'+f), RGB(200, 210, 230))
			c.Set(ox-3, oy+i*sh+sh/2, rune('1'+r), RGB(200, 210, 230))
		}

		// ---- the panel
		px, py := ox+8*sw+4, 1
		line := func(s, fg string) {
			if px < t.W {
				c.Text(px, py, s, fg)
			}
			py++
		}
		line("♞ ssh-chess · joyeux échecs ✨", Bold(RGB(240, 210, 110)))
		switch color {
		case "hotseat":
			line("hot seat: both colors here", RGB(180, 180, 180))
		default:
			line(fmt.Sprintf("you play %s %s", strings.ToUpper(color), map[string]string{"white": "♔", "black": "♚"}[color]), White)
			them := other(color)
			if s.online(them) {
				line("● "+them+" is here", Green)
			} else {
				line("○ "+them+" is away (ssh "+them+"@…)", RGB(150, 150, 150))
			}
		}
		py++
		turn := map[bool]string{true: "white", false: "black"}[p.White]
		switch {
		case st.Result != "":
			winner := map[string]string{"1-0": "white wins! 🎉", "0-1": "black wins! 🎉", "½-½": "draw 🤝"}[st.Result]
			line(fmt.Sprintf("%s — %s, %s", st.Result, st.Reason, winner), Bold(Yellow))
			line("r: new game", RGB(180, 180, 180))
		case myTurn:
			line(fmt.Sprintf("%s to play: your turn", turn), Bold(Green))
		default:
			line(fmt.Sprintf("%s to play…", turn), RGB(200, 200, 200))
		}
		if checked >= 0 && st.Result == "" {
			line("CHECK!", Bold(Red))
		}
		for _, who := range []string{"white", "black"} {
			if st.Restart[who] {
				if who == color {
					line("you asked for a new game", Orange)
				} else {
					line(who+" wants a new game: press r", Bold(Orange))
				}
			}
		}
		if promo[0] >= 0 {
			py++
			line("promote to:", Bold(White))
			promoRects = map[byte]rect{}
			x := px
			for _, pc := range []byte("qrbn") {
				label := fmt.Sprintf("%c %c ", glyph[pc], pc-32)
				c.Text(x, py, label, Bold(Yellow))
				promoRects[pc] = rect{x, py, 4, 1}
				x += 5
			}
			py++
			line("click, or q r b n (Enter: queen)", RGB(150, 150, 150))
		}
		py++
		// captured pieces
		counts := map[byte]int{}
		for _, pc := range p.B {
			counts[pc]++
		}
		start := map[byte]int{'p': 8, 'n': 2, 'b': 2, 'r': 2, 'q': 1}
		var capW, capB []rune
		for _, pc := range []byte("qrbnp") {
			for i := counts[pc-32]; i < start[pc]; i++ {
				capW = append(capW, glyph[pc])
			}
			for i := counts[pc]; i < start[pc]; i++ {
				capB = append(capB, glyph[pc])
			}
		}
		if len(capW)+len(capB) > 0 {
			line("taken from white: "+string(capW), RGB(230, 230, 230))
			line("taken from black: "+string(capB), RGB(150, 150, 150))
			py++
		}
		// the moves
		rows := max(1, t.H-py-4)
		var pairs []string
		for i := 0; i < len(st.Moves); i += 2 {
			s := fmt.Sprintf("%3d. %-8s", i/2+1, st.Moves[i])
			if i+1 < len(st.Moves) {
				s += st.Moves[i+1]
			}
			pairs = append(pairs, s)
		}
		for _, l := range pairs[max(0, len(pairs)-rows):] {
			line(l, RGB(200, 195, 185))
		}
		if time.Now().Before(msgUntil) {
			c.Text(px, t.H-3, msg, Bold(Orange))
		}
		c.Text(px, t.H-2, "click a piece, then a square · arrows + Enter", RGB(130, 130, 130))
		c.Text(px, t.H-1, "r: new game (both players) · q: quit", RGB(130, 130, 130))
		c.Render(t.Out)
	}
}

func other(color string) string {
	if color == "white" {
		return "black"
	}
	return "white"
}
