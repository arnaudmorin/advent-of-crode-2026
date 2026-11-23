// rm-rf-roulette: Russian roulette with rm -rf, played on a fake prod in a throwaway tmpdir.
// Safe: it only ever deletes the directory it created itself.
package main

import (
	"fmt"
	"io/fs"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Overridable at build time: -ldflags "-X main.maxDuration=3m"
var maxDuration = ""

var fakeProd = []string{
	"etc/nginx/nginx.conf", "etc/nginx/sites-enabled/prod.conf", "etc/ssl/private/wildcard.key",
	"var/lib/mysql/clients.ibd", "var/lib/mysql/factures.ibd", "var/lib/mysql/ibdata1",
	"var/www/html/index.php", "var/www/html/wp-config.php", "var/www/html/legacy/do_not_touch.pl",
	"home/admin/.ssh/authorized_keys", "home/admin/passwords.txt", "home/admin/todo-backup.txt",
	"opt/app/app.jar", "opt/app/config.yml", "srv/backups/backup-2019.tar.gz",
	"root/.bash_history", "usr/local/bin/deploy.sh", "usr/local/bin/fix-prod-vite.sh",
}

func makeProd() (string, []string, error) {
	dir, err := os.MkdirTemp("", "rm-rf-roulette-")
	if err != nil {
		return "", nil, err
	}
	for _, f := range fakeProd {
		p := filepath.Join(dir, "prod", f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("very important production data, do not delete\n"), 0o644)
	}
	return dir, listFiles(dir), nil
}

func listFiles(dir string) []string {
	var files []string
	filepath.WalkDir(filepath.Join(dir, "prod"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			files = append(files, rel)
		}
		return nil
	})
	sort.Strings(files)
	return files
}

// ---------------------------------------------------------------- the prod, as `tree` prints it

type treeLine struct {
	text, path string // path is set for files
	dir        bool
}

func tree(files []string) []treeLine {
	type node struct {
		kids map[string]*node
		path string
	}
	root := &node{kids: map[string]*node{}}
	for _, f := range files {
		n := root
		parts := strings.Split(strings.TrimPrefix(f, "prod/"), "/")
		for i, p := range parts {
			if n.kids[p] == nil {
				n.kids[p] = &node{kids: map[string]*node{}}
			}
			n = n.kids[p]
			if i == len(parts)-1 {
				n.path = f
			}
		}
	}
	out := []treeLine{{text: "prod/", dir: true}}
	var walk func(n *node, prefix string)
	walk = func(n *node, prefix string) {
		names := make([]string, 0, len(n.kids))
		for k := range n.kids {
			names = append(names, k)
		}
		sort.Strings(names)
		for i, name := range names {
			k := n.kids[name]
			branch, next := "├── ", "│   "
			if i == len(names)-1 {
				branch, next = "└── ", "    "
			}
			if len(k.kids) > 0 {
				out = append(out, treeLine{text: prefix + branch + name + "/", dir: true})
				walk(k, prefix+next)
			} else {
				out = append(out, treeLine{text: prefix + branch + name, path: k.path})
			}
		}
	}
	walk(root, "")
	return out
}

func fileColor(name string) string {
	switch {
	case strings.HasSuffix(name, ".key"), strings.Contains(name, "password"), strings.Contains(name, "authorized_keys"):
		return RGB(255, 120, 120)
	case strings.HasSuffix(name, ".ibd"), strings.HasSuffix(name, "ibdata1"):
		return RGB(240, 200, 90)
	case strings.HasSuffix(name, ".sh"), strings.HasSuffix(name, ".pl"):
		return RGB(120, 230, 120)
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".jar"):
		return RGB(230, 120, 230)
	}
	return RGB(210, 210, 220)
}

// ---------------------------------------------------------------- the cylinder, in half-block pixels

type rgb struct{ r, g, b float64 }

func (a rgb) mix(b rgb, t float64) rgb {
	t = math.Max(0, math.Min(1, t))
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

// drawCylinder draws the revolver cylinder seen from the front, rotated by angle (radians).
// R is the radius in pixels; a pixel is one column wide and half a row tall.
// bullet is the chamber holding the round, shown only when reveal is true.
func drawCylinder(c *Canvas, cx, cy, R int, angle float64, bullet int, reveal bool) {
	fr := float64(R)
	cr := fr * 0.23 // chamber radius
	pixel := func(px, py float64) rgb {
		d := math.Hypot(px, py)
		// brushed steel, lit from the top left, darker on the rim
		light := 0.5 - (px+py)/(fr*3.2)
		steel := rgb{95, 100, 110}.mix(rgb{205, 210, 220}, light)
		steel = steel.mix(rgb{40, 42, 48}, math.Pow(d/fr, 6))
		if d > fr-1.2 {
			steel = steel.mix(rgb{25, 25, 30}, 0.6)
		}
		// the flutes between the chambers, on the rim
		for k := 0; k < 6; k++ {
			a := angle + (float64(k)+0.5)*math.Pi/3 - math.Pi/2
			fx, fy := px-math.Cos(a)*fr*0.98, py-math.Sin(a)*fr*0.98
			if math.Hypot(fx, fy) < fr*0.16 {
				return rgb{30, 32, 38}.mix(steel, 0.25)
			}
		}
		// the chambers
		for k := 0; k < 6; k++ {
			a := angle + float64(k)*math.Pi/3 - math.Pi/2
			hx, hy := px-math.Cos(a)*fr*0.56, py-math.Sin(a)*fr*0.56
			hd := math.Hypot(hx, hy)
			if hd < cr {
				if reveal && k == bullet {
					if hd < cr*0.38 { // the primer
						return rgb{200, 170, 150}.mix(rgb{120, 90, 70}, hd/(cr*0.38))
					}
					return rgb{245, 205, 90}.mix(rgb{150, 100, 20}, (hx+hy)/(cr*2)+0.5) // brass
				}
				return rgb{8, 8, 10}.mix(rgb{45, 45, 52}, (hy/cr+1)/2*0.6) // an empty hole
			}
			if hd < cr+1.1 {
				return steel.mix(rgb{240, 240, 250}, 0.25) // chamber rim
			}
		}
		// the center pin
		if d < fr*0.12 {
			return rgb{60, 62, 70}.mix(rgb{170, 175, 185}, 0.5-(px+py)/(fr*0.3))
		}
		return steel
	}
	for row := -R/2 - 1; row <= R/2+1; row++ {
		for col := -R - 1; col <= R+1; col++ {
			tx, ty, by := float64(col), float64(row*2), float64(row*2+1)
			tin, bin := math.Hypot(tx, ty) <= fr, math.Hypot(tx, by) <= fr
			switch { // outside the disk, the background stays
			case tin && bin:
				top, bot := pixel(tx, ty), pixel(tx, by)
				c.SetBG(cx+col, cy+row, '▀', RGB(int(top.r), int(top.g), int(top.b)), BgRGB(int(bot.r), int(bot.g), int(bot.b)))
			case tin:
				top := pixel(tx, ty)
				c.Set(cx+col, cy+row, '▀', RGB(int(top.r), int(top.g), int(top.b)))
			case bin:
				bot := pixel(tx, by)
				c.Set(cx+col, cy+row, '▄', RGB(int(bot.r), int(bot.g), int(bot.b)))
			}
		}
	}
}

// bigText writes s with the 5x7 font, each font pixel two columns wide.
func bigText(c *Canvas, x, y int, s, fg string) {
	for i, ch := range []rune(fold.Replace(strings.ToUpper(s))) {
		g, ok := font[ch]
		if !ok {
			continue
		}
		for gy, row := range g {
			for gx, p := range row {
				if p == '#' {
					c.Text(x+i*12+gx*2, y+gy, "██", fg)
				}
			}
		}
	}
}

func bigWidth(s string) int { return len([]rune(s))*12 - 2 }

type puff struct{ x, y, vx, vy, age float64 }

// ---------------------------------------------------------------- the game

func main() {
	dir, files, err := makeProd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer func() { os.RemoveAll(dir) }()  // the tmpdir is ours, and only ours
	OnExit = func() { os.RemoveAll(dir) } // even when the ssh session is cut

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
	lines := tree(files)
	removed := map[string]bool{}
	var term []string // what the fake terminal prints after the tree

	var (
		bullet    = rng.Intn(6)
		cur       = 0 // the chamber under the hammer
		clicks    = 0 // total survived clicks
		sinceSpin = 0
		state     = "spinning" // spinning, ready, cocking, click, bang, won
		angle     = 0.0        // displayed rotation
		spinVel   = 0.0
		stateAt   = time.Now()
		msg       = ""
		puffs     []puff
		confetti  []puff
		typed     = 0 // characters of the rm command typed so far
	)
	const rmCmd = "rm -rf --no-preserve-root /prod"
	spin := func() {
		bullet = rng.Intn(6)
		sinceSpin = 0
		spinVel = 0.9 + rng.Float64()*0.5
		state, stateAt = "spinning", time.Now()
		msg = "*brrrrrrrrrrrr*"
	}
	newGame := func() {
		os.RemoveAll(dir)
		dir, files, _ = makeProd()
		lines = tree(files)
		removed, term, typed, clicks, confetti = map[string]bool{}, nil, 0, 0, nil
		spin()
	}
	spin()
	tick := time.NewTicker(40 * time.Millisecond)
	frame := 0

	for {
		select {
		case k := <-t.Keys:
			if k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q' {
				return
			}
			switch {
			case k.R == 's' && (state == "ready" || state == "click"):
				spin()
			case k.R == 'r' && (state == "bang" || state == "won"):
				newGame()
			case (k.Kind == KeyEnter || k.R == ' ') && (state == "ready" || state == "click"):
				state, stateAt = "cocking", time.Now()
				msg = "…"
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case <-deadline:
			return
		case <-tick.C:
		}
		frame++
		since := time.Since(stateAt)

		// ---- the cylinder's physics
		target := -float64(cur) * math.Pi / 3
		switch state {
		case "spinning":
			angle += spinVel
			spinVel *= 0.955
			if spinVel < 0.06 {
				// land on the nearest chamber
				cur = ((int(math.Round(-angle/(math.Pi/3))) % 6) + 6) % 6
				state, stateAt = "ready", time.Now()
				msg = "The cylinder stops. Enter to pull the trigger."
			}
		default:
			// ease towards the chamber under the hammer
			diff := math.Remainder(target-angle, 2*math.Pi)
			angle += diff * 0.35
		}
		if state == "cocking" && since > 450*time.Millisecond { // the hammer falls
			if cur == bullet {
				state, stateAt = "bang", time.Now()
				msg = "💥 BANG!"
				term = append(term, "")
				for i := 0; i < 30; i++ {
					a := -math.Pi/2 + (rng.Float64()-0.5)*1.2
					s := 0.4 + rng.Float64()*1.2
					puffs = append(puffs, puff{0, 0, math.Cos(a) * s * 0.7, math.Sin(a) * s * 0.5, rng.Float64() * 5})
				}
			} else {
				clicks++
				sinceSpin++
				cur = (cur + 1) % 6
				state, stateAt = "click", time.Now()
				msg = fmt.Sprintf("*click* — you survived (%d/5).", clicks)
				if clicks == 5 {
					state = "won"
					msg = "🏆 Five clicks and still alive. Deploy approved for Friday 17:00. (r: replay · q: quit)"
					for i := 0; i < 150; i++ {
						confetti = append(confetti, puff{rng.Float64() * float64(t.W), -rng.Float64() * float64(t.H), (rng.Float64() - 0.5) * 0.4, 0.2 + rng.Float64()*0.4, float64(rng.Intn(6))})
					}
				}
			}
		}

		// ---- the deletion, for real, one file per frame, after the command is typed
		if state == "bang" && since > 1200*time.Millisecond {
			if typed < len(rmCmd) {
				typed += 2
			} else if len(files) > 0 {
				f := files[0]
				files = files[1:]
				p := filepath.Join(dir, f)
				if strings.HasPrefix(p, dir+string(os.PathSeparator)) {
					os.Remove(p)
				}
				removed[f] = true
				term = append(term, "removed '"+f+"'")
				if len(files) == 0 {
					os.RemoveAll(filepath.Join(dir, "prod"))
					term = append(term, "removed directory 'prod/'", "", "Your prod is gone. Good thing it lived in "+filepath.Dir(filepath.Join(dir, "x"))+".")
					msg = "💀 PROD IS GONE. r: new prod, new game · q: quit"
				}
			}
		}

		// ---- drawing
		W, H := t.W, t.H
		c := NewCanvas(W, H)
		bgc := rgb{14, 14, 20}
		if state == "bang" {
			switch {
			case since < 80*time.Millisecond:
				bgc = rgb{255, 255, 240}
			case since < 700*time.Millisecond:
				k := float64(since) / float64(700*time.Millisecond)
				bgc = rgb{200, 20, 20}.mix(rgb{40, 6, 8}, k)
			default:
				bgc = rgb{40, 6, 8}
			}
		}
		for y := 0; y < H; y++ {
			v := 1 - math.Abs(float64(y)/float64(H)-0.5)*0.6
			b := bgc.mix(rgb{0, 0, 0}, 1-v)
			for x := 0; x < W; x++ {
				c.SetBG(x, y, ' ', "", BgRGB(int(b.r), int(b.g), int(b.b)))
			}
		}
		// the screen shakes after a bang
		dx, dy := 0, 0
		if state == "bang" && since < 900*time.Millisecond {
			dx, dy = rng.Intn(5)-2, rng.Intn(3)-1
		}

		c.Text(2+dx, 1+dy, "🔫 rm -rf roulette", Bold(RGB(255, 90, 90)))
		c.Text(2+dx, 2+dy, "one bullet · six chambers · one fake prod", RGB(140, 140, 150))

		// the cylinder
		R := max(8, min(17, H-12, (W-50)/2))
		cx, cy := 4+R+dx, 5+R/2+2+dy
		reveal := state == "bang" || state == "won"
		drawCylinder(c, cx, cy, R, angle, bullet, reveal)
		// the hammer, above the top chamber
		hy := cy - R/2 - 3
		hammer := []string{" ▄█▄ ", "  █  "}
		hcol := RGB(150, 155, 165)
		if state == "cocking" {
			hy--
			hcol = Bold(RGB(220, 220, 230))
		}
		for i, l := range hammer {
			c.Text(cx-2, hy+i, l, hcol)
		}
		c.Text(cx-1, cy-R/2-1, "▼", Bold(RGB(255, 200, 80)))
		// smoke from the barrel
		kept := puffs[:0]
		for _, p := range puffs {
			p.x += p.vx
			p.y += p.vy * 0.4
			p.vy *= 0.97
			p.vx *= 0.97
			p.age += 1
			if p.age < 45 {
				kept = append(kept, p)
				g := 230 - int(p.age)*4
				sx, sy := cx+int(p.x), cy-R/2-2+int(p.y)
				if c.Get(sx, sy).R == ' ' { // smoke goes around the text
					c.Set(sx, sy, []rune("@Oo°·")[min(4, int(p.age)/9)], RGB(g, g, g))
				}
			}
		}
		puffs = kept
		if state == "bang" && since < 300*time.Millisecond { // muzzle flash
			c.Text(cx-3, cy-R/2-2, "\\|/", Bold(RGB(255, 240, 120)))
			c.Text(cx-4, cy-R/2-3, "--*--", Bold(RGB(255, 200, 60)))
		}

		// odds and heartbeat, under the cylinder
		iy := cy + R/2 + 3
		left := 6 - sinceSpin
		odds := 1.0 / float64(left)
		if iy < H-3 {
			label := fmt.Sprintf("next pull: 1 in %d (%2.0f%%)", left, odds*100)
			if state == "bang" {
				label = fmt.Sprintf("it was the one: 1 in %d", left)
			}
			c.Text(2+dx, iy, label, White)
			bw := 2*R + 2 - len(label) - 1
			n := int(math.Round(odds * float64(bw)))
			oc := rgb{80, 200, 100}.mix(rgb{240, 60, 60}, (odds-1.0/6)/(1-1.0/6))
			col := RGB(int(oc.r), int(oc.g), int(oc.b))
			c.Text(3+len(label)+dx, iy, strings.Repeat("█", n), col)
			c.Text(3+len(label)+n+dx, iy, strings.Repeat("░", bw-n), RGB(60, 60, 70))
			bpm := 70 + clicks*22 + sinceSpin*8
			if state == "bang" {
				bpm = 0
			}
			beat := bpm > 0 && float64(time.Now().UnixMilli()%int64(60000/max(bpm, 1)))/float64(60000/max(bpm, 1)) < 0.18
			heart := RGB(120, 40, 50)
			if beat {
				heart = Bold(RGB(255, 60, 80))
			}
			c.Text(2+dx, iy+1, "♥", heart)
			if bpm > 0 {
				c.Text(4+dx, iy+1, fmt.Sprintf("%d bpm", bpm), RGB(200, 160, 170))
			} else {
				c.Text(4+dx, iy+1, "flatline", RGB(200, 160, 170))
			}
			for i := 0; i < 5; i++ {
				dot, col := "○", RGB(90, 90, 100)
				if i < clicks {
					dot, col = "●", Bold(RGB(120, 230, 140))
				}
				c.Text(16+i*2+dx, iy+1, dot, col)
			}
		}

		// the fake terminal window
		px := max(cx+R+4, 46)
		pw := W - px - 2
		ph := H - 5
		py := 2
		if pw > 30 {
			border := RGB(70, 72, 85)
			if state == "bang" && frame%4 < 2 && since < 2*time.Second {
				border = Bold(RGB(255, 60, 60))
			}
			for y := py; y < py+ph; y++ {
				for x := px; x < px+pw; x++ {
					c.SetBG(x, y, ' ', "", BgRGB(22, 22, 30))
				}
			}
			for x := px; x < px+pw; x++ {
				c.SetBG(x, py, ' ', "", BgRGB(45, 46, 58))
				c.Set(x, py+ph-1, '▁', border)
			}
			c.Text(px+1, py, "●", RGB(255, 95, 86))
			c.Text(px+3, py, "●", RGB(255, 189, 46))
			c.Text(px+5, py, "●", RGB(39, 201, 63))
			title := "root@prod-01: ~"
			c.Text(px+(pw-len(title))/2, py, title, RGB(200, 200, 210))
			prompt := func(y int, cmd string, cursor bool) {
				x := px + 1
				x += c.Text(x, y, "root@prod-01", Bold(RGB(255, 90, 90)))
				x += c.Text(x, y, ":", White)
				x += c.Text(x, y, "~", Bold(RGB(100, 150, 255)))
				x += c.Text(x, y, "# ", White)
				x += c.Text(x, y, cmd, White)
				if cursor && frame%12 < 6 {
					c.SetBG(x, y, ' ', "", BgRGB(220, 220, 220))
				}
			}
			var out []func(y int)
			out = append(out, func(y int) { prompt(y, "tree prod", false) })
			for _, l := range lines {
				l := l
				out = append(out, func(y int) {
					col := fileColor(l.text)
					if l.dir {
						col = Bold(RGB(100, 150, 255))
					}
					// the branches in grey, the name in color
					i := strings.LastIndexAny(l.text, "─ ")
					branch, name := l.text[:i+1], l.text[i+1:]
					if !strings.Contains(l.text, "─") {
						branch, name = "", l.text
					}
					x := px + 1 + c.Text(px+1, y, branch, RGB(90, 90, 105))
					if l.path != "" && removed[l.path] {
						col = "9;" + RGB(150, 50, 50) // struck through
					}
					c.Text(x, y, name, col)
				})
			}
			ndirs, nfiles := -1, 0
			for _, l := range lines {
				if l.dir {
					ndirs++
				} else {
					nfiles++
				}
			}
			out = append(out, func(y int) {
				c.Text(px+1, y, fmt.Sprintf("%d directories, %d files", ndirs, nfiles), RGB(150, 150, 160))
			})
			if state == "bang" && since > 1200*time.Millisecond {
				out = append(out, func(y int) { prompt(y, rmCmd[:min(typed, len(rmCmd))], typed < len(rmCmd)) })
				for _, l := range term[1:] {
					l := l
					out = append(out, func(y int) {
						col := RGB(255, 110, 110)
						if strings.HasPrefix(l, "Your prod") {
							col = Bold(RGB(255, 220, 120))
						}
						c.Text(px+1, y, l, col)
					})
				}
				if len(files) == 0 {
					out = append(out, func(y int) { prompt(y, "", true) })
				}
			} else {
				out = append(out, func(y int) { prompt(y, "", true) })
			}
			// keep the bottom of the terminal visible, like a real one scrolls
			rows := ph - 2
			start := max(0, len(out)-rows)
			for i, f := range out[start:] {
				f(py + 1 + i)
			}
		}

		// big words
		switch {
		case state == "bang" && since < 1600*time.Millisecond:
			bigText(c, (W-bigWidth("BANG!"))/2+dx, H/2-4+dy, "BANG!", Bold(RGB(255, 230, 90)))
		case state == "click" && since < 600*time.Millisecond:
			bigText(c, (W-bigWidth("CLICK"))/2, H/2-4, "CLICK", Bold(RGB(200, 210, 220)))
		case state == "won":
			bigText(c, (W-bigWidth("ALIVE"))/2, H/2-4, "ALIVE", Bold(RGB(120, 240, 140)))
		}
		// confetti
		cols := []string{Red, Yellow, Blue, Pink, Green, Cyan}
		for i := range confetti {
			p := &confetti[i]
			p.x += p.vx + math.Sin(p.y/3)*0.2
			p.y += p.vy
			if p.y >= float64(H) {
				p.y = 0
			}
			if p.y >= 0 {
				c.Set(int(p.x), int(p.y), []rune("▪▴◆●✦")[int(p.age)%5], Bold(cols[int(p.age)%len(cols)]))
			}
		}

		// status line
		help := "Enter pull · s spin · q chicken out"
		if state == "bang" || state == "won" {
			help = "r new prod · q quit"
		}
		c.Text(2, H-2, msg, Bold(White))
		c.Text(W-len(help)-2, H-1, help, RGB(130, 130, 140))
		c.Render(t.Out)
	}
}
