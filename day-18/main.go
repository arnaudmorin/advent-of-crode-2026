// pocket-fireworks: ssh sparks@ip — fireworks over a night city, in your terminal.
// Type a message and press Enter: it is written in sparks on the screen of
// everyone connected at that moment.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// Overridable at build time: -ldflags "-X main.maxDuration=2m"
var maxDuration = ""

// shared is an append-only file of messages, read by every session.
type shared struct {
	path string
	off  int64
}

func (s *shared) post(msg string) {
	os.MkdirAll(filepath.Dir(s.path), 0o1777)
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o666)
	if err != nil {
		return
	}
	defer f.Close()
	syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	f.WriteString(msg + "\n")
	if fi, err := f.Stat(); err == nil && fi.Size() > 1<<20 { // crade log rotation
		f.Truncate(0)
	}
}

// poll returns the messages posted since the last call.
func (s *shared) poll() []string {
	f, err := os.Open(s.path)
	if err != nil {
		if s.off < 0 {
			s.off = 0 // no file yet: no history to skip
		}
		return nil
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil
	}
	if s.off < 0 || fi.Size() < s.off { // first time: skip the history; truncated: restart
		s.off = fi.Size()
		return nil
	}
	f.Seek(s.off, io.SeekStart)
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		s.off += int64(len(sc.Bytes())) + 1
		if l := strings.TrimSpace(sc.Text()); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// screen renders the world with half blocks, only sending the cells that changed
// (a night sky is mostly static: that keeps ssh happy).
type screen struct {
	prev []uint64
	w, h int
}

func (sc *screen) draw(t *Term, wd *World, status string) {
	cols, rows := wd.W, wd.H/2
	if sc.w != cols || sc.h != rows {
		sc.prev, sc.w, sc.h = make([]uint64, cols*rows), cols, rows
		for i := range sc.prev {
			sc.prev[i] = ^uint64(0)
		}
		t.Out.WriteString("\x1b[0m\x1b[2J")
	}
	q := func(v byte) uint64 { return uint64(v &^ 3) } // quantize: fewer changes, same look
	out := t.Out
	lastY, lastX := -1, -1
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			i := ((2*y)*wd.W + x) * 4
			j := ((2*y+1)*wd.W + x) * 4
			key := q(wd.Pix[i])<<40 | q(wd.Pix[i+1])<<32 | q(wd.Pix[i+2])<<24 | q(wd.Pix[j])<<16 | q(wd.Pix[j+1])<<8 | q(wd.Pix[j+2])
			if sc.prev[y*cols+x] == key {
				continue
			}
			sc.prev[y*cols+x] = key
			if y != lastY || x != lastX {
				out.WriteString("\x1b[" + strconv.Itoa(y+1) + ";" + strconv.Itoa(x+1) + "H")
			}
			fmt.Fprintf(out, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀", wd.Pix[i]&^3, wd.Pix[i+1]&^3, wd.Pix[i+2]&^3, wd.Pix[j]&^3, wd.Pix[j+1]&^3, wd.Pix[j+2]&^3)
			lastY, lastX = y, x+1
		}
	}
	// the status line, over the last row
	out.WriteString("\x1b[" + strconv.Itoa(rows+1) + ";1H\x1b[0m\x1b[38;2;200;200;220;48;2;10;10;16m\x1b[2K" + status)
	out.WriteString("\x1b[0m")
	out.Flush()
}

func main() {
	msg := flag.String("m", os.Getenv("POCKET_FIREWORKS_MESSAGE"), "message written in sparks when you arrive")
	board := flag.String("shared", envOr("POCKET_FIREWORKS_SHARED", "/var/tmp/pocket-fireworks/messages"), "file shared by all sessions")
	flag.Parse()
	if *msg == "" {
		*msg = "Joyeux Noël"
	}

	t, err := OpenTerm(false)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer t.Close()
	var deadline <-chan time.Time
	if d, err := time.ParseDuration(maxDuration); err == nil && d > 0 {
		deadline = time.After(d - 6*time.Second) // keep 6 seconds for the finale
	}

	world := NewWorld(t.W, (t.H-1)*2, time.Now().UnixNano())
	world.Text(*msg)
	sh := &shared{path: *board, off: -1}
	sh.poll()
	sc := &screen{}
	var typed []rune
	note := ""
	var noteUntil, endAt time.Time
	tick := time.NewTicker(40 * time.Millisecond)
	poll := time.NewTicker(500 * time.Millisecond)
	last := time.Now()

	for {
		select {
		case k := <-t.Keys:
			switch k.Kind {
			case KeyCtrlC:
				return
			case KeyEsc:
				if len(typed) == 0 {
					return
				}
				typed = typed[:0]
			case KeyEnter:
				m := clean(string(typed))
				typed = typed[:0]
				if m == "" {
					world.Salvo(0.5)
					break
				}
				sh.post(m) // everybody connected will see it, including us
				note, noteUntil = "✨ sent to everyone connected", time.Now().Add(3*time.Second)
			case KeyBackspace:
				if len(typed) > 0 {
					typed = typed[:len(typed)-1]
				}
			case KeyTab:
				world.Finale()
			case KeyRune:
				if k.R == ' ' && len(typed) == 0 {
					world.Salvo(0.2 + 0.6*float64(time.Now().UnixNano()%1000)/1000)
					break
				}
				if len(typed) < 40 {
					typed = append(typed, k.R)
				}
			}
			continue
		case <-t.Resize:
			t.Refresh()
			world.Resize(t.W, (t.H-1)*2)
			continue
		case <-poll.C:
			for _, m := range sh.poll() {
				world.Text(m)
				world.Salvo(0.5)
			}
			continue
		case <-deadline:
			deadline = nil
			world.Finale()
			world.Text("Bonne nuit !")
			endAt = time.Now().Add(6 * time.Second)
		case <-tick.C:
		}
		if !endAt.IsZero() && time.Now().After(endAt) {
			return
		}
		now := time.Now()
		dt := min(0.08, now.Sub(last).Seconds())
		last = now
		world.Step(dt)
		world.Render(dt)

		status := " 🎆 type a message + Enter: written in sparks for everyone · space: salvo · Tab: finale · Esc: quit"
		if len(typed) > 0 {
			status = " ✍ " + string(typed) + "▏   (Enter: send to everyone · Esc: clear)"
		} else if time.Now().Before(noteUntil) {
			status = " " + note
		}
		if r := []rune(status); len(r) > t.W-1 {
			status = string(r[:t.W-1])
		}
		sc.draw(t, world, status)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
