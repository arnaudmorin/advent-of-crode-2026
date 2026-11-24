// noc.go — the calendar's bonus: a festive NOC wall. The uptime tree, the server
// aquarium, the live logs and the vital signs, on one screen. ssh-advent -noc, or ssh noc@ip.
package main

import (
	"bufio"
	"context"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type rect struct{ x, y, w, h int }

func panel(c *Canvas, r rect, title, col string) {
	for x := r.x; x < r.x+r.w; x++ {
		c.Set(x, r.y, '─', col)
		c.Set(x, r.y+r.h-1, '─', col)
	}
	for y := r.y; y < r.y+r.h; y++ {
		c.Set(r.x, y, '│', col)
		c.Set(r.x+r.w-1, y, '│', col)
	}
	c.Set(r.x, r.y, '╭', col)
	c.Set(r.x+r.w-1, r.y, '╮', col)
	c.Set(r.x, r.y+r.h-1, '╰', col)
	c.Set(r.x+r.w-1, r.y+r.h-1, '╯', col)
	c.Text(r.x+2, r.y, " "+title+" ", Bold(col))
}

// ---------------------------------------------------------------- vital signs

func readUptime() time.Duration {
	b, _ := os.ReadFile("/proc/uptime")
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return time.Duration(v) * time.Second
}

func readLoad() [3]float64 {
	var l [3]float64
	b, _ := os.ReadFile("/proc/loadavg")
	for i, f := range strings.Fields(string(b)) {
		if i < 3 {
			l[i], _ = strconv.ParseFloat(f, 64)
		}
	}
	return l
}

func readMem() (used, total float64) {
	b, _ := os.ReadFile("/proc/meminfo")
	m := map[string]float64{}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) >= 2 {
			v, _ := strconv.ParseFloat(f[1], 64)
			m[strings.TrimSuffix(f[0], ":")] = v
		}
	}
	return (m["MemTotal"] - m["MemAvailable"]) / 1048576, m["MemTotal"] / 1048576
}

func readDisk() (used, total float64) {
	var s syscall.Statfs_t
	if syscall.Statfs("/", &s) != nil {
		return 0, 0
	}
	t := float64(s.Blocks) * float64(s.Bsize) / (1 << 30)
	f := float64(s.Bavail) * float64(s.Bsize) / (1 << 30)
	return t - f, t
}

func sshSessions() int {
	out, err := exec.Command("who").Output()
	if err != nil {
		return 0
	}
	return len(strings.Split(strings.TrimSpace(string(out)), "\n"))
}

func gauge(c *Canvas, x, y, w int, frac float64, label string) {
	n := int(math.Round(math.Max(0, math.Min(1, frac)) * float64(w)))
	col := Green
	if frac > 0.7 {
		col = Yellow
	}
	if frac > 0.9 {
		col = Red
	}
	c.Text(x, y, label, White)
	c.Text(x+12, y, strings.Repeat("█", n), col)
	c.Text(x+12+n, y, strings.Repeat("░", w-n), RGB(60, 60, 70))
}

// ---------------------------------------------------------------- logs

type logs struct {
	mu    sync.Mutex
	lines []string
}

func (l *logs) add(s string) {
	l.mu.Lock()
	l.lines = append(l.lines, s)
	if len(l.lines) > 200 {
		l.lines = l.lines[1:]
	}
	l.mu.Unlock()
}

func (l *logs) follow(cmdline string) {
	if cmdline != "" {
		cmd := exec.Command("sh", "-c", cmdline)
		if p, err := cmd.StdoutPipe(); err == nil && cmd.Start() == nil {
			sc := bufio.NewScanner(p)
			for sc.Scan() {
				l.add(sc.Text())
			}
		}
	}
	elves := []string{"elf-1", "elf-2", "rudolph", "sleigh-api", "gift-db", "chimney-lb", "north-pole-dns"}
	msgs := []string{"gift wrapped in 12ms", "chimney 4242 cleared for landing", "naughty list synced", "cookie cache hit", "reindeer heartbeat ok",
		"WARN sleigh overweight, retrying with 9 reindeer", "ERROR chimney too narrow on 12 rue de la Paix", "carrots stock at 12%", "ERROR it was DNS", "toy factory scaled to 1000 elves"}
	for {
		time.Sleep(time.Duration(300+rand.Intn(1500)) * time.Millisecond)
		l.add(fmt.Sprintf("%s %s: %s", time.Now().Format("15:04:05"), elves[rand.Intn(len(elves))], msgs[rand.Intn(len(msgs))]))
	}
}

// ---------------------------------------------------------------- fish

type fish struct {
	srv  Server
	x, y float64
	vx   float64
}

// runNOC shows the NOC wall until q.
func runNOC(mockCloud bool, logCmdline string) {
	mock, logCmd := &mockCloud, &logCmdline

	lg := &logs{}
	go lg.follow(*logCmd)
	var cloud *Cloud
	var fishMu sync.Mutex
	fishes := map[string]*fish{}
	var regionErrs map[string]error
	go func() {
		ctx := context.Background()
		c, err := NewCloud(ctx, *mock)
		if err != nil {
			lg.add("ERROR aquarium: " + err.Error())
			return
		}
		cloud = c
		for {
			servers, errs := c.AllServers(ctx)
			fishMu.Lock()
			regionErrs = errs
			seen := map[string]bool{}
			for _, s := range servers {
				seen[s.ID] = true
				if f, ok := fishes[s.ID]; ok {
					f.srv = s
				} else {
					fishes[s.ID] = &fish{srv: s, x: rand.Float64(), y: rand.Float64(), vx: (0.003 + rand.Float64()*0.006) * float64(1-2*rand.Intn(2))}
				}
			}
			for id := range fishes {
				if !seen[id] {
					delete(fishes, id)
				}
			}
			fishMu.Unlock()
			time.Sleep(60 * time.Second)
		}
	}()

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

	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		paris = time.Local
	}
	tick := time.NewTicker(100 * time.Millisecond)
	frame := 0
	var lit []bool
	sessions := sshSessions()
	species := []string{RGB(255, 140, 40), RGB(80, 220, 240), RGB(250, 230, 70), RGB(255, 110, 190), RGB(170, 120, 255), RGB(140, 240, 90)}

	for {
		select {
		case k := <-t.Keys:
			if k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q' {
				return
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case <-deadline:
			return
		case <-tick.C:
		}
		frame++
		if frame%50 == 0 {
			sessions = sshSessions()
		}
		W, H := t.W, t.H
		c := NewCanvas(W, H)
		c.Fill(BgRGB(8, 10, 18))

		// header: a garland and a countdown
		for x := 0; x < W; x++ {
			c.Set(x, 1, '~', RGB(40, 120, 50))
			if x%4 == 0 {
				cols := []string{Red, Yellow, Blue, Pink, Green}
				col := cols[(x/4+frame/3)%len(cols)]
				if (x/4+frame/3)%2 == 0 {
					col = Bold(col)
				}
				c.Set(x, 2, '●', col)
			}
		}
		now := time.Now().In(paris)
		xmas := time.Date(now.Year(), 12, 24, 23, 59, 59, 0, paris)
		var count string
		if now.After(xmas) && now.Before(xmas.Add(48*time.Hour)) {
			count = "🎅 IT'S CHRISTMAS! Change freeze in effect. Nobody touches prod."
		} else {
			if now.After(xmas) {
				xmas = xmas.AddDate(1, 0, 0)
			}
			d := xmas.Sub(now)
			count = fmt.Sprintf("Christmas in %dd %02dh %02dm %02ds", int(d.Hours())/24, int(d.Hours())%24, int(d.Minutes())%60, int(d.Seconds())%60)
		}
		title := "🎄 X M A S   N O C 🎄"
		c.Text((W-StrWidth(title))/2, 0, title, Bold(RGB(255, 215, 90)))
		c.Text(W-StrWidth(count)-1, 0, count, Bold(RGB(255, 180, 180)))
		c.Text(1, 0, now.Format("Mon 02 Jan 15:04:05"), Grey)

		top := 3
		leftW := max(30, W/3)
		bodyH := H - top
		upperH := bodyH * 3 / 5
		treeR := rect{0, top, leftW, upperH}
		aquaR := rect{leftW, top, W - leftW, upperH}
		statR := rect{0, top + upperH, leftW, bodyH - upperH}
		logR := rect{leftW, top + upperH, W - leftW, bodyH - upperH}

		// ---- the uptime tree
		panel(c, treeR, "uptime tree", RGB(80, 200, 100))
		up, load := readUptime(), readLoad()
		th := treeR.h - 4
		cx := treeR.x + treeR.w/2
		var spots [][2]int
		pick := rand.New(rand.NewSource(int64(th)))
		for i := 0; i < th; i++ {
			for j := 0; j < 2*i+1; j++ {
				x := cx - i + j
				c.Set(x, treeR.y+2+i, '*', RGB(20, 100+(i*7+j*13)%80, 40))
				if j > 0 && j < 2*i && pick.Intn(3) == 0 {
					spots = append(spots, [2]int{x, treeR.y + 2 + i})
				}
			}
		}
		c.Set(cx, treeR.y+1, '★', Bold(Yellow))
		c.Text(cx-1, treeR.y+2+th, "|||", Brown)
		if len(lit) != len(spots) {
			lit = make([]bool, len(spots))
		}
		stress := load[0] / float64(runtime.NumCPU())
		n := min(int(up.Minutes()), len(spots))
		bcols := []string{Red, Yellow, Blue, Pink, Orange, Cyan}
		for i := 0; i < n; i++ {
			if rand.Float64() < 0.03+math.Min(stress, 3)*0.3 {
				lit[i] = !lit[i]
			}
			ch, col := 'o', bcols[i%len(bcols)]
			if lit[i] {
				ch, col = '●', Bold(col)
			}
			c.Set(spots[i][0], spots[i][1], ch, col)
		}

		// ---- the aquarium
		fishMu.Lock()
		mode := ""
		if cloud != nil && cloud.Mock {
			mode = " [mock]"
		}
		panel(c, aquaR, fmt.Sprintf("nova aquarium · %d fish%s", len(fishes), mode), RGB(80, 170, 240))
		for y := aquaR.y + 1; y < aquaR.y+aquaR.h-1; y++ {
			k := float64(y-aquaR.y) / float64(aquaR.h)
			for x := aquaR.x + 1; x < aquaR.x+aquaR.w-1; x++ {
				c.SetBG(x, y, ' ', "", BgRGB(10, int(60-40*k), int(110-70*k)))
			}
		}
		if cloud != nil {
			for i, r := range cloud.Regions {
				label := r
				if _, bad := regionErrs[r]; bad {
					label += " (murky)"
				}
				c.Text(aquaR.x+2+i*12, aquaR.y+aquaR.h-2, label, RGB(150, 190, 230))
			}
		}
		for _, f := range fishes {
			f.x += f.vx
			if f.x < 0 || f.x > 1 {
				f.vx = -f.vx
				f.x = math.Max(0, math.Min(1, f.x))
			}
			sp := "><>"
			switch {
			case f.srv.VCPUs >= 8:
				sp = "><((((°>"
			case f.srv.VCPUs >= 4:
				sp = "><(((°>"
			case f.srv.VCPUs >= 2:
				sp = "><))°>"
			}
			col := Grey
			if cloud != nil {
				for i, r := range cloud.Regions {
					if r == f.srv.Region {
						col = species[i%len(species)]
					}
				}
			}
			fy := f.y
			switch f.srv.Status {
			case "ERROR":
				sp, col, fy = strings.ReplaceAll(sp, "°", "x"), Bold(Red), 0
			case "SHUTOFF":
				col, fy = Grey, 1
			}
			if f.vx < 0 {
				r := []rune(sp)
				for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
					r[i], r[j] = r[j], r[i]
				}
				sp = strings.NewReplacer(">", "<", "<", ">", "(", ")", ")", "(").Replace(string(r))
			}
			x := aquaR.x + 2 + int(f.x*float64(aquaR.w-12))
			y := aquaR.y + 1 + int(fy*float64(aquaR.h-4))
			c.Text(x, y, sp, col)
		}
		fishMu.Unlock()

		// ---- vital signs
		panel(c, statR, "vital signs", RGB(240, 200, 80))
		mu, mt := readMem()
		du, dt := readDisk()
		gw := statR.w - 16
		sy := statR.y + 1
		gauge(c, statR.x+2, sy, gw, load[0]/float64(runtime.NumCPU()), fmt.Sprintf("load %.2f", load[0]))
		if mt > 0 {
			gauge(c, statR.x+2, sy+1, gw, mu/mt, fmt.Sprintf("mem %.0f%%", 100*mu/mt))
		}
		if dt > 0 {
			gauge(c, statR.x+2, sy+2, gw, du/dt, fmt.Sprintf("disk %.0f%%", 100*du/dt))
		}
		host, _ := os.Hostname()
		c.Text(statR.x+2, sy+4, fmt.Sprintf("host     %s", host), White)
		c.Text(statR.x+2, sy+5, fmt.Sprintf("uptime   %s", up.Truncate(time.Minute)), White)
		c.Text(statR.x+2, sy+6, fmt.Sprintf("sessions %d connected 🎅", sessions), White)

		// ---- logs
		panel(c, logR, "north pole logs", RGB(200, 120, 255))
		lg.mu.Lock()
		rows := logR.h - 2
		for i, l := range lg.lines[max(0, len(lg.lines)-rows):] {
			col := RGB(150, 160, 180)
			low := strings.ToLower(l)
			if strings.Contains(low, "error") {
				col = Bold(Red)
			} else if strings.Contains(low, "warn") {
				col = Yellow
			}
			if r := []rune(l); len(r) > logR.w-4 {
				l = string(r[:logR.w-5]) + "…"
			}
			c.Text(logR.x+2, logR.y+1+i, l, col)
		}
		lg.mu.Unlock()
		c.Render(t.Out)
	}
}
