// llehs: a mirrored shell. Everything reads right to left.
// Your shell runs in a PTY, its output goes into a virtual terminal (vt10x),
// and the emulated screen is redrawn with every row reversed. htop and vim too.
package main

import (
	"bytes"
	"flag"
	"fmt"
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

// Overridable at build time: -ldflags "-X main.maxDuration=2m"
var maxDuration = ""

var glyphMirror = map[rune]rune{
	'(': ')', ')': '(', '[': ']', ']': '[', '{': '}', '}': '{', '<': '>', '>': '<',
	'/': '\\', '\\': '/', '┌': '┐', '┐': '┌', '└': '┘', '┘': '└', '├': '┤', '┤': '├',
	'╭': '╮', '╮': '╭', '╰': '╯', '╯': '╰', '╔': '╗', '╗': '╔', '╚': '╝', '╝': '╚',
	'▌': '▐', '▐': '▌', '«': '»', '»': '«', '→': '←', '←': '→', '⟩': '⟨', '⟨': '⟩',
	'▶': '◀', '◀': '▶', '❯': '❮', '❮': '❯', 'p': 'q', 'q': 'p', 'b': 'd', 'd': 'b',
}

func sgr(c vt10x.Color, fg bool) string {
	switch {
	case c >= vt10x.DefaultFG:
		return ""
	case c < 8:
		if fg {
			return strconv.Itoa(30 + int(c))
		}
		return strconv.Itoa(40 + int(c))
	case c < 16:
		if fg {
			return strconv.Itoa(90 + int(c) - 8)
		}
		return strconv.Itoa(100 + int(c) - 8)
	case c < 256:
		if fg {
			return "38;5;" + strconv.Itoa(int(c))
		}
		return "48;5;" + strconv.Itoa(int(c))
	}
	if fg {
		return RGB(int(c>>16)&255, int(c>>8)&255, int(c)&255)
	}
	return BgRGB(int(c>>16)&255, int(c>>8)&255, int(c)&255)
}

// swapKeys makes the keyboard consistent with the screen: ← is →, Ctrl-A is Ctrl-E.
func swapKeys(b []byte) []byte {
	b = bytes.ReplaceAll(b, []byte("\x1b[C"), []byte("\x1b[\x00"))
	b = bytes.ReplaceAll(b, []byte("\x1b[D"), []byte("\x1b[C"))
	b = bytes.ReplaceAll(b, []byte("\x1b[\x00"), []byte("\x1b[D"))
	b = bytes.ReplaceAll(b, []byte("\x1bOC"), []byte("\x1bO\x00"))
	b = bytes.ReplaceAll(b, []byte("\x1bOD"), []byte("\x1bOC"))
	b = bytes.ReplaceAll(b, []byte("\x1bO\x00"), []byte("\x1bOD"))
	for i, c := range b {
		if c == 1 {
			b[i] = 5
		} else if c == 5 {
			b[i] = 1
		}
	}
	return b
}

// demoScript pretends to be someone typing in a shell. Fixed commands only.
const demoScript = `
type() { printf '\033[1;32mllehs\033[0m:\033[1;34m~\033[0m$ '; s="$1"; while [ -n "$s" ]; do printf '%s' "${s%"${s#?}"}"; s="${s#?}"; sleep 0.08; done; sleep 0.4; echo; }
clear
echo '  ~ Welcome to llehs: a shell that reads right to left ~'
echo '  (press q to leave, Ctrl-] to flip the mirror)'
echo
while true; do
  type 'echo "Hello, world!"'; echo "Hello, world!"; sleep 1
  type 'uname -a'; uname -a; sleep 1
  type 'date'; date; sleep 1
  type 'cal'; cal 2>/dev/null || echo "(no cal, but it is $(date +%B))"; sleep 2
  type 'ls -la /'; ls -la / | head -12; sleep 2
  type 'df -h /'; df -h /; sleep 2
  type 'echo "(⌐■_■) -> [ok] <- {done}"'; echo "(⌐■_■) -> [ok] <- {done}"; sleep 2
  type 'clear'; clear
done
`

func main() {
	evil := flag.Bool("evil", false, "start normal, mirror after a random delay (and keep flipping)")
	noGlyphs := flag.Bool("no-glyphs", false, "do not mirror glyphs like ( ) < > / \\")
	noKeys := flag.Bool("no-keys", false, "do not swap ←/→ and Ctrl-A/Ctrl-E")
	demo := flag.Bool("demo", false, "no real shell: replay a fixed script (safe for an anonymous ssh account)")
	flag.Parse()

	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	args := flag.Args()
	if len(args) == 0 {
		args = []string{shell}
	}
	if *demo {
		args = []string{"/bin/sh", "-c", demoScript}
	}

	var old syscall.Termios
	if err := ioctl(0, syscall.TCGETS, unsafe.Pointer(&old)); err != nil {
		fmt.Fprintln(os.Stderr, "llehs needs a terminal")
		os.Exit(1)
	}
	W, H := termSize()

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "LLEHS=1")
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(W), Rows: uint16(H)})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer ptmx.Close()
	vt := vt10x.New(vt10x.WithWriter(ptmx), vt10x.WithSize(W, H))

	raw := old
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN], raw.Cc[syscall.VTIME] = 1, 0
	ioctl(0, syscall.TCSETS, unsafe.Pointer(&raw))
	out := os.Stdout
	out.WriteString("\x1b[?1049h\x1b[2J")
	defer func() {
		out.WriteString("\x1b[0m\x1b[?25h\x1b[?1049l")
		ioctl(0, syscall.TCSETS, unsafe.Pointer(&old))
		fmt.Println("lleh eht morf kcab era uoy — you are back from llehs.")
	}()

	var mu sync.Mutex
	mirrored := !*evil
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
	go func() { // keyboard → shell
		buf := make([]byte, 1024)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				ptmx.Close()
				return
			}
			b := buf[:n]
			if *demo { // the demo only listens to q, Ctrl-C, Ctrl-D and Ctrl-]
				if bytes.ContainsAny(b, "q\x03\x04") {
					cmd.Process.Kill()
					return
				}
				b = bytes.Map(func(r rune) rune {
					if r == 0x1d {
						return r
					}
					return -1
				}, b)
			}
			if bytes.IndexByte(b, 0x1d) >= 0 { // Ctrl-]: flip the mirror
				mu.Lock()
				mirrored = !mirrored
				mu.Unlock()
				poke()
				b = bytes.ReplaceAll(b, []byte{0x1d}, nil)
			}
			mu.Lock()
			m := mirrored
			mu.Unlock()
			if m && !*noKeys {
				b = swapKeys(append([]byte(nil), b...))
			}
			ptmx.Write(b)
		}
	}()
	sig := make(chan os.Signal, 2)
	signal.Notify(sig, syscall.SIGWINCH)
	go func() {
		for range sig {
			W, H = termSize()
			pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(W), Rows: uint16(H)})
			vt.Resize(W, H)
			poke()
		}
	}()
	if *evil {
		go func() {
			for {
				time.Sleep(time.Duration(20+rand.Intn(60)) * time.Second)
				mu.Lock()
				mirrored = !mirrored
				mu.Unlock()
				poke()
			}
		}()
	}
	var deadline <-chan time.Time
	if d, err := time.ParseDuration(maxDuration); err == nil && d > 0 {
		deadline = time.After(d)
	}

	w := bufioWriter()
	for {
		select {
		case <-done:
			cmd.Wait()
			return
		case <-deadline:
			cmd.Process.Kill()
			return
		case <-dirty:
		}
		time.Sleep(8 * time.Millisecond) // let bursts of output settle
		mu.Lock()
		m := mirrored
		mu.Unlock()

		vt.Lock()
		cols, rows := vt.Size()
		c := NewCanvas(cols, rows)
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				g := vt.Cell(x, y)
				ch := g.Char
				if ch == 0 {
					ch = ' '
				}
				dx := x
				if m {
					dx = cols - 1 - x
					if !*noGlyphs {
						if r, ok := glyphMirror[ch]; ok {
							ch = r
						}
					}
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
				c.SetBG(dx, y, ch, fg, bg)
			}
		}
		cur := vt.Cursor()
		visible := vt.CursorVisible()
		vt.Unlock()

		c.Render(w)
		cx := cur.X
		if m {
			cx = cols - 1 - cur.X
		}
		w.WriteString(fmt.Sprintf("\x1b[%d;%dH", cur.Y+1, cx+1))
		if visible {
			w.WriteString("\x1b[?25h")
		} else {
			w.WriteString("\x1b[?25l")
		}
		w.Flush()
	}
}
