// world.go — the fireworks engine:
// particles, a night skyline and messages written in sparks,
// software-rendered into an RGBA buffer (so it is easy to test and to port).
package main

import (
	"math"
	"math/rand"
)

const (
	kSpark = iota
	kRocket
	kText
	kWillow
	kCrackle
)

type particle struct {
	x, y, vx, vy float64
	r, g, b      float64
	age, life    float64
	kind         int
	tx, ty       float64 // text: target position
	arrive, hold float64 // text: flight time, then how long it stays
	shell        int     // rocket: what it becomes
}

// World holds the show. Coordinates are in pixels of the logical buffer.
type World struct {
	W, H       int
	Pix        []byte // RGBA, W*H*4, filled by Render
	ps         []particle
	acc        []float32 // RGB light accumulation, decays to make trails
	bg         []byte    // sky + skyline, precomputed
	rng        *rand.Rand
	t          float64
	nextVolley float64
	spawn      []particle // particles born during Step (bursts), merged at the end
	Auto       bool       // random volleys when nobody touches the screen
}

func NewWorld(w, h int, seed int64) *World {
	wd := &World{rng: rand.New(rand.NewSource(seed)), Auto: true}
	wd.Resize(w, h)
	return wd
}

func (w *World) Resize(W, H int) {
	if W == w.W && H == w.H {
		return
	}
	w.W, w.H = W, H
	w.Pix = make([]byte, W*H*4)
	w.acc = make([]float32, W*H*3)
	w.buildScenery()
}

func (w *World) buildScenery() {
	W, H := w.W, w.H
	w.bg = make([]byte, W*H*4)
	r := rand.New(rand.NewSource(7))
	roof := make([]int, W)
	for x := range roof {
		roof[x] = H // no building
	}
	for x := 0; x < W; {
		bw := 12 + r.Intn(30)
		h := H/14 + r.Intn(H/7)
		for i := x; i < x+bw && i < W; i++ {
			roof[i] = H - h
		}
		x += bw + r.Intn(3)
	}
	for y := 0; y < H; y++ {
		k := float64(y) / float64(H)
		for x := 0; x < W; x++ {
			i := (y*W + x) * 4
			cr, cg, cb := 4+10*k, 6+12*k, 22+30*k // night sky
			if y >= roof[x] {
				cr, cg, cb = 10, 10, 16
				wx, wy := x/4, (y-roof[x])/6
				if x%4 >= 1 && x%4 <= 2 && (y-roof[x])%6 >= 2 && (y-roof[x])%6 <= 3 && uint32(wx*73856093^wy*19349663)%5 == 0 {
					cr, cg, cb = 200, 160, 70 // a lit window
				}
			}
			if r.Intn(250) == 0 && y < roof[x]-6 {
				cr, cg, cb = 180, 180, 200 // a star
			}
			alpha := byte(255)
			if y >= roof[x] {
				alpha = 200 // building: fireworks are behind it
			}
			w.bg[i], w.bg[i+1], w.bg[i+2], w.bg[i+3] = byte(cr), byte(cg), byte(cb), alpha
		}
	}
}

func hsv(h, s, v float64) (float64, float64, float64) {
	h = math.Mod(h, 1) * 6
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h, 2)-1))
	var r, g, b float64
	switch int(h) {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	m := v - c
	return r + m, g + m, b + m
}

func (w *World) gravity() float64 { return float64(w.H) * 0.12 }

// Launch sends one rocket from the ground; fx is the horizontal position in [0,1].
func (w *World) Launch(fx float64) {
	apex := float64(w.H) * (0.15 + w.rng.Float64()*0.35)
	h := float64(w.H) - apex
	vy := -math.Sqrt(2 * w.gravity() * 5 * h)
	x := fx * float64(w.W)
	w.ps = append(w.ps, particle{x: x, y: float64(w.H), vx: (w.rng.Float64() - 0.5) * 20, vy: vy,
		r: 1, g: 0.8, b: 0.5, life: 10, kind: kRocket, shell: w.rng.Intn(4)})
}

// Salvo: a few rockets around fx.
func (w *World) Salvo(fx float64) {
	for i := 0; i < 3+w.rng.Intn(3); i++ {
		w.Launch(math.Max(0.05, math.Min(0.95, fx+(w.rng.Float64()-0.5)*0.3)))
	}
}

// Finale: everything at once.
func (w *World) Finale() {
	for i := 0; i < 18; i++ {
		w.Launch(0.05 + w.rng.Float64()*0.9)
	}
}

func (w *World) burst(x, y float64, shell int) {
	hue := w.rng.Float64()
	n := int(float64(90+w.rng.Intn(80)) * math.Max(0.35, math.Min(1, float64(w.W)/300))) // fewer sparks on small screens
	speed := float64(w.W) * (0.25 + w.rng.Float64()*0.2)
	for i := 0; i < n; i++ {
		a := w.rng.Float64() * 2 * math.Pi
		s := speed * math.Sqrt(w.rng.Float64())
		kind, life := kSpark, 1.2+w.rng.Float64()*0.8
		r, g, b := hsv(hue+w.rng.Float64()*0.08, 0.8, 1)
		switch shell {
		case 1: // ring
			s = speed
		case 2: // golden willow
			kind, life = kWillow, 2.5+w.rng.Float64()
			r, g, b = 1, 0.75, 0.3
			s *= 0.7
		case 3: // crackle
			kind = kCrackle
		}
		w.spawn = append(w.spawn, particle{x: x, y: y, vx: math.Cos(a) * s, vy: math.Sin(a) * s, r: r, g: g, b: b, life: life, kind: kind})
	}
	// the flash
	w.glow(x, y, 1, 1, 0.9, math.Max(2, float64(w.W)/60), 1.2)
}

// Text writes msg in sparks around the middle of the sky. In a terminal a pixel is
// half a character, so the font is drawn 2 pixels wide per font pixel when it fits.
func (w *World) Text(msg string) {
	scale := 2.0
	if float64(len([]rune(msg)))*6*scale > float64(w.W)*1.6 {
		scale = 1
	}
	maxCols := max(4, int(float64(w.W)/(6*scale)))
	lines := wrapText(msg, maxCols)
	if len(lines) == 0 {
		return
	}
	cx, cy := float64(w.W)/2, float64(w.H)*0.38
	lineH := 9.0 // 7 rows of font + spacing, one pixel per font row (pixels are already tall)
	h := float64(len(lines))*lineH - 2
	hue := w.rng.Float64()
	for li, line := range lines {
		lw := float64(len(line))*6*scale - scale
		for ci, ch := range line {
			g, ok := font[ch]
			if !ok {
				continue
			}
			for gy, row := range g {
				for gx, px := range row {
					if px != '#' {
						continue
					}
					for sx := 0.0; sx < scale; sx++ {
						tx := cx - lw/2 + (float64(ci)*6+float64(gx))*scale + sx
						ty := cy - h/2 + float64(li)*lineH + float64(gy)
						r, gg, b := hsv(hue+tx/float64(w.W)*0.3, 0.6, 1)
						w.ps = append(w.ps, particle{x: cx, y: cy, tx: tx, ty: ty, r: r, g: gg, b: b,
							kind: kText, arrive: 0.6 + w.rng.Float64()*0.2, hold: 3, life: 6})
					}
				}
			}
		}
	}
}

// Step advances the show by dt seconds.
func (w *World) Step(dt float64) {
	w.t += dt
	if w.Auto && w.t > w.nextVolley {
		w.Launch(0.1 + w.rng.Float64()*0.8)
		w.nextVolley = w.t + 0.7 + w.rng.Float64()*1.5
	}
	g := w.gravity()
	var born []particle
	kept := w.ps[:0]
	for _, p := range w.ps {
		p.age += dt
		switch p.kind {
		case kRocket:
			p.vy += g * 5 * dt
			p.x += p.vx * dt
			p.y += p.vy * dt
			if w.rng.Intn(2) == 0 { // the trail
				born = append(born, particle{x: p.x, y: p.y, vx: (w.rng.Float64() - 0.5) * 15, vy: 10, r: 1, g: 0.6, b: 0.2, life: 0.4, kind: kSpark})
			}
			if p.vy > -float64(w.H)*0.03 {
				w.burst(p.x, p.y, p.shell)
				continue
			}
		case kText:
			switch {
			case p.age < p.arrive:
				k := p.age / p.arrive
				k = 1 - (1-k)*(1-k)
				p.x = float64(w.W)/2 + (p.tx-float64(w.W)/2)*k
				p.y = float64(w.H)*0.38 + (p.ty-float64(w.H)*0.38)*k
			case p.age < p.arrive+p.hold:
				p.x, p.y = p.tx, p.ty
			default:
				p.kind, p.age, p.life = kWillow, 0, 1.5+w.rng.Float64()
				p.vx, p.vy = (w.rng.Float64()-0.5)*20, 0
			}
		default:
			drag := 1.6
			if p.kind == kWillow {
				drag = 2.4
			}
			p.vx -= p.vx * drag * dt
			p.vy -= p.vy * drag * dt
			p.vy += g * dt * 0.5
			p.x += p.vx * dt
			p.y += p.vy * dt
			if p.kind == kCrackle && p.age > p.life*0.6 && w.rng.Intn(25) == 0 {
				w.glow(p.x, p.y, 1, 1, 1, 2, 2)
				continue
			}
		}
		if p.age < p.life && p.y < float64(w.H)+5 {
			kept = append(kept, p)
		}
	}
	w.ps = append(append(kept, born...), w.spawn...)
	w.spawn = w.spawn[:0]
	if len(w.ps) > 20000 {
		w.ps = w.ps[len(w.ps)-20000:]
	}
}

func (w *World) add(x, y int, r, g, b, a float64) {
	if x < 0 || y < 0 || x >= w.W || y >= w.H {
		return
	}
	i := (y*w.W + x) * 3
	w.acc[i] += float32(r * a)
	w.acc[i+1] += float32(g * a)
	w.acc[i+2] += float32(b * a)
}

func (w *World) glow(cx, cy, r, g, b, rad, a float64) {
	for y := int(cy - rad); y <= int(cy+rad); y++ {
		for x := int(cx - rad); x <= int(cx+rad); x++ {
			d := math.Hypot(float64(x)-cx, float64(y)-cy) / rad
			if d < 1 {
				w.add(x, y, r, g, b, a*(1-d)*(1-d))
			}
		}
	}
}

// Render fades the trails, draws the particles and composes the image into Pix.
func (w *World) Render(dt float64) {
	decay := float32(math.Pow(0.80, dt*60))
	for i := range w.acc {
		w.acc[i] *= decay
	}
	for _, p := range w.ps {
		k := 1 - p.age/p.life
		if p.kind == kText && p.age < p.arrive+p.hold {
			k = 1
		}
		if p.kind == kRocket {
			k = 1
		}
		a := k * k * 0.9
		x, y := int(p.x), int(p.y)
		if p.kind == kText && p.age >= p.arrive && p.age < p.arrive+p.hold {
			w.add(x, y, p.r, p.g, p.b, 0.22) // letters stay sharp: no glow while they hold
			continue
		}
		w.add(x, y, p.r, p.g, p.b, a)
		w.add(x+1, y, p.r, p.g, p.b, a*0.35)
		w.add(x-1, y, p.r, p.g, p.b, a*0.35)
		w.add(x, y+1, p.r, p.g, p.b, a*0.35)
		w.add(x, y-1, p.r, p.g, p.b, a*0.35)
	}
	for i, j := 0, 0; i < len(w.Pix); i, j = i+4, j+3 {
		light := float32(255)
		if w.bg[i+3] == 200 {
			light = 12 // only a faint reflection on the walls
		}
		for c := 0; c < 3; c++ {
			v := float32(w.bg[i+c]) + light*w.acc[j+c]
			if v > 255 {
				v = 255
			}
			w.Pix[i+c] = byte(v)
		}
		w.Pix[i+3] = 255
	}
}
