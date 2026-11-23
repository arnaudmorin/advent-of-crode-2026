// uptime-tree: an ASCII Christmas tree with one bauble per minute of uptime.
// The tree reacts to the heat of the server: calm snow when idle, wind and rain
// when it works, and when every CPU is busy… the tree is on fire. q to quit.
package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func readUptime() time.Duration {
	b, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	f, _ := strconv.ParseFloat(strings.Fields(string(b))[0], 64)
	return time.Duration(f) * time.Second
}

func readLoad() [3]float64 {
	var l [3]float64
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return l
	}
	for i, f := range strings.Fields(string(b))[:3] {
		l[i], _ = strconv.ParseFloat(f, 64)
	}
	return l
}

// readCPU returns the idle and total jiffies of all the CPUs (first line of /proc/stat).
func readCPU() (idle, total uint64) {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0, 0
	}
	f := strings.Fields(strings.SplitN(string(b), "\n", 2)[0])
	for i := 1; i < len(f) && i <= 8; i++ {
		v, _ := strconv.ParseUint(f[i], 10, 64)
		total += v
		if i == 4 || i == 5 { // idle, iowait
			idle += v
		}
	}
	return idle, total
}

type rgb struct{ r, g, b float64 }

func (a rgb) mix(b rgb, t float64) rgb {
	t = math.Max(0, math.Min(1, t))
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}
func (a rgb) fg() string { return RGB(int(a.r), int(a.g), int(a.b)) }
func (a rgb) bg() string { return BgRGB(int(a.r), int(a.g), int(a.b)) }

// ramp: 0 below lo, 1 above hi.
func ramp(v, lo, hi float64) float64 { return math.Max(0, math.Min(1, (v-lo)/(hi-lo))) }

type spot struct{ x, y int }

type particle struct{ x, y, vx, vy, age float64 }

var palette = []string{Red, Yellow, Blue, Pink, Orange, Cyan, White}

func main() {
	impostor("uptime") // installed as uptime too: see impostor.go
	t, err := OpenTerm(false)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer t.Close()

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	type flake struct{ x, y, v float64 }
	var snow []flake
	var embers, smoke []particle
	tick := time.NewTicker(80 * time.Millisecond)
	var lit []bool
	frame := 0
	cpu := 0.0
	lastIdle, lastTotal := readCPU()

	for {
		select {
		case k := <-t.Keys:
			if k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q' {
				return
			}
		case <-t.Resize:
			t.Refresh()
		case <-tick.C:
		}
		frame++
		up, load := readUptime(), readLoad()
		hours := int(up.Hours())
		minutes := int(up.Minutes())
		stress := load[0] / float64(runtime.NumCPU()) // 1.0 = every CPU busy, on average over a minute

		// the CPU usage right now, smoothed over about a second: the tree reacts in seconds,
		// the load average only after a minute
		idle, total := readCPU()
		if total > lastTotal {
			usage := 1 - float64(idle-lastIdle)/float64(total-lastTotal)
			cpu += (usage - cpu) * 0.15
		}
		lastIdle, lastTotal = idle, total
		heat := math.Max(cpu, stress) // 0 idle … 1 every CPU busy … more when overloaded

		W, H := t.W, t.H
		rain := ramp(heat, 0.45, 0.6)  // the snow turns into rain
		warm := ramp(heat, 0.4, 0.9)   // the tree warms up
		fire := ramp(heat, 0.75, 1.05) // the tree is on fire
		dx := 0
		if fire > 0.6 { // it shakes
			dx = rng.Intn(3) - 1
		}

		// the sky: night blue, then the glow of the fire
		c := NewCanvas(W, H)
		for y := 0; y < H; y++ {
			k := float64(y) / float64(H)
			sky := rgb{5, 10, 30}.mix(rgb{12, 18, 45}, k).mix(rgb{70, 15, 5}.mix(rgb{140, 40, 10}, k), fire*0.9)
			for x := 0; x < W; x++ {
				c.SetBG(x, y, ' ', "", sky.bg())
			}
		}

		// snow, then wind and rain, then ash
		want := W / 3 * (1 + int(heat*2))
		for len(snow) < want {
			snow = append(snow, flake{rng.Float64() * float64(W), rng.Float64() * float64(H), 0.1 + rng.Float64()*0.3})
		}
		snow = snow[:min(len(snow), want)]
		wind := heat * 0.9
		for i := range snow {
			f := &snow[i]
			f.y += f.v * (1 + 3*rain - 2*fire)
			f.x += (rng.Float64()-0.5)*0.3 + wind*(1-fire)
			if f.y >= float64(H) || f.x >= float64(W) {
				*f = flake{rng.Float64() * float64(W) * (1 - wind/2), 0, f.v}
			}
			ch, col := '·', rgb{200, 200, 230}
			switch {
			case fire > 0.5:
				ch, col = '·', rgb{110, 100, 95} // ash
			case rain > 0.5:
				ch, col = '╲', rgb{110, 150, 230}
				if wind < 0.5 {
					ch = '╎'
				}
			case f.v > 0.3:
				ch = '*'
			}
			c.Set(int(f.x), int(f.y), ch, col.fg())
		}

		// the tree, warming up from the bottom
		h := min(H-7, 22)
		if h < 4 {
			h = 4
		}
		cx, top := W/2+dx, 2
		var spots []spot
		pick := rand.New(rand.NewSource(int64(h)))
		for i := 0; i < h; i++ {
			w := i*2 + 1
			low := float64(i) / float64(h) // 0 at the top, 1 at the bottom
			for j := 0; j < w; j++ {
				x := cx - i + j
				g := float64(90 + (i*7+j*13)%80)
				col := rgb{20, g, 40}.mix(rgb{200, g * 0.8, 20}, warm*(0.3+0.7*low))
				ch := '*'
				if j == 0 {
					ch = '/'
				} else if j == w-1 {
					ch = '\\'
				}
				c.Set(x, top+i, ch, col.fg())
				if j > 0 && j < w-1 && pick.Intn(4) == 0 {
					spots = append(spots, spot{x, top + i})
				}
			}
		}
		for i := 0; i < 2; i++ {
			c.Text(cx-1, top+h+i, "|||", Brown)
		}
		c.Text(cx-4, top+h+2, "\\_______/", Brown)
		stars := []rune("★✦✶✸")
		spin := 1 + int(heat*6) // the hotter, the faster it spins
		star := Yellow
		if frame%10 < 5 {
			star = Bold(RGB(255, 255, 160))
		}
		c.Set(cx, top-1, stars[frame*spin/6%len(stars)], star)

		// one bauble per minute of uptime; shuffled positions so it fills up evenly
		r := rand.New(rand.NewSource(7))
		r.Shuffle(len(spots), func(i, j int) { spots[i], spots[j] = spots[j], spots[i] })
		n := min(minutes, len(spots))
		if len(lit) != len(spots) {
			lit = make([]bool, len(spots))
		}
		// blink probability grows with the heat: calm server = calm tree
		p := 0.03 + math.Min(heat, 1.5)*0.45
		for i := 0; i < n; i++ {
			if rng.Float64() < p {
				lit[i] = !lit[i]
			}
			col := palette[i%len(palette)]
			ch := 'o'
			if lit[i] {
				col = Bold(col)
				ch = '●'
			}
			c.Set(spots[i].x, spots[i].y, ch, col)
		}

		// fire: flames from the bottom of the tree, embers flying, smoke above
		if fire > 0 {
			fh := 1 + int(fire*float64(h)*0.6) // the flames climb the tree
			base := top + h + 1
			for y := 0; y < fh; y++ {
				row := base - y
				half := h - (h - 1 - (row - top)) // half-width of the tree at this row
				if row > top+h-1 {
					half = h
				}
				for x := cx - half; x <= cx+half; x++ {
					if rng.Float64() > 0.75-0.5*float64(y)/float64(fh) {
						continue
					}
					flames := []rune("▲^*(')")
					hot := rng.Float64()
					col := rgb{255, 220, 80}.mix(rgb{255, 90, 10}, hot).mix(rgb{180, 20, 10}, float64(y)/float64(fh))
					c.Set(x, row, flames[rng.Intn(len(flames))], Bold(col.fg()))
				}
			}
			for i := 0; i < int(fire*4); i++ {
				embers = append(embers, particle{float64(cx) + (rng.Float64()-0.5)*float64(h)*1.6, float64(base - rng.Intn(fh+1)), (rng.Float64() - 0.5) * 0.6, -0.3 - rng.Float64()*0.5, 0})
			}
			if frame%2 == 0 {
				smoke = append(smoke, particle{float64(cx) + (rng.Float64()-0.5)*4, float64(top - 1), 0.2 + rng.Float64()*0.3, -0.25, 0})
			}
		}
		keptE := embers[:0]
		for _, e := range embers {
			e.x += e.vx
			e.y += e.vy
			e.age++
			if e.age < 25 && e.y > 0 {
				keptE = append(keptE, e)
				col := rgb{255, 200, 60}.mix(rgb{160, 30, 10}, e.age/25)
				c.Set(int(e.x), int(e.y), '•', col.fg())
			}
		}
		embers = keptE
		keptS := smoke[:0]
		for _, s := range smoke {
			s.x += s.vx
			s.y += s.vy
			s.age++
			if s.age < 40 && s.y > 0 {
				keptS = append(keptS, s)
				g := int(140 - s.age*2)
				c.Set(int(s.x), int(s.y), []rune("@Oo~·")[int(s.age)/9%5], RGB(g, g, g))
			}
		}
		smoke = keptS

		// the thermometer, on the right
		if W > 50 {
			tx, ty, th := W-6, 3, H-9
			for y := 0; y < th; y++ {
				c.Text(tx, ty+y, "│ │", RGB(180, 180, 190))
			}
			c.Text(tx, ty-1, "╭─╮", RGB(180, 180, 190))
			c.Text(tx-1, ty+th, "(███)", RGB(220, 40, 40))
			level := int(math.Min(heat/1.2, 1) * float64(th))
			for y := 0; y < level; y++ {
				k := float64(y) / float64(th)
				col := rgb{60, 200, 90}.mix(rgb{240, 200, 50}, k*2).mix(rgb{240, 40, 40}, (k-0.5)*2)
				c.Set(tx+1, ty+th-1-y, '█', col.fg())
			}
			c.Text(tx-2, ty+th+1, fmt.Sprintf("CPU%3.0f%%", cpu*100), White)
		}

		days, rest := hours/24, up-time.Duration(hours/24)*24*time.Hour
		mood := "calme 😴"
		switch {
		case fire > 0.3:
			mood = "EN FEU 🔥"
		case warm > 0.4:
			mood = "ça chauffe 🌡"
		case heat > 0.2:
			mood = "tranquille"
		}
		info := fmt.Sprintf(" up %dd %s · load %.2f %.2f %.2f · %d/%d baubles · %s ", days,
			rest.Truncate(time.Second), load[0], load[1], load[2], n, len(spots), mood)
		c.Text(max(0, (W-StrWidth(info))/2), H-2, info, White)
		if minutes > len(spots) {
			c.Text(max(0, (W-30)/2), H-1, "tree full — maybe reboot? 🎄", Grey)
		}
		c.Render(t.Out)
	}
}
