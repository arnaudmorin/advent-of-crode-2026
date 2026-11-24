package main

// calendar.go — the advent calendar: a winter night, a title in lights, and 24 gifts.
// Click a gift (or arrows + Enter) to open its door.

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"strings"
	"time"
)

type col struct{ r, g, b float64 }

func (a col) mix(b col, t float64) col {
	t = math.Max(0, math.Min(1, t))
	return col{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}
func (a col) fg() string { return RGB(int(a.r), int(a.g), int(a.b)) }
func (a col) bg() string { return BgRGB(int(a.r), int(a.g), int(a.b)) }

// the wrapping papers
var papers = []col{
	{176, 32, 42}, {28, 104, 64}, {32, 64, 132}, {124, 30, 84}, {184, 120, 30}, {18, 110, 116},
}

var (
	gold   = col{236, 192, 84}
	cream  = col{248, 240, 222}
	ink    = col{44, 34, 30}
	nightT = col{6, 10, 30}
	nightB = col{36, 22, 62}
)

type tile struct{ x, y, w, h int }

func (r tile) has(x, y int) bool { return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h }

// bigText draws s with the 5×7 font in half blocks (4 rows), a gold shimmer sweeping across.
func bigText(c *Canvas, x, y int, s string, frame int) int {
	runes := []rune(fold.Replace(strings.ToUpper(s)))
	w := len(runes)*6 - 1
	for i, ch := range runes {
		g, ok := font[ch]
		if !ok {
			continue
		}
		for gx := 0; gx < 5; gx++ {
			px := x + i*6 + gx
			shimmer := math.Max(0, 1-math.Abs(float64(px-(frame*2)%(w+40)+20))/6)
			for row := 0; row < 4; row++ {
				on := func(gy int) bool { return gy < 7 && g[gy][gx] == '#' }
				top, bot := on(2*row), on(2*row+1)
				if !top && !bot {
					continue
				}
				c1 := gold.mix(col{255, 140, 40}, float64(row)/4).mix(col{255, 255, 230}, shimmer)
				cell := c.Get(px, y+row)
				switch {
				case top && bot:
					c.SetBG(px, y+row, '█', c1.fg(), cell.BG)
				case top:
					c.SetBG(px, y+row, '▀', c1.fg(), cell.BG)
				default:
					c.SetBG(px, y+row, '▄', c1.fg(), cell.BG)
				}
			}
		}
	}
	return w
}

// drawGift: a closed door, a gift box with its paper, ribbon, bow and number tag.
func drawGift(c *Canvas, r tile, day int, paper col, frame int, today, locked bool) {
	ribbon, bow := gold, "🎀"
	if locked { // not yet: dimmed, and a padlock instead of the bow
		paper = paper.mix(col{24, 24, 44}, 0.6)
		ribbon, bow = gold.mix(col{24, 24, 44}, 0.5), "🔒"
	}
	light := paper.mix(col{255, 255, 255}, 0.18)
	for y := 0; y < r.h; y++ {
		for x := 0; x < r.w; x++ {
			ch, fg := ' ', ""
			if (x+2*y+day)%4 == 0 && y%2 == 1 { // the paper's little pattern
				ch, fg = '✦', light.fg()
			}
			shade := paper.mix(col{0, 0, 0}, float64(y)/float64(r.h)*0.25)
			c.SetBG(r.x+x, r.y+y, ch, fg, shade.bg())
		}
	}
	cx, cy := r.x+r.w/2, r.y+r.h/2
	for y := 0; y < r.h; y++ { // the ribbon
		c.SetBG(cx-1, r.y+y, '▐', ribbon.fg(), c.Get(cx-1, r.y+y).BG)
		c.SetBG(cx, r.y+y, '▌', ribbon.fg(), c.Get(cx, r.y+y).BG)
	}
	for x := 0; x < r.w; x++ {
		c.SetBG(r.x+x, cy, '━', ribbon.fg(), c.Get(r.x+x, cy).BG)
	}
	c.Text(cx-1, r.y, bow, "")
	tag := fmt.Sprintf(" %d ", day)
	tx := cx - len(tag)/2
	for i, ch := range tag {
		c.SetBG(tx+i, cy, ch, Bold(ink.fg()), ribbon.bg())
	}
	if today && frame%8 < 4 { // today's gift sparkles
		for _, p := range [][2]int{{-1, 0}, {r.w, r.h - 1}, {r.w, 0}, {-1, r.h - 1}} {
			c.Set(r.x+p[0], r.y+p[1], '✦', Bold(RGB(255, 236, 150)))
		}
	}
}

// drawCard: an opened door, the app inside.
func drawCard(c *Canvas, r tile, a app, local bool) {
	for y := 0; y < r.h; y++ {
		for x := 0; x < r.w; x++ {
			c.SetBG(r.x+x, r.y+y, ' ', "", cream.mix(col{220, 206, 180}, float64(y)/float64(r.h)*0.6).bg())
		}
	}
	c.Text(r.x+1, r.y, fmt.Sprint(a.day), Bold(RGB(176, 32, 42)))
	iy := r.y + max(1, r.h/2-1)
	if r.h < 3 { // a small card: the icon next to the number, the name below
		iy = r.y
	}
	c.Text(r.x+r.w/2-1, iy, a.icon, "")
	name := a.name
	if StrWidth(name) > r.w-2 {
		name = string([]rune(name)[:r.w-3]) + "…"
	}
	nc := ink
	if local {
		nc = col{130, 120, 110}
	}
	c.Text(r.x+(r.w-StrWidth(name))/2, r.y+r.h-1-btoi(r.h >= 5), name, nc.fg())
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// frame draws a rounded frame just outside a tile.
func frame(c *Canvas, r tile, fg string) {
	for x := r.x; x < r.x+r.w; x++ {
		c.Set(x, r.y-1, '─', fg)
		c.Set(x, r.y+r.h, '─', fg)
	}
	for y := r.y; y < r.y+r.h; y++ {
		c.Set(r.x-1, y, '│', fg)
		c.Set(r.x+r.w, y, '│', fg)
	}
	c.Set(r.x-1, r.y-1, '╭', fg)
	c.Set(r.x+r.w, r.y-1, '╮', fg)
	c.Set(r.x-1, r.y+r.h, '╰', fg)
	c.Set(r.x+r.w, r.y+r.h, '╯', fg)
}

func calendar(today time.Time, opened func(int) bool, paris *time.Location, host string) {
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

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	order := rand.New(rand.NewSource(2026)).Perm(24) // shuffled, like a real advent calendar
	sel := 0
	for i, o := range order {
		if apps[o].day == min(24, max(1, today.Day())) && today.Month() == time.December {
			sel = i
		}
	}
	msg, msgUntil := "", time.Time{}
	say := func(m string) { msg, msgUntil = m, time.Now().Add(4*time.Second) }
	opening, shaking := -1, -1
	var openStart, shakeStart time.Time
	type flake struct{ x, y, v float64 }
	var snow []flake
	var tiles []tile
	tick := time.NewTicker(60 * time.Millisecond)
	frameN := 0
	isToday := func(day int) bool { return today.Month() == time.December && today.Day() == day }
	unwrapped := map[int]bool{} // the gifts opened in this session: wrapped until clicked
	card := -1                  // the door whose card is shown, full screen
	var buttons []button

	open := func(i int) {
		a := apps[order[i]]
		sel = i
		switch {
		case !opened(a.day):
			days := int(math.Ceil(time.Date(2026, 12, a.day, 0, 0, 0, 0, paris).Sub(today).Hours() / 24))
			say(fmt.Sprintf("🔒 Patience ! This gift opens on December %d, in %d day(s). No peeking.", a.day, days))
			shaking, shakeStart = i, time.Now()
		case unwrapped[a.day]:
			card = i // already unwrapped: straight to its card
		default:
			unwrapped[a.day] = true // the paper tears, then the card
			opening, openStart = i, time.Now()
		}
	}

	for {
		cols := 6
		if t.W < 6*12+8 {
			cols = 4
		}
		rows := 24 / cols
		launch := func(i int) {
			a := apps[order[i]]
			if a.args == nil || sshOnly {
				return
			}
			if bin := findBin(a.name); bin != "" {
				run(t, a, bin)
			} else {
				say(fmt.Sprintf("%s %s is not installed on this server (build day-%02d).", a.icon, a.name, a.day))
			}
		}
		select {
		case k := <-t.Keys:
			if card >= 0 { // the card of a day is open
				switch {
				case k.Kind == KeyCtrlC:
					return
				case k.Kind == KeyEsc || k.R == 'q' || k.Kind == KeyBackspace:
					card = -1
				case k.Kind == KeyEnter || k.R == ' ' || k.R == 'l':
					if sshOnly {
						card = -1
					} else {
						launch(card)
					}
				case k.Kind == KeyMouse:
					hit := false
					for _, b := range buttons {
						if b.r.has(k.X, k.Y) {
							hit = true
							if b.action == "launch" {
								launch(card)
							} else {
								card = -1
							}
						}
					}
					cw, ch := min(t.W-4, 96), min(t.H-2, 24)
					if !hit && !(tile{(t.W - cw) / 2, (t.H - ch) / 2, cw, ch}).has(k.X, k.Y) {
						card = -1 // a click outside the card closes it
					}
				}
				continue
			}
			switch {
			case k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q':
				return
			case k.Kind == KeyRight || k.R == 'l':
				sel = (sel + 1) % 24
			case k.Kind == KeyLeft || k.R == 'h':
				sel = (sel + 23) % 24
			case k.Kind == KeyDown || k.R == 'j':
				sel = (sel + cols) % 24
			case k.Kind == KeyUp || k.R == 'k':
				sel = (sel - cols + 24) % 24
			case k.Kind == KeyEnter || k.R == ' ':
				open(sel)
			case k.Kind == KeyMouse:
				for i, r := range tiles {
					if r.has(k.X, k.Y) {
						open(i)
					}
				}
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case <-deadline:
			return
		case <-tick.C:
		}
		frameN++
		W, H := t.W, t.H

		// the door opens… then its card
		if opening >= 0 && time.Since(openStart) > 750*time.Millisecond {
			card, opening = opening, -1
		}

		c := NewCanvas(W, H)
		// ---- the night: a sky gradient, stars, snow, hills and pines
		for y := 0; y < H; y++ {
			sky := nightT.mix(nightB, float64(y)/float64(H)).bg()
			for x := 0; x < W; x++ {
				c.SetBG(x, y, ' ', "", sky)
			}
		}
		stars := rand.New(rand.NewSource(7))
		for i := 0; i < W*H/60; i++ {
			x, y := stars.Intn(W), stars.Intn(max(1, H*2/3))
			ch, cl := '·', col{150, 160, 200}
			if (i+frameN/6)%13 == 0 {
				ch, cl = '✦', col{255, 245, 200}
			}
			c.Set(x, y, ch, cl.fg())
		}
		ground := func(x int) int { // the snowy hills
			return H - 2 - int(1.5+1.5*math.Sin(float64(x)/9)+math.Sin(float64(x)/4+1))
		}
		for x := 0; x < W; x++ {
			for y := ground(x); y < H; y++ {
				c.SetBG(x, y, ' ', "", col{222, 230, 245}.mix(col{160, 176, 210}, float64(y-ground(x))/4).bg())
			}
			c.SetBG(x, ground(x)-1, '▄', col{222, 230, 245}.fg(), c.Get(x, ground(x)-1).BG)
		}
		pines := rand.New(rand.NewSource(3))
		for i := 0; i < W/12; i++ {
			x := pines.Intn(W)
			gy := ground(x) - 1
			for l, w := range []int{0, 1, 1, 2, 2} {
				for dx := -w; dx <= w; dx++ {
					ch := '▲'
					if l == 0 {
						ch = '▴'
					}
					c.Set(x+dx, gy-4+l, ch, RGB(30, 90, 60))
				}
			}
		}
		for len(snow) < W/2 {
			snow = append(snow, flake{rng.Float64() * float64(W), rng.Float64() * float64(H), 0.06 + rng.Float64()*0.3})
		}
		for i := range snow {
			f := &snow[i]
			f.y += f.v
			f.x += math.Sin(f.y/4+f.v*20) * 0.15
			if f.y >= float64(H) {
				f.y, f.x = 0, rng.Float64()*float64(W)
			}
			ch := '·'
			switch {
			case f.v > 0.28:
				ch = '❄'
			case f.v > 0.17:
				ch = '•'
			}
			if ch == '❄' && int(f.x)+1 >= W {
				ch = '•'
			}
			c.Set(int(f.x), int(f.y), ch, col{230, 236, 255}.fg())
		}

		// ---- the title, in lights
		top := 1
		big := W >= 92 && H >= 34
		if big {
			w := 15*6 - 1
			bigText(c, (W-w)/2, top, "Advent of Crode", frameN)
			top += 5
		} else {
			title := "🎄  A D V E N T   O F   C R O D E  🎄"
			c.Text(max(0, (W-StrWidth(title))/2), top, title, Bold(gold.fg()))
			top += 2
		}
		sub := fmt.Sprintf("2026 · %s", today.Format("Monday 2 January"))
		c.Text((W-StrWidth(sub))/2, top, sub, RGB(200, 200, 230))
		top++
		bulbs := []col{{240, 60, 60}, {250, 210, 70}, {80, 170, 255}, {90, 220, 120}, {250, 120, 220}}
		gw := min(W-6, 6*16)
		if H < 30 { // a short terminal: no garland, the gifts need the room
			gw = 0
			top--
		}
		for i := 0; i < gw; i++ { // the garland
			x := (W-gw)/2 + i
			y := top + int(math.Round(math.Sin(float64(i)/5)*0.5))
			if i%4 == 0 {
				b := bulbs[(i/4)%len(bulbs)]
				if (i/4+frameN/4)%3 == 0 {
					b = b.mix(col{30, 30, 40}, 0.6)
				}
				c.Set(x, y+1, '●', Bold(b.fg()))
			} else {
				c.Set(x, y, '‿', RGB(40, 110, 60))
			}
		}
		top += 3

		// ---- the gifts
		infoH := 5
		avail := H - top - infoH - 1
		th := max(2, min(7, (avail-(rows-1))/rows))
		tw := max(10, min(16, (W-6-(cols-1)*2)/cols))
		gx := (W - (cols*tw + (cols-1)*2)) / 2
		tiles = tiles[:0]
		for i := range order {
			tiles = append(tiles, tile{gx + (i%cols)*(tw+2), top + (i/cols)*(th+1), tw, th})
		}
		for i, o := range order {
			a := apps[o]
			r := tiles[i]
			if i == shaking && time.Since(shakeStart) < 500*time.Millisecond {
				r.x += []int{-1, 1}[frameN%2]
			}
			ready := opened(a.day) && !unwrapped[a.day]
			if isToday(a.day) && ready && frameN%16 < 2 {
				r.y-- // today's gift jumps a little
			}
			if unwrapped[a.day] {
				drawCard(c, r, a, a.args == nil)
			} else {
				drawGift(c, r, a.day, papers[(a.day*5)%len(papers)], frameN, isToday(a.day) && ready, !opened(a.day))
			}
			if i == opening { // the paper tears from the middle and slides away
				p := math.Min(1, time.Since(openStart).Seconds()/0.6)
				half := int(float64(r.w/2) * (1 - p))
				paper := papers[(a.day*5)%len(papers)]
				for y := 0; y < r.h; y++ {
					for x := 0; x < half; x++ {
						c.SetBG(r.x+x, r.y+y, ' ', "", paper.bg())
						c.SetBG(r.x+r.w-1-x, r.y+y, ' ', "", paper.bg())
					}
				}
				for k := 0; k < 6; k++ {
					sx, sy := r.x+rng.Intn(r.w+4)-2, r.y+rng.Intn(r.h+2)-1
					c.Set(sx, sy, '✦', Bold(RGB(255, 230, 140)))
				}
			}
		}
		fc := RGB(255, 255, 255)
		if frameN%10 < 5 {
			fc = gold.fg()
		}
		frame(c, tiles[sel], Bold(fc))

		// ---- the panel
		py := H - infoH
		pw := min(W-4, 6*16+10)
		px := (W - pw) / 2
		box := col{14, 16, 34}
		for y := py; y < py+3; y++ {
			for x := px; x < px+pw; x++ {
				c.SetBG(x, y, ' ', "", box.bg())
			}
		}
		frame(c, tile{px + 1, py, pw - 2, 3}, RGB(90, 100, 150))
		a := apps[order[sel]]
		var head, status, desc string
		switch {
		case !opened(a.day):
			days := int(math.Ceil(time.Date(2026, 12, a.day, 0, 0, 0, 0, paris).Sub(today).Hours() / 24))
			head = fmt.Sprintf("🎁  Day %d · a surprise", a.day)
			status = fmt.Sprintf("opens in %d day(s)", days)
			desc = "No peeking. Come back on December " + fmt.Sprint(a.day) + "."
		case !unwrapped[a.day]:
			head = fmt.Sprintf("🎁  Day %d · a gift for you", a.day)
			status = "click or Enter to open"
			desc = "Its day has come: unwrap it."
		case a.args == nil:
			head = fmt.Sprintf("%s  Day %d · %s", a.icon, a.day, a.name)
			status = "not here"
			desc = a.desc
		default:
			head = fmt.Sprintf("%s  Day %d · %s", a.icon, a.day, a.name)
			status = "click or Enter: its card"
			desc = a.desc
		}
		c.Text(px+3, py+1, head, Bold(cream.fg()))
		c.Text(px+pw-3-StrWidth(status), py+1, status, gold.fg())
		if StrWidth(desc) > pw-6 {
			desc = string([]rune(desc)[:pw-7]) + "…"
		}
		c.Text(px+3, py+2, desc, RGB(170, 175, 205))
		help := "🖱  click a gift · ←↑↓→ Enter · q quit"
		if time.Now().Before(msgUntil) {
			help = msg
		}
		if StrWidth(help) > W-2 {
			help = string([]rune(help)[:W-3]) + "…"
		}
		c.Text(max(0, (W-StrWidth(help))/2), H-1, help, Bold(RGB(250, 230, 170)))
		if card >= 0 {
			buttons = drawDayCard(c, apps[order[card]], host, frameN)
		}
		c.Render(t.Out)
	}
}
