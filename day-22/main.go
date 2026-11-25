// traineau-route: traceroute, by sleigh. Santa flies hop by hop over the roofs of the
// routers to your destination: the longer the latency, the longer the flight (a big jump
// is an ocean), and a router that doesn't answer is a snowstorm. q to quit.
package main

import (
	"flag"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand"
	"os"
	"strings"
	"time"
)

// Overridable at build time: -ldflags "-X main.maxDuration=3m"
var maxDuration = ""

var suggestions = []string{"pole-nord", "1.1.1.1", "wikipedia.org", "arnaudmorin.fr", "github.com", "8.8.8.8"}

func main() {
	mock := flag.Bool("mock", false, "fly the North Pole route, whatever the destination (offline)")
	maxHops := flag.Int("m", 30, "the most roofs to fly over")
	probes := flag.Int("q", 3, "probes per roof")
	flag.Parse()
	*maxHops = max(1, min(*maxHops, 64))
	*probes = max(1, min(*probes, 5))
	start := func(target string) *Trace {
		if *mock || target == "pole-nord" || target == "north-pole" {
			return StartNorthPole(target, *probes)
		}
		return StartTrace(target, *maxHops, *probes)
	}

	if fi, err := os.Stdout.Stat(); err == nil && fi.Mode()&os.ModeCharDevice == 0 {
		textMode(start, flag.Arg(0)) // piped: plain traceroute output
		return
	}

	t, err := OpenTerm(false)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer t.Close()
	var deadline <-chan time.Time
	if d, err := time.ParseDuration(maxDuration); err == nil && d > 0 {
		deadline = time.After(d)
	}

	s := newScene()
	if target := flag.Arg(0); target != "" {
		s.fly(start(target))
	}
	tick := time.NewTicker(33 * time.Millisecond)
	for {
		select {
		case k := <-t.Keys:
			if k.Kind == KeyCtrlC {
				return
			}
			if s.trace == nil { // the prompt
				switch k.Kind {
				case KeyEsc:
					return
				case KeyEnter:
					target := strings.TrimSpace(s.input)
					if target == "" {
						target = suggestions[s.sug]
					}
					s.fly(start(target))
				case KeyBackspace:
					if r := []rune(s.input); len(r) > 0 {
						s.input = string(r[:len(r)-1])
					}
				case KeyTab, KeyDown, KeyRight:
					s.sug = (s.sug + 1) % len(suggestions)
					s.input = ""
				case KeyUp, KeyLeft:
					s.sug = (s.sug + len(suggestions) - 1) % len(suggestions)
					s.input = ""
				case KeyRune:
					if len(s.input) < 60 && k.R > ' ' && k.R < 127 {
						s.input += string(k.R)
					}
				}
				s.err = ""
				continue
			}
			switch {
			case k.Kind == KeyEsc || k.R == 'q':
				return
			case k.R == 'n': // another delivery
				s.trace.Stop()
				s.reset()
			case k.R == 'r': // again, same address
				s.trace.Stop()
				s.fly(start(s.trace.Target))
			case k.R == '+':
				s.speed = math.Min(4, s.speed*1.5)
			case k.R == '-':
				s.speed = math.Max(0.25, s.speed/1.5)
			}
		case <-t.Resize:
			t.Refresh()
		case <-deadline:
			return
		case <-tick.C:
		}
		s.step()
		c := NewCanvas(t.W, t.H)
		s.draw(c)
		c.Render(t.Out)
	}
}

// textMode: the plain output, like traceroute, when the output is not a terminal.
func textMode(start func(string) *Trace, target string) {
	if target == "" {
		fmt.Fprintln(os.Stderr, "usage: traineau-route <destination>")
		os.Exit(2)
	}
	tr := start(target)
	printed := 0
	for {
		time.Sleep(50 * time.Millisecond)
		tr.Lock()
		if tr.Err != nil {
			fmt.Fprintln(os.Stderr, "traineau-route:", tr.Err)
			tr.Unlock()
			os.Exit(1)
		}
		if printed == 0 && tr.Dest != "" {
			fmt.Printf("traineau-route to %s (%s), %d roofs max\n", tr.Target, tr.Dest, tr.Max)
			printed = -1
		}
		hops := tr.Visible()
		for len(hops) > max(printed, 0) && hops[max(printed, 0)].Ready(tr.Probes) && (tr.Finished || len(hops[max(printed, 0)].RTTs)+hops[max(printed, 0)].Lost >= tr.Probes) {
			fmt.Println(hopLine(hops[max(printed, 0)]))
			printed = max(printed, 0) + 1
		}
		done := tr.Finished && printed >= len(hops)
		tr.Unlock()
		if done {
			return
		}
	}
}

func hopLine(h *Hop) string {
	if h.Silent() {
		return fmt.Sprintf("%2d  * * *", h.TTL)
	}
	name := h.IP
	if h.Name != "" {
		name = fmt.Sprintf("%s (%s)", h.Name, h.IP)
	}
	var rtts []string
	for _, r := range h.RTTs {
		rtts = append(rtts, fmt.Sprintf("%.1f ms", r))
	}
	for i := 0; i < h.Lost; i++ {
		rtts = append(rtts, "*")
	}
	return strings.TrimRight(fmt.Sprintf("%2d  %s  %s %s", h.TTL, name, strings.Join(rtts, "  "), h.Unreach), " ")
}

// ---------------------------------------------------------------- colors

type col struct{ r, g, b float64 }

func (a col) mix(b col, t float64) col {
	t = math.Max(0, math.Min(1, t))
	return col{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}
func (a col) fg() string { return RGB(int(a.r), int(a.g), int(a.b)) }
func (a col) bg() string { return BgRGB(int(a.r), int(a.g), int(a.b)) }

var (
	skyTop    = col{8, 10, 30}
	skyLow    = col{40, 34, 80}
	snowC     = col{232, 238, 250}
	groundC   = col{54, 62, 96}
	gold      = col{240, 196, 80}
	cream     = col{250, 240, 215}
	warmLight = col{255, 210, 110}
	seaC      = col{14, 36, 80}
	roofs     = []col{{150, 40, 44}, {90, 60, 48}, {40, 90, 70}, {70, 70, 120}, {130, 80, 40}}
	walls     = []col{{170, 140, 110}, {120, 110, 130}, {150, 120, 90}, {110, 120, 140}, {160, 150, 140}}
)

// ---------------------------------------------------------------- pixels

// pix: the scene in pixels, two per cell (half blocks).
type pix struct {
	w, h int
	p    []col
}

func newPix(w, h int) *pix { return &pix{w, h, make([]col, w*h)} }
func (p *pix) set(x, y int, c col) {
	if x >= 0 && y >= 0 && x < p.w && y < p.h {
		p.p[y*p.w+x] = c
	}
}
func (p *pix) get(x, y int) col {
	if x >= 0 && y >= 0 && x < p.w && y < p.h {
		return p.p[y*p.w+x]
	}
	return col{}
}
func (p *pix) blend(x, y int, c col, a float64) { p.set(x, y, p.get(x, y).mix(c, a)) }
func (p *pix) rect(x, y, w, h int, c col) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			p.set(i, j, c)
		}
	}
}
func (p *pix) blit(c *Canvas, y0 int) {
	for y := 0; y < p.h/2; y++ {
		for x := 0; x < p.w; x++ {
			c.SetBG(x, y0+y, '▀', p.get(x, 2*y).fg(), p.get(x, 2*y+1).bg())
		}
	}
}

// the sleigh, flying right: Santa, the reins, and Rudolph (two frames for the legs)
var sleigh = [2][]string{{
	"....RW................D..D..",
	"...RRRR................DD...",
	"...SSSS...............BBBBN.",
	"..WWWWW.R..rrrrrrr...BB.....",
	"RRWWWWWRR.r......BBBBBBB....",
	"RRRRRRRRR.......WBBBBBBB....",
	".RRRRRRR..G......B.B..B.B...",
	"GGGGGGGGGG.......B..B.B..B..",
}, {
	"....RW................D..D..",
	"...RRRR................DD...",
	"...SSSS...............BBBBN.",
	"..WWWWW.R..rrrrrrr...BB.....",
	"RRWWWWWRR.r......BBBBBBB....",
	"RRRRRRRRR.......WBBBBBBB....",
	".RRRRRRR..G......BB....BB...",
	"GGGGGGGGGG......B..B..B..B..",
}}

const sleighW, sleighH = 28, 8

// ---------------------------------------------------------------- the scene

type flake struct{ x, y, v float64 }

type scene struct {
	input  string
	sug    int
	err    string
	trace  *Trace
	speed  float64
	seg    int     // the sleigh flies to roof seg (0 = home, 1 = the first hop…)
	prog   float64 // 0→1 between roof seg-1 and roof seg
	state  string  // "fly", "land", "wait", "drop", "done", "lost"
	since  time.Time
	cam    float64
	frame  int
	trail  [][2]float64
	snow   []flake
	rng    *rand.Rand
	sx, sy float64 // the sleigh, in world pixels
	gift   float64 // the falling gift, 0→1
}

func newScene() *scene {
	s := &scene{speed: 1, rng: rand.New(rand.NewSource(time.Now().UnixNano()))}
	for i := 0; i < 90; i++ {
		s.snow = append(s.snow, flake{s.rng.Float64(), s.rng.Float64(), 0.3 + s.rng.Float64()*0.7})
	}
	return s
}

func (s *scene) reset() {
	s.trace, s.input, s.cam, s.trail = nil, "", 0, nil
}

func (s *scene) fly(t *Trace) {
	s.trace, s.seg, s.prog, s.state, s.since, s.cam, s.trail, s.gift = t, 0, 1, "land", time.Now(), 0, nil, 0
}

// layout: where the roofs are, in world pixels, from the hops known so far.
type roof struct {
	x, top int  // center, top of the walls (y, pixels)
	ocean  bool // an ocean before it: a big jump in latency
	hop    *Hop
	gap    int
}

func (s *scene) layout(hops []*Hop, ground int) []roof {
	rs := []roof{{x: 14, top: ground - 12}} // home
	prev := 0.0
	for _, h := range hops {
		gap := 30
		ocean := false
		if !h.Silent() && len(h.RTTs) > 0 {
			d := h.RTTs[0] - prev
			gap += int(math.Max(0, math.Min(80, d*0.8)))
			ocean = d > 30
			prev = math.Max(prev, h.RTTs[0])
		}
		f := fnv.New32a()
		fmt.Fprint(f, h.TTL, h.IP)
		height := 9 + int(f.Sum32()%9)
		if h.Final {
			height = 18
		}
		rs = append(rs, roof{x: rs[len(rs)-1].x + gap, top: ground - height, ocean: ocean, hop: h, gap: gap})
	}
	return rs
}

// step moves the sleigh along.
func (s *scene) step() {
	s.frame++
	for i := range s.snow {
		f := &s.snow[i]
		f.y += 0.004 * f.v
		f.x += 0.0015 * math.Sin(float64(s.frame)/20+f.v*9)
		if f.y > 1 {
			f.y, f.x = 0, s.rng.Float64()
		}
	}
	if s.trace == nil {
		return
	}
	tr := s.trace
	tr.Lock()
	defer tr.Unlock()
	if tr.Err != nil {
		s.err = tr.Err.Error()
		s.input = tr.Target
		s.trace = nil
		return
	}
	hops := tr.Visible()
	dt := 0.033 * s.speed
	switch s.state {
	case "fly":
		gap := 30.0
		if s.seg >= 1 && s.seg <= len(hops) {
			gap = float64(s.layoutGap(hops, s.seg))
		}
		s.prog += dt / (0.45 + gap*0.012)
		if s.prog >= 1 {
			s.prog, s.state, s.since = 1, "land", time.Now()
		}
	case "land", "wait":
		if s.state == "land" && time.Since(s.since).Seconds()*s.speed < 0.35 {
			break
		}
		switch {
		case s.seg < len(hops) && hops[s.seg].Ready(tr.Probes):
			s.seg++
			s.prog, s.state = 0, "fly"
		case s.seg >= len(hops) && tr.Finished:
			if s.seg > 0 && hops[s.seg-1].Final {
				s.state, s.since = "drop", time.Now()
			} else {
				s.state, s.since = "lost", time.Now()
			}
		default:
			s.state = "wait"
		}
	case "drop":
		s.gift = math.Min(1, time.Since(s.since).Seconds()*s.speed/0.9)
		if s.gift >= 1 {
			s.state, s.since = "done", time.Now()
		}
	}
}

func (s *scene) layoutGap(hops []*Hop, seg int) int {
	rs := s.layout(hops, 100)
	if seg < len(rs) {
		return rs[seg].gap
	}
	return 30
}

// ---------------------------------------------------------------- drawing

func (s *scene) draw(c *Canvas) {
	W, H := c.W, c.H
	panelH := 0
	if s.trace != nil {
		panelH = min(8, max(4, H/4))
	}
	sceneH := H - 1 - panelH
	if sceneH < 8 || W < 40 {
		c.Text(0, 0, "🛷 traineau-route: a bigger terminal, please (80×24)", "")
		return
	}
	p := newPix(W, sceneH*2)
	ground := p.h - 7 // the snow line, in pixels: 3 rows of labels below

	var hops []*Hop
	var tr *Trace
	if s.trace != nil {
		tr = s.trace
		tr.Lock()
		hops = tr.Visible()
		for _, h := range hops { // a copy, to draw without holding the lock
			cp := *h
			cp.RTTs = append([]float64(nil), h.RTTs...)
			hops[h.TTL-1] = &cp
		}
		tr.Unlock()
		hops = append([]*Hop(nil), hops...)
	}
	// only the roofs the sleigh knows about (the next unknown one is in the fog)
	known := 0
	for known < len(hops) && hops[known].Ready(3) {
		known++
	}
	rs := s.layout(hops[:known], ground)

	// the sleigh, in world pixels
	if tr != nil {
		a := rs[max(0, min(s.seg-1, len(rs)-1))]
		b := rs[min(s.seg, len(rs)-1)]
		if s.seg == 0 {
			a = b
		}
		e := s.prog * s.prog * (3 - 2*s.prog)
		arc := 6 + float64(b.gap)*0.15
		s.sx = float64(a.x) + float64(b.x-a.x)*e - sleighW/2
		s.sy = float64(a.top-8) + float64(b.top-a.top)*e - arc*math.Sin(math.Pi*s.prog) - sleighH
		if s.state == "wait" || s.state == "land" || s.state == "done" || s.state == "drop" {
			s.sy = float64(b.top-8-sleighH) - 2 + 1.5*math.Sin(float64(s.frame)/5)
		}
		if s.state == "lost" { // into the blizzard
			k := time.Since(s.since).Seconds() * s.speed
			s.sx += k * 25
			s.sy -= k * 6
		}
		s.trail = append(s.trail, [2]float64{s.sx + 4, s.sy + 6})
		if len(s.trail) > 26 {
			s.trail = s.trail[1:]
		}
		target := s.sx - float64(W)*0.33
		s.cam += (math.Max(0, target) - s.cam) * 0.12
	}
	cam := int(s.cam)

	// the sky, the stars, the moon, the mountains
	for y := 0; y < p.h; y++ {
		sky := skyTop.mix(skyLow, float64(y)/float64(ground))
		for x := 0; x < W; x++ {
			p.set(x, y, sky)
		}
	}
	for i := 0; i < W*p.h/90; i++ {
		x := (i*7919 + cam/5*0 + i*i*31) % (W * 3)
		sx := (x - cam/5) % W
		if sx < 0 {
			sx += W
		}
		sy := (i * 104729) % max(1, ground-10)
		tw := 0.4 + 0.6*math.Abs(math.Sin(float64(s.frame)/12+float64(i)))
		p.blend(sx, sy, cream, tw*0.8)
	}
	mx, my := W-14, 7
	for y := -6; y <= 6; y++ {
		for x := -6; x <= 6; x++ {
			if d := math.Hypot(float64(x), float64(y)); d < 5.5 {
				m := col{250, 244, 220}
				if math.Hypot(float64(x+2), float64(y-1)) < 1.6 || math.Hypot(float64(x-2), float64(y+2)) < 1.1 {
					m = col{215, 208, 185}
				}
				p.set(mx+x, my+y, m)
			} else if d < 7 {
				p.blend(mx+x, my+y, cream, 0.12)
			}
		}
	}
	for x := 0; x < W; x++ {
		wx := float64(x+cam/3) / 9
		h := 10 + 5*math.Sin(wx) + 3*math.Sin(wx*2.3+1)
		for y := ground - int(h); y < ground; y++ {
			p.set(x, y, col{28, 32, 62}.mix(col{70, 78, 120}, float64(ground-y)/h*0.25))
		}
	}

	// the ground: snow, or the sea before the roofs at the end of a big jump
	for x := 0; x < W; x++ {
		wx := x + cam
		sea := false
		for i := 1; i < len(rs); i++ {
			if rs[i].ocean && wx > rs[i-1].x+10 && wx < rs[i].x-10 {
				sea = true
			}
		}
		for y := ground; y < p.h; y++ {
			switch {
			case sea:
				wave := math.Sin(float64(wx)/3+float64(s.frame)/6+float64(y)) > 0.85
				c := seaC.mix(col{30, 70, 130}, float64(y-ground)/7)
				if wave {
					c = c.mix(cream, 0.5)
				}
				p.set(x, y, c)
			case y == ground:
				p.set(x, y, snowC)
			default:
				p.set(x, y, groundC.mix(col{30, 34, 60}, float64(y-ground)/7))
			}
		}
	}

	// the roofs
	for i, r := range rs {
		silent := r.hop != nil && r.hop.Silent()
		visited := tr != nil && i <= s.seg-1 || i == 0
		s.house(p, r.x-cam, r.top, ground, i, silent, visited, r.hop != nil && r.hop.Final)
		if silent { // a snowstorm over it
			for k := 0; k < 70; k++ {
				a := float64(k)*2.4 + float64(s.frame)/8
				rad := 4 + float64(k%13)
				x := r.x - cam + int(math.Cos(a)*rad*1.4)
				y := r.top - 14 + int(math.Sin(a)*rad*0.6)
				p.blend(x, y, col{200, 205, 225}, 0.55)
			}
			for dy := -4; dy <= 2; dy++ {
				for dx := -16; dx <= 16; dx++ {
					if float64(dx*dx)/256+float64(dy*dy)/16 < 1 {
						p.blend(r.x-cam+dx, r.top-14+dy, col{120, 125, 150}, 0.55)
					}
				}
			}
		}
	}

	// the sleigh, its trail, the gift
	if tr != nil {
		for i, t := range s.trail {
			if i%2 == 0 {
				p.blend(int(t[0])-cam, int(t[1])+s.rng.Intn(3)-1, gold, float64(i)/float64(len(s.trail)))
			}
		}
		inStorm := false
		for _, r := range rs {
			if r.hop != nil && r.hop.Silent() && math.Abs(s.sx+sleighW/2-float64(r.x)) < 14 {
				inStorm = true
			}
		}
		spr := sleigh[(s.frame/4)%2]
		for y, row := range spr {
			for x, ch := range row {
				var c col
				switch ch {
				case 'R':
					c = col{200, 30, 40}
				case 'W':
					c = col{245, 245, 250}
				case 'S':
					c = col{240, 190, 160}
				case 'G':
					c = gold
				case 'B':
					c = col{140, 90, 50}
				case 'D':
					c = col{90, 60, 35}
				case 'r':
					c = col{190, 140, 70}
				case 'N':
					c = col{255, 40, 40}
					if s.frame%10 < 5 {
						c = col{140, 20, 20}
					}
				default:
					continue
				}
				a := 1.0
				if inStorm {
					a = 0.35
				}
				p.blend(int(s.sx)+x-cam, int(s.sy)+y, c, a)
			}
		}
		if s.state == "drop" || s.state == "done" {
			last := rs[len(rs)-1]
			gx := last.x - cam + 4
			gy := int(s.sy) + sleighH + int(float64(last.top-6-(int(s.sy)+sleighH))*s.gift)
			if s.state == "drop" {
				p.rect(gx, gy, 3, 3, col{210, 30, 50})
				p.set(gx+1, gy, gold)
				p.set(gx+1, gy+1, gold)
				p.set(gx+1, gy+2, gold)
			} else { // sparkles out of the chimney
				for k := 0; k < 12; k++ {
					a := float64(k)*0.52 + float64(s.frame)/7
					d := math.Mod(time.Since(s.since).Seconds()*8+float64(k), 9)
					p.blend(gx+1+int(math.Cos(a)*d), last.top-8-int(math.Abs(math.Sin(a))*d), gold, 1-d/9)
				}
			}
		}
	}

	// the falling snow, in front of everything
	for _, f := range s.snow {
		p.blend(int(f.x*float64(W)), int(f.y*float64(p.h)), snowC, 0.35+0.4*f.v)
	}
	p.blit(c, 1)

	// the labels, under the roofs
	ly := 1 + ground/2 + 1
	for i, r := range rs {
		x := r.x - cam
		var name, rtt string
		color := cream
		switch {
		case i == 0:
			host, _ := os.Hostname()
			name, rtt = "🏠 "+host, "c'est parti"
		case r.hop.Silent():
			name, rtt, color = fmt.Sprintf("%d · * * *", r.hop.TTL), "tempête", col{160, 165, 190}
		default:
			name = r.hop.Name
			if name == "" {
				name = r.hop.IP
			}
			name = fmt.Sprintf("%d · %s", r.hop.TTL, name)
			rtt = fmt.Sprintf("%.1f ms", r.hop.RTT())
			if r.hop.Unreach != "" {
				rtt += " " + r.hop.Unreach
			}
		}
		room := 28
		if i+1 < len(rs) {
			room = rs[i+1].gap - 2
		}
		if StrWidth(name) > room {
			name = string([]rune(name)[:max(1, room-1)]) + "…"
		}
		c.Text(x-StrWidth(name)/2, ly, name, color.fg())
		rc := gold
		if i == s.seg && tr != nil {
			rc = col{255, 240, 160}
		}
		c.Text(x-StrWidth(rtt)/2, ly+1, rtt, Bold(rc.fg()))
		if r.ocean {
			prev := rs[i-1].x - cam
			lbl := "~ océan ~"
			c.Text((prev+x)/2-StrWidth(lbl)/2, ly+1, lbl, col{150, 190, 240}.fg())
		}
	}

	// the title
	title := "🛷 traineau-route"
	if tr != nil {
		tr.Lock()
		title += " → " + tr.Target
		if tr.Dest != "" && tr.Dest != tr.Target {
			title += " (" + tr.Dest + ")"
		}
		tr.Unlock()
	}
	c.Text(1, 0, title, Bold(cream.fg()))
	if tr != nil {
		info := fmt.Sprintf("toit %d/%d", max(0, min(s.seg, len(hops))), len(hops))
		if tr.Finished {
			info = fmt.Sprintf("%d toits", len(hops))
		}
		c.Text(W-StrWidth(info)-2, 0, info, gold.fg())
	}

	if tr == nil {
		s.drawPrompt(c, sceneH)
		return
	}
	s.drawPanel(c, hops, H-panelH, panelH)
	s.drawBanner(c, hops, sceneH)
}

// house draws a roof: walls, windows (lit once the sleigh passed, dark in a storm), a chimney.
func (s *scene) house(p *pix, x, top, ground, i int, silent, visited, final bool) {
	w := 16
	if final {
		w = 22
	}
	wall, rf := walls[i%len(walls)], roofs[i%len(roofs)]
	if silent {
		wall, rf = wall.mix(col{20, 20, 40}, 0.6), rf.mix(col{20, 20, 40}, 0.6)
	}
	x0 := x - w/2
	p.rect(x0, top, w, ground-top, wall)
	for k := 0; k <= 6; k++ { // the roof, with its snow
		for xx := x0 - 2 + k; xx < x0+w+2-k; xx++ {
			c := rf
			if k == 6 || xx == x0-2+k || xx == x0+w+1-k {
				c = snowC
			}
			p.set(xx, top-k, c)
		}
	}
	p.rect(x0+w-5, top-8, 3, 4, col{110, 60, 50}) // the chimney
	p.rect(x0+w-5, top-9, 3, 1, snowC)
	if final || visited && !silent { // smoke
		for k := 0; k < 5; k++ {
			p.blend(x0+w-4+int(2*math.Sin(float64(s.frame)/6+float64(k))), top-11-k*2, col{180, 180, 200}, 0.5-float64(k)*0.08)
		}
	}
	light := col{40, 40, 60}
	if !silent && (visited || final) {
		light = warmLight
		if (s.frame/7+i)%9 == 0 {
			light = light.mix(cream, 0.4)
		}
	}
	for _, wx := range []int{x0 + 3, x0 + w - 6} {
		if top+3 < ground-5 {
			p.rect(wx, top+3, 3, 3, light)
		}
	}
	p.rect(x+-1, ground-5, 3, 5, col{80, 50, 35}) // the door
	if final {                                    // and a Christmas tree in the garden
		tx := x0 - 7
		for k := 0; k < 10; k++ {
			for xx := tx - k/2; xx <= tx+k/2; xx++ {
				c := col{30, 110, 60}
				if (xx+k+s.frame/6)%5 == 0 {
					c = []col{{255, 60, 60}, gold, {90, 170, 255}}[(xx+k)%3]
				}
				p.set(xx, ground-12+k, c)
			}
		}
		p.set(tx, ground-13, gold)
		p.rect(tx, ground-2, 1, 2, col{90, 60, 35})
	}
}

func (s *scene) drawPrompt(c *Canvas, sceneH int) {
	W := c.W
	bw := min(W-4, 64)
	bx, by := (W-bw)/2, max(2, sceneH/2-5)
	box := col{16, 18, 40}
	for y := by; y < by+9; y++ {
		for x := bx; x < bx+bw; x++ {
			c.SetBG(x, y, ' ', "", box.bg())
		}
	}
	c.Text(bx+3, by+1, "🛷  Où livre-t-on ce soir ?", Bold(cream.fg()))
	in := s.input
	ph := ""
	if in == "" {
		ph = suggestions[s.sug]
	}
	field := col{30, 34, 66}
	for x := bx + 3; x < bx+bw-3; x++ {
		c.SetBG(x, by+3, ' ', "", field.bg())
	}
	cur := " "
	if s.frame%16 < 8 {
		cur = "█"
	}
	if in != "" {
		c.Text(bx+4, by+3, in+cur, Bold(col{140, 230, 150}.fg()))
	} else {
		c.Text(bx+4, by+3, ph, col{110, 120, 160}.fg())
		c.Text(bx+4+StrWidth(ph), by+3, cur, col{140, 230, 150}.fg())
	}
	x := bx + 3
	for i, sg := range suggestions {
		st := col{140, 145, 180}.fg()
		if i == s.sug && in == "" {
			st = Bold(gold.fg())
		}
		x += c.Text(x, by+5, sg, st) + 2
	}
	help := "Enter: en route · Tab: une autre idée · Esc: au lit"
	if s.err != "" {
		help = "❄ " + s.err
		c.Text(bx+3, by+7, help, Bold(col{255, 120, 110}.fg()))
	} else {
		c.Text(bx+3, by+7, help, col{120, 125, 160}.fg())
	}
}

// drawPanel: the same, as text, like the real traceroute.
func (s *scene) drawPanel(c *Canvas, hops []*Hop, y0, h int) {
	W := c.W
	bg := col{10, 12, 26}
	for y := y0; y < y0+h; y++ {
		for x := 0; x < W; x++ {
			c.SetBG(x, y, ' ', "", bg.bg())
		}
	}
	for x := 0; x < W; x++ {
		c.SetBG(x, y0, '─', col{60, 66, 110}.fg(), bg.bg())
	}
	rows := h - 2
	first := max(0, min(s.seg-rows+1, len(hops)-rows))
	for i := 0; i < rows && first+i < len(hops); i++ {
		hp := hops[first+i]
		if !hp.Ready(3) {
			break
		}
		st := col{170, 175, 200}.fg()
		if first+i == s.seg-1 {
			st = Bold(cream.fg())
		}
		line := hopLine(hp)
		if StrWidth(line) > W-4 {
			line = string([]rune(line)[:W-5]) + "…"
		}
		c.Text(2, y0+1+i, line, st)
	}
	help := "n: une autre adresse · r: encore · +/-: vitesse · q: au lit"
	c.Text(W-StrWidth(help)-2, y0+h-1, help, col{100, 105, 140}.fg())
}

// drawBanner: delivered, or lost in the blizzard.
func (s *scene) drawBanner(c *Canvas, hops []*Hop, sceneH int) {
	var head, sub string
	var hc col
	switch s.state {
	case "done":
		last := hops[len(hops)-1]
		storms := 0
		for _, h := range hops {
			if h.Silent() {
				storms++
			}
		}
		if last.Unreach != "" {
			head, hc = "⛔ Route barrée ("+last.Unreach+") : le traîneau fait demi-tour.", col{255, 140, 110}
		} else {
			head, hc = "🎁 Livré !", gold
		}
		sub = fmt.Sprintf("%d toits · %.1f ms", len(hops), last.RTT())
		if storms > 0 {
			sub += fmt.Sprintf(" · %d tempête(s)", storms)
		}
	case "lost":
		if time.Since(s.since).Seconds()*s.speed < 1.2 {
			return
		}
		head, hc = "🌨  Perdu dans le blizzard.", col{180, 200, 255}
		sub = "La destination ne répond pas : pare-feu, ou lutin grincheux."
	default:
		return
	}
	W := c.W
	bw := min(W-4, max(StrWidth(head), StrWidth(sub))+8)
	bx, by := (W-bw)/2, max(2, sceneH/3)
	for y := by; y < by+4; y++ {
		for x := bx; x < bx+bw; x++ {
			c.SetBG(x, y, ' ', "", col{16, 18, 40}.bg())
		}
	}
	c.Text(bx+(bw-StrWidth(head))/2, by+1, head, Bold(hc.fg()))
	c.Text(bx+(bw-StrWidth(sub))/2, by+2, sub, cream.fg())
}
