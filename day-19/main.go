// ssh-guestbook: ssh guestbook@ip — leave a one-line message,
// then watch everyone's messages scroll by in the sparks font.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// Overridable at build time: -ldflags "-X main.maxDuration=5m"
var maxDuration = ""

type entry struct {
	at   time.Time
	text string
}

type book struct{ path string }

func (b book) lock() (*os.File, error) {
	os.MkdirAll(filepath.Dir(b.path), 0o1777)
	f, err := os.OpenFile(b.path+".lock", os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return nil, err
	}
	syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	return f, nil
}

func (b book) read() []entry {
	f, err := os.Open(b.path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []entry
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		at, text, ok := strings.Cut(sc.Text(), "\t")
		if !ok {
			continue
		}
		t, _ := time.Parse(time.RFC3339, at)
		out = append(out, entry{t, text})
	}
	return out
}

func (b book) sign(text string) error {
	l, err := b.lock()
	if err != nil {
		return err
	}
	defer func() { syscall.Flock(int(l.Fd()), syscall.LOCK_UN); l.Close() }()
	all := b.read()
	all = append(all, entry{time.Now(), text})
	if len(all) > 500 {
		all = all[len(all)-500:]
	}
	var sb strings.Builder
	for _, e := range all {
		sb.WriteString(e.at.Format(time.RFC3339) + "\t" + e.text + "\n")
	}
	tmp := fmt.Sprintf("%s.%d.tmp", b.path, os.Getpid())
	if err := os.WriteFile(tmp, []byte(sb.String()), 0o666); err != nil {
		return err
	}
	return os.Rename(tmp, b.path)
}

func clean(s string, banned []string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	low := strings.ToLower(s)
	for _, w := range banned {
		w = strings.TrimSpace(strings.ToLower(w))
		if w == "" {
			continue
		}
		for {
			i := strings.Index(low, w)
			if i < 0 {
				break
			}
			s = s[:i] + strings.Repeat("♥", len([]rune(s[i:i+len(w)]))) + s[i+len(w):]
			low = strings.ToLower(s)
		}
	}
	return s
}

// columns renders a message as pixel columns of the 5x7 font.
func columns(msg string) [][7]bool {
	var cols [][7]bool
	for _, ch := range []rune(fold.Replace(strings.ToUpper(msg))) {
		g, ok := font[ch]
		if !ok {
			cols = append(cols, [7]bool{}, [7]bool{}, [7]bool{}) // space or unknown
			continue
		}
		for x := 0; x < 5; x++ {
			var c [7]bool
			for y := 0; y < 7; y++ {
				c[y] = g[y][x] == '#'
			}
			cols = append(cols, c)
		}
		cols = append(cols, [7]bool{})
	}
	return cols
}

func main() {
	path := flag.String("book", envOr("GUESTBOOK_FILE", "/var/tmp/guestbook/book.txt"), "guestbook file")
	flag.Parse()
	banned := strings.Split(os.Getenv("GUESTBOOK_BANNED"), ",")
	b := book{*path}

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

	writing := true
	var input []rune
	entries := b.read()
	lastRead := time.Now()
	cur := 0 // which message scrolls
	var cols [][7]bool
	offset := 0.0
	var curColor [3]int
	note := ""
	tick := time.NewTicker(50 * time.Millisecond)
	frame := 0

	next := func() {
		if len(entries) == 0 {
			cols = columns("Be the first to sign the guestbook!")
		} else {
			cur = (cur + 1) % len(entries)
			cols = columns(entries[len(entries)-1-cur].text)
		}
		offset = float64(t.W)
		curColor = [3]int{150 + rand.Intn(105), 150 + rand.Intn(105), 150 + rand.Intn(105)}
	}
	cur = -1
	next()

	for {
		select {
		case k := <-t.Keys:
			if k.Kind == KeyCtrlC {
				return
			}
			if !writing {
				if k.Kind == KeyEsc || k.R == 'q' {
					return
				}
				if k.R == 'n' || k.Kind == KeyRight {
					next()
				}
				continue
			}
			switch k.Kind {
			case KeyEsc:
				writing = false
				note = "You didn't sign. That's fine, just watch."
			case KeyEnter:
				msg := clean(string(input), banned)
				writing = false
				if msg == "" {
					note = "Empty message: just watching, then."
					break
				}
				if err := b.sign(msg); err != nil {
					note = "The pen is out of ink: " + err.Error()
					break
				}
				entries = b.read()
				cur = -1
				next()
				note = "✍ Thank you for signing! Your message is up."
			case KeyBackspace:
				if len(input) > 0 {
					input = input[:len(input)-1]
				}
			case KeyRune:
				if len(input) < 60 && !unicode.IsControl(k.R) {
					input = append(input, k.R)
				}
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case <-deadline:
			return
		case <-tick.C:
		}
		frame++
		if time.Since(lastRead) > 2*time.Second {
			entries, lastRead = b.read(), time.Now()
		}

		c := NewCanvas(t.W, t.H)
		c.Fill(BgRGB(8, 8, 20))
		title := "📖 THE GUESTBOOK"
		c.Text((t.W-StrWidth(title))/2, 1, title, Bold(RGB(255, 210, 120)))
		sub := fmt.Sprintf("%d messages so far", len(entries))
		c.Text((t.W-StrWidth(sub))/2, 2, sub, Grey)

		// the marquee, in sparks: 7 pixel rows, drawn as dots
		oy := 5
		if !writing {
			offset -= 0.9
			if offset < -float64(len(cols)) {
				next()
			}
		}
		for i, col := range cols {
			x := int(offset) + i
			if x < 0 || x >= t.W {
				continue
			}
			for y := 0; y < 7; y++ {
				if col[y] {
					k := 0.6 + 0.4*rand.Float64() // twinkle
					c.Set(x, oy+y, '●', RGB(int(float64(curColor[0])*k), int(float64(curColor[1])*k), int(float64(curColor[2])*k)))
				} else if rand.Intn(300) == 0 {
					c.Set(x, oy+y, '·', RGB(80, 80, 120))
				}
			}
		}

		if writing {
			p := "Sign the guestbook (Enter to sign, Esc to just watch):"
			c.Text(4, oy+10, p, Bold(White))
			box := "> " + string(input)
			if frame%10 < 5 {
				box += "▏"
			}
			c.Text(4, oy+12, box, Bold(RGB(255, 230, 150)))
			c.Text(4, oy+13, fmt.Sprintf("%d/60", len(input)), Grey)
		} else {
			c.Text(4, oy+10, note, RGB(150, 220, 150))
		}

		// the last messages, small
		ly := oy + 15
		c.Text(4, ly, "Latest:", Grey)
		for i := 0; i < t.H-ly-3 && i < len(entries); i++ {
			e := entries[len(entries)-1-i]
			l := fmt.Sprintf("%s  %s", e.at.Local().Format("02 Jan 15:04"), e.text)
			c.Text(4, ly+1+i, l, RGB(180, 180, 200))
		}
		if !writing {
			c.Text(4, t.H-1, "n next message · q quit", Grey)
		}
		c.Render(t.Out)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
