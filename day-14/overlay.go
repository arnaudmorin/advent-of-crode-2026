package main

// overlay.go — medor --overlay: your shell runs in a PTY, its output goes into a
// virtual terminal (vt10x) drawn on the top of the screen, and Médor walks in a
// little street at the bottom, while you work.

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/creack/pty"
	"github.com/hinshun/vt10x"
)

const sceneH = 8 // sky, 5 rows of dog, curb, sidewalk

// walker is Médor's little brain, for the overlay.
type walker struct {
	x, dir, speed float64
	state         int
	until         time.Time
	poops         []int
	bubble        string
	bubbleUntil   time.Time
	hearts        int
	picked        int
}

func (d *walker) say(s string, t time.Duration) { d.bubble, d.bubbleUntil = s, time.Now().Add(t) }

func (d *walker) step(W int) {
	now := time.Now()
	switch d.state {
	case walking:
		d.x += d.dir * d.speed
		if d.x < 1 || d.x > float64(W-dogW-1) {
			d.dir = -d.dir
			d.x = math.Max(1, math.Min(d.x, float64(W-dogW-1)))
		}
		if now.After(d.until) {
			switch r := rand.Intn(10); {
			case r < 3:
				d.state, d.until = sniffing, now.Add(2*time.Second)
				d.say("sniff sniff", 2*time.Second)
			case r < 5:
				d.state, d.until = sitting, now.Add(3*time.Second)
			case r < 7:
				d.state, d.until = squatting, now.Add(2500*time.Millisecond)
				d.say("…", 2*time.Second)
			default:
				d.dir = []float64{-1, 1}[rand.Intn(2)]
				d.speed = 0.3 + rand.Float64()*0.4
				d.until = now.Add(time.Duration(3+rand.Intn(6)) * time.Second)
			}
		}
	case sitting, sniffing:
		if now.After(d.until) {
			d.state, d.until = walking, now.Add(time.Duration(3+rand.Intn(5))*time.Second)
		}
	case squatting:
		if now.After(d.until) {
			px := int(d.x) + 1
			if d.dir < 0 {
				px = int(d.x) + dogW - 3
			}
			d.poops = append(d.poops, px)
			d.state, d.until = walking, now.Add(time.Duration(4+rand.Intn(6))*time.Second)
			d.say("ouf.", 1500*time.Millisecond)
		}
	}
}

// pickUp: Ctrl-] — you are a responsible owner.
func (d *walker) pickUp() {
	if len(d.poops) == 0 {
		d.say("?", time.Second)
		return
	}
	d.picked += len(d.poops)
	d.poops = nil
	d.hearts = 15
	d.say("merci ! ♥", 2*time.Second)
}

func (d *walker) draw(c *Canvas, top, W, frame int, poo string) {
	// sky, curb and sidewalk
	for y := 0; y < sceneH; y++ {
		for x := 0; x < W; x++ {
			switch {
			case y < sceneH-2:
				k := float64(y) / float64(sceneH)
				c.SetBG(x, top+y, ' ', "", BgRGB(int(120+60*k), int(175+40*k), 235))
			case y == sceneH-2:
				c.SetBG(x, top+y, '▔', RGB(110, 110, 115), BgRGB(170, 165, 160))
			default:
				ch := ' '
				if (x+frame/40)%9 == 0 {
					ch = '·'
				}
				c.SetBG(x, top+y, ch, RGB(130, 125, 120), BgRGB(170, 165, 160))
			}
		}
	}
	ground := top + sceneH - 3
	// a lamppost and a tree, for the dog
	if W > 40 {
		drawScenery(c, W, ground)
	}
	for _, p := range d.poops {
		c.Text(p, ground, poo, Brown)
	}
	drawDog(c, int(d.x), ground, d.state, frame, d.dir)
	dy := ground - 4
	if d.hearts > 0 {
		d.hearts--
		c.Text(int(d.x)+dogW/2, max(top, dy-(15-d.hearts)/5), "♥", Bold(Red))
	}
	if time.Now().Before(d.bubbleUntil) {
		bx := int(d.x) + dogW
		if d.dir < 0 {
			bx = int(d.x) - StrWidth(d.bubble) - 3
		}
		c.Text(max(0, bx), top+1, "("+d.bubble+")", Bold(RGB(40, 40, 60)))
	}
	status := fmt.Sprintf("🐕 Médor · %d 💩 on the sidewalk · %d picked up · Ctrl-] pick up", len(d.poops), d.picked)
	if len(d.poops) >= 6 {
		status = "😠 Le voisin n'est pas content ! " + status
	}
	c.Text(max(0, W-StrWidth(status)-1), top+sceneH-1, status, RGB(60, 60, 60))
}

func sgr(col vt10x.Color, fg bool) string {
	switch {
	case col >= vt10x.DefaultFG:
		return ""
	case col < 8:
		if fg {
			return strconv.Itoa(30 + int(col))
		}
		return strconv.Itoa(40 + int(col))
	case col < 16:
		if fg {
			return strconv.Itoa(90 + int(col) - 8)
		}
		return strconv.Itoa(100 + int(col) - 8)
	case col < 256:
		if fg {
			return "38;5;" + strconv.Itoa(int(col))
		}
		return "48;5;" + strconv.Itoa(int(col))
	}
	if fg {
		return RGB(int(col>>16)&255, int(col>>8)&255, int(col)&255)
	}
	return BgRGB(int(col>>16)&255, int(col>>8)&255, int(col)&255)
}

// walkies runs your shell (or args) above, and Médor below.
func walkies(poo string, args []string) {
	if len(args) == 0 {
		sh := os.Getenv("SHELL")
		if sh == "" {
			sh = "/bin/sh"
		}
		args = []string{sh}
	}
	var old syscall.Termios
	if err := ioctl(0, syscall.TCGETS, unsafe.Pointer(&old)); err != nil {
		fmt.Fprintln(os.Stderr, "médor needs a terminal")
		os.Exit(1)
	}
	W, H := termSize()
	shellH := func(h int) int { return max(3, h-sceneH) }

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "MEDOR=1")
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(W), Rows: uint16(shellH(H))})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer ptmx.Close()
	vt := vt10x.New(vt10x.WithWriter(ptmx), vt10x.WithSize(W, shellH(H)))

	raw := old
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN], raw.Cc[syscall.VTIME] = 1, 0
	ioctl(0, syscall.TCSETS, unsafe.Pointer(&raw))
	os.Stdout.WriteString("\x1b[?1049h\x1b[2J")
	defer func() {
		os.Stdout.WriteString("\x1b[0m\x1b[?25h\x1b[?1049l")
		ioctl(0, syscall.TCSETS, unsafe.Pointer(&old))
		fmt.Println("🐕 Médor rentre à la maison. Ramassez derrière lui !")
	}()

	var mu sync.Mutex
	dog := &walker{x: 5, dir: 1, speed: 0.4, until: time.Now().Add(3 * time.Second)}
	dirty := make(chan struct{}, 1)
	poke := func() {
		select {
		case dirty <- struct{}{}:
		default:
		}
	}
	done := make(chan struct{})
	go func() { // shell output → virtual terminal
		buf := make([]byte, 32*1024)
		pending := 0 // bytes of a UTF-8 character cut in half by the previous read
		for {
			n, err := ptmx.Read(buf[pending:])
			if n > 0 {
				data := buf[:pending+n]
				used, _ := vt.Write(data)
				pending = copy(buf, data[used:])
				poke()
			}
			if err != nil {
				close(done)
				return
			}
		}
	}()
	go func() { // keyboard → shell, except Ctrl-] which is for the dog
		buf := make([]byte, 1024)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				ptmx.Close()
				return
			}
			b := buf[:n]
			if bytes.IndexByte(b, 0x1d) >= 0 {
				mu.Lock()
				dog.pickUp()
				mu.Unlock()
				b = bytes.ReplaceAll(b, []byte{0x1d}, nil)
			}
			ptmx.Write(b)
		}
	}()
	sig := make(chan os.Signal, 2)
	signal.Notify(sig, syscall.SIGWINCH)
	go func() {
		for range sig {
			w, h := termSize()
			mu.Lock()
			W, H = w, h
			mu.Unlock()
			pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(w), Rows: uint16(shellH(h))})
			vt.Resize(w, shellH(h))
			poke()
		}
	}()

	out := bufio.NewWriterSize(os.Stdout, 1<<17)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	frame := 0
	for {
		select {
		case <-done:
			cmd.Wait()
			return
		case <-dirty:
			time.Sleep(5 * time.Millisecond) // let bursts of output settle
		case <-tick.C:
			frame++
			mu.Lock()
			dog.step(W)
			mu.Unlock()
		}
		mu.Lock()
		w, h := W, H
		mu.Unlock()
		c := NewCanvas(w, h)
		vt.Lock()
		cols, rows := vt.Size()
		for y := 0; y < rows && y < h; y++ {
			for x := 0; x < cols && x < w; x++ {
				g := vt.Cell(x, y)
				ch := g.Char
				if ch == 0 {
					ch = ' '
				}
				fg, bg := sgr(g.FG, true), sgr(g.BG, false)
				if g.FG == vt10x.DefaultBG && g.BG == vt10x.DefaultFG {
					fg, bg = "7", "" // reverse video on default colors
				}
				if g.Mode&4 != 0 {
					fg = "1;" + fg
				}
				if g.Mode&2 != 0 {
					fg = "4;" + fg
				}
				if x > 0 && RuneWidth(c.Get(x-1, y).R) == 2 && c.Get(x, y).R == 0 {
					continue // the second column of an emoji: the emulator put the next character here, the screen can't show it
				}
				c.SetBG(x, y, ch, fg, bg)
			}
		}
		cur := vt.Cursor()
		visible := vt.CursorVisible()
		vt.Unlock()
		mu.Lock()
		dog.draw(c, shellH(h), w, frame, poo)
		mu.Unlock()
		c.Render(out)
		out.WriteString(fmt.Sprintf("\x1b[%d;%dH", cur.Y+1, cur.X+1))
		if visible {
			out.WriteString("\x1b[?25h")
		} else {
			out.WriteString("\x1b[?25l")
		}
		out.Flush()
	}
}
