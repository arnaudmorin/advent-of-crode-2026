// roue-de-secours: the spare wheel. An incident? Spin the bicycle wheel, and let it
// choose the solution. Space to spin, q to quit.
package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"strings"
	"time"
)

// Overridable at build time: -ldflags "-X main.maxDuration=3m"
var maxDuration = ""

type solution struct {
	label, verdict string
	color          rgb
}

var solutions = []solution{
	{"scale-out", "12 nœuds de plus. Le problème a scalé avec. 📈", rgb{80, 170, 240}},
	{"add more cpu", "64 cœurs. Le ventilo décolle, le bug reste. 🌀", rgb{240, 150, 50}},
	{"download more ram", "Téléchargement de 64 Go de RAM… 99 %… 99 %… 💾", rgb{150, 110, 230}},
	{"call guillaume", "📞 Guillaume décroche : « C'est RabbitMQ. » Résolu.", rgb{90, 200, 110}},
	{"shutdown the whole rack", "Plus de serveurs, plus d'incidents. Logique. 🔌", rgb{230, 60, 60}},
	{"close eyes and pray", "🙏 … ça remarche. Personne ne sait pourquoi.", rgb{240, 210, 70}},
}

type rgb struct{ r, g, b float64 }

func (a rgb) mix(b rgb, t float64) rgb {
	t = math.Max(0, math.Min(1, t))
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}
func (a rgb) fg() string { return RGB(int(a.r), int(a.g), int(a.b)) }
func (a rgb) bg() string { return BgRGB(int(a.r), int(a.g), int(a.b)) }

const spokes = 36 // 6 per solution, like a real wheel

// turn brings an angle back into [0, 2π), even a very negative one.
func turn(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

// distSeg: distance from p to the segment ab.
func distSeg(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := math.Max(0, math.Min(1, ((px-ax)*dx+(py-ay)*dy)/(dx*dx+dy*dy)))
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

// wheelPixel: the color of the wheel at (px, py) from its center, rotated by rot;
// false outside the tire.
func wheelPixel(px, py, R, rot float64, bg rgb) (rgb, bool) {
	d := math.Hypot(px, py)
	if d > R {
		return bg, false
	}
	a := math.Atan2(py, px)
	light := 0.5 - (px+py)/(R*3) // lit from the top left
	switch {
	case d > R-3.2: // the tire, with its tread turning with the wheel
		tread := math.Mod(math.Abs(a-rot)*R/2.2, 2)
		c := rgb{28, 28, 32}.mix(rgb{70, 70, 76}, light*0.6)
		if tread < 0.6 && d > R-1.6 {
			c = c.mix(rgb{90, 90, 96}, 0.5)
		}
		return c, true
	case d > R-5: // the rim, brushed aluminium
		c := rgb{150, 155, 165}.mix(rgb{235, 238, 245}, light)
		if d > R-3.9 && d < R-3.5 {
			c = c.mix(rgb{90, 95, 105}, 0.5) // the braking track
		}
		return c, true
	}
	// the valve, on the rim
	va := rot + math.Pi/spokes
	vx, vy := math.Cos(va)*(R-6), math.Sin(va)*(R-6)
	if math.Hypot(px-vx, py-vy) < 1.3 {
		return rgb{60, 60, 64}, true
	}
	// the hub
	rh := math.Max(2.5, R*0.12)
	if d < rh {
		c := rgb{120, 125, 135}.mix(rgb{240, 242, 248}, light+0.2)
		if d < rh*0.35 {
			c = rgb{40, 40, 46} // the axle
		}
		return c, true
	}
	// the solutions: a light tint of their color between hub and rim
	sector := int(turn(a-rot) / (2 * math.Pi / float64(len(solutions))))
	sol := solutions[sector%len(solutions)]
	inside := bg.mix(sol.color, 0.16)
	// the spokes: crossed, from the hub flange to the rim, like a real wheel
	for k := 0; k < spokes; k++ {
		ak := rot + float64(k)*2*math.Pi/spokes
		cross := 0.45
		if k%2 == 1 {
			cross = -0.45
		}
		hx, hy := math.Cos(ak)*rh, math.Sin(ak)*rh
		rx, ry := math.Cos(ak+cross)*(R-5), math.Sin(ak+cross)*(R-5)
		if dd := distSeg(px, py, hx, hy, rx, ry); dd < 0.42 {
			return rgb{175, 180, 192}.mix(inside, dd), true
		}
	}
	// a colored bead on the spokes of each solution, like the kids' wheels
	for i := range solutions {
		ba := rot + (float64(i)+0.5)*2*math.Pi/float64(len(solutions))
		bx, by := math.Cos(ba)*R*0.6, math.Sin(ba)*R*0.6
		if math.Hypot(px-bx, py-by) < math.Max(1.6, R*0.09) {
			return solutions[i].color, true
		}
	}
	return inside, true
}

func main() {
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

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	rot, vel := rng.Float64()*2*math.Pi, 0.0
	spinning, result := false, -1
	lastSector, tic := -1, 0
	spins := 0
	tick := time.NewTicker(40 * time.Millisecond)
	bgc := rgb{18, 20, 30}
	n := float64(len(solutions))

	// the solution under the pointer, at the top of the wheel
	under := func() int {
		a := turn(-math.Pi/2 - rot)
		return int(a/(2*math.Pi/n)) % len(solutions)
	}

	for {
		select {
		case k := <-t.Keys:
			switch {
			case k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q':
				return
			case (k.R == ' ' || k.Kind == KeyEnter) && !spinning:
				vel = 0.25 + rng.Float64()*0.25
				spinning, result = true, -1
				spins++
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case <-deadline:
			return
		case <-tick.C:
		}

		if spinning {
			rot = turn(rot + vel) // stays within one turn, however long you spin
			vel *= 0.975          // good bearings: it takes a few seconds
			if s := under(); s != lastSector {
				lastSector, tic = s, 3 // tic! a new solution passes under the pointer
			}
			if vel < 0.0025 {
				spinning, result = false, under()
			}
		}
		if tic > 0 {
			tic--
		}

		W, H := t.W, t.H
		c := NewCanvas(W, H)
		c.Fill(bgc.bg())
		title := "🚲 roue-de-secours — un incident ? Tourne la roue."
		c.Text(max(0, (W-StrWidth(title))/2), 0, title, Bold(RGB(240, 230, 200)))

		// the wheel, in half-block pixels: 1 column wide, half a row tall
		R := math.Min(float64(H-8), float64(W-52)/2)
		R = math.Max(8, math.Min(R, 30))
		cx, cy := W/2, 3+int(R/2)+1
		rows, cols := int(R/2)+1, int(R)+1
		for y := -rows; y <= rows; y++ {
			for x := -cols; x <= cols; x++ {
				top, okT := wheelPixel(float64(x), float64(2*y), R, rot, bgc)
				bot, okB := wheelPixel(float64(x), float64(2*y+1), R, rot, bgc)
				if okT || okB {
					c.SetBG(cx+x, cy+y, '▀', top.fg(), bot.bg())
				}
			}
		}
		// the pointer, on top, shaking at each tic
		px := cx
		if tic > 0 {
			px += tic % 2
		}
		c.Text(px-1, cy-rows-1, "▼", Bold(RGB(255, 80, 80)))

		// the labels, around the wheel, turning with it
		for i, s := range solutions {
			a := rot + (float64(i)+0.5)*2*math.Pi/n
			lx := float64(cx) + math.Cos(a)*(R+3)
			ly := float64(cy) + math.Sin(a)*(R+3)/2
			label := "● " + s.label
			x := int(lx)
			if math.Cos(a) < 0 {
				x -= StrWidth(label)
			}
			col := s.color.fg()
			if i == result || (spinning && i == under()) {
				col = Bold(s.color.mix(rgb{255, 255, 255}, 0.4).fg())
			}
			c.Text(max(0, x), int(ly), label, col)
		}

		// the verdict
		by := min(H-3, cy+rows+2)
		switch {
		case spinning:
			msg := "tic tic tic…"
			c.Text((W-StrWidth(msg))/2, by, msg, RGB(170, 170, 190))
		case result >= 0:
			s := solutions[result]
			head := "➜  " + strings.ToUpper(s.label)
			c.Text(max(0, (W-StrWidth(head))/2), by, head, Bold(s.color.fg()))
			c.Text(max(0, (W-StrWidth(s.verdict))/2), by+1, s.verdict, White)
		default:
			msg := "space: spin the wheel"
			c.Text((W-StrWidth(msg))/2, by, msg, RGB(170, 170, 190))
		}
		help := fmt.Sprintf("space spin · q quit · %d incident(s) resolved", spins)
		c.Text(max(0, W-StrWidth(help)-1), H-1, help, RGB(110, 110, 130))
		c.Render(t.Out)
	}
}
