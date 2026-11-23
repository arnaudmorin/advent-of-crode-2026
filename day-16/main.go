// hohoho: every "o" of your terminal becomes une boule de Noël.
// Your shell runs in a PTY, its output goes into a virtual terminal (vt10x), and the
// emulated screen is redrawn with every o turned into a colored bauble. Installed as
// an sshd ForceCommand, it decorates everybody who connects to the server.
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"hash/fnv"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/creack/pty"
	"github.com/hinshun/vt10x"
)

// Overridable at build time: -ldflags "-X main.maxDuration=3m"
var maxDuration = ""

// the baubles: small for o, big for O
var (
	small   = map[rune]bool{'o': true, 'ò': true, 'ó': true, 'ô': true, 'ö': true, 'õ': true}
	big     = map[rune]bool{'O': true, 'Ò': true, 'Ó': true, 'Ô': true, 'Ö': true, 'Õ': true}
	baubles = [][3]int{{230, 40, 50}, {245, 200, 60}, {200, 205, 220}, {60, 190, 90}, {70, 130, 245}, {225, 90, 200}}
)

func hash(x, y, salt int) uint32 {
	h := fnv.New32a()
	fmt.Fprintf(h, "%d,%d,%d", x, y, salt)
	return h.Sum32()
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

// loginShell finds the real shell of the user (not us).
func loginShell() string {
	if u, err := user.Current(); err == nil {
		if b, err := os.ReadFile("/etc/passwd"); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				f := strings.Split(l, ":")
				if len(f) >= 7 && f[0] == u.Username && f[6] != "" && !strings.Contains(f[6], "hohoho") {
					return f[6]
				}
			}
		}
	}
	if s := os.Getenv("SHELL"); s != "" && !strings.Contains(s, "hohoho") {
		return s
	}
	return "/bin/sh"
}

// plain hands over without any decoration: scp, rsync, sftp, ansible, opted-out users…
func plain() {
	sh := loginShell()
	cmd := os.Getenv("SSH_ORIGINAL_COMMAND")
	switch {
	case cmd == "sftp" || cmd == "internal-sftp" || strings.HasSuffix(cmd, "sftp-server"):
		for _, p := range []string{"/usr/lib/openssh/sftp-server", "/usr/libexec/openssh/sftp-server", "/usr/lib/ssh/sftp-server"} {
			if _, err := os.Stat(p); err == nil {
				syscall.Exec(p, []string{p}, os.Environ())
			}
		}
	case cmd != "":
		syscall.Exec(sh, []string{filepath.Base(sh), "-c", cmd}, os.Environ())
	}
	syscall.Exec(sh, []string{"-" + filepath.Base(sh)}, os.Environ())
	fmt.Fprintln(os.Stderr, "hohoho: cannot exec", sh)
	os.Exit(1)
}

// demoScript: someone types commands full of o's. Fixed commands only (safe for ssh).
const demoScript = `
type() { printf '\033[1;32mpère-noël@pôle-nord\033[0m:\033[1;34m~\033[0m$ '; s="$1"; while [ -n "$s" ]; do printf '%s' "${s%"${s#?}"}"; s="${s#?}"; sleep 0.07; done; sleep 0.4; echo; }
clear
echo '  Ho ho ho! Every o of this terminal is une boule de Noël.'
echo '  (press q to leave, Ctrl-] to take the decorations down)'
echo
while true; do
  type 'echo "Ho ho ho, joyeux Noël à tous les opérateurs !"'; echo "Ho ho ho, joyeux Noël à tous les opérateurs !"; sleep 1.5
  type 'cat /etc/os-release | head -4'; head -4 /etc/os-release; sleep 2
  type 'ls -l /'; ls -l / | head -14; sleep 2.5
  type 'echo "OOOOOOOOOOOOOOOOOOOO"'; echo "OOOOOOOOOOOOOOOOOOOO"; echo "oooooooooooooooooooo"; sleep 2.5
  type 'uptime'; uptime; sleep 1.5
  type 'clear'; clear
done
`

func main() {
	demo := flag.Bool("demo", false, "no real shell: replay a fixed script (safe for an anonymous ssh account)")
	flag.Parse()
	args := flag.Args()

	// the ways out: nested hohoho, no terminal, break-glass file, personal opt-out
	home, _ := os.UserHomeDir()
	var tio syscall.Termios
	tty := ioctl(0, syscall.TCGETS, unsafe.Pointer(&tio)) == nil // a real terminal, not just /dev/null
	if !*demo && (os.Getenv("HOHOHO_ACTIVE") != "" || !tty || exists("/etc/hohoho.off") || exists(filepath.Join(home, ".nohohoho"))) {
		if len(args) > 0 {
			p, err := exec.LookPath(args[0])
			if err == nil {
				syscall.Exec(p, args, os.Environ())
			}
		}
		plain()
	}

	switch {
	case *demo:
		args = []string{"/bin/sh", "-c", demoScript}
	case len(args) > 0:
	case os.Getenv("SSH_ORIGINAL_COMMAND") != "": // ssh -t host htop
		args = []string{loginShell(), "-c", os.Getenv("SSH_ORIGINAL_COMMAND")}
	default:
		args = []string{loginShell(), "-l"}
	}
	os.Exit(run(args, *demo))
}

// blankFrom: nothing but spaces on row y from column x to the end of the line.
func blankFrom(vt vt10x.Terminal, x, y, cols int) bool {
	for i := max(0, x); i < cols; i++ {
		if r := vt.Cell(i, y).Char; r != ' ' && r != 0 {
			return false
		}
	}
	return true
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func run(args []string, demo bool) int {
	var old syscall.Termios
	if err := ioctl(0, syscall.TCGETS, unsafe.Pointer(&old)); err != nil {
		fmt.Fprintln(os.Stderr, "hohoho needs a terminal")
		return 1
	}
	W, H := termSize()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "HOHOHO_ACTIVE=1")
	if os.Getenv("TERM") == "" {
		cmd.Env = append(cmd.Env, "TERM=xterm-256color")
	}
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(W), Rows: uint16(H)})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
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
	os.Stdout.WriteString("\x1b[?1049h\x1b[2J")
	defer func() {
		os.Stdout.WriteString("\x1b[0m\x1b[?25h\x1b[?1049l")
		ioctl(0, syscall.TCSETS, unsafe.Pointer(&old))
	}()

	var mu sync.Mutex
	decorated := true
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
	go func() { // keyboard → shell; Ctrl-] takes the decorations down (or puts them back)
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
				decorated = !decorated
				mu.Unlock()
				poke()
				b = bytes.ReplaceAll(b, []byte{0x1d}, nil)
			}
			if demo {
				if bytes.ContainsAny(b, "q\x03\x04") {
					cmd.Process.Kill()
					return
				}
				continue
			}
			ptmx.Write(b)
		}
	}()
	sig := make(chan os.Signal, 2)
	signal.Notify(sig, syscall.SIGWINCH)
	go func() {
		for range sig {
			w, h := termSize()
			pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)})
			vt.Resize(w, h)
			poke()
		}
	}()
	var deadline <-chan time.Time
	if d, err := time.ParseDuration(maxDuration); err == nil && d > 0 {
		deadline = time.After(d)
	}

	out := bufio.NewWriterSize(os.Stdout, 1<<17)
	var prev *Canvas
	twinkle := time.NewTicker(400 * time.Millisecond)
	defer twinkle.Stop()
	frame := 0
	for {
		select {
		case <-done:
			cmd.Wait()
			if cmd.ProcessState != nil {
				return cmd.ProcessState.ExitCode()
			}
			return 0
		case <-deadline:
			cmd.Process.Kill()
			return 0
		case <-dirty:
			time.Sleep(4 * time.Millisecond) // let bursts of output settle
		case <-twinkle.C:
			frame++
		}
		mu.Lock()
		deco := decorated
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
				fg, bg := sgr(g.FG, true), sgr(g.BG, false)
				if g.FG == vt10x.DefaultBG && g.BG == vt10x.DefaultFG {
					fg, bg = "7", ""
				}
				if g.Mode&4 != 0 {
					fg = "1;" + fg
				}
				if g.Mode&2 != 0 {
					fg = "4;" + fg
				}
				if deco && (small[ch] || big[ch]) {
					b := baubles[hash(x, y, 0)%uint32(len(baubles))]
					col := RGB(b[0], b[1], b[2])
					if hash(x, y, frame)%11 == 0 { // it twinkles
						col = Bold(RGB(min(255, b[0]+90), min(255, b[1]+90), min(255, b[2]+90)))
					}
					if small[ch] {
						ch = '●'
					} else {
						ch = '◉'
						if y > 0 && blankFrom(vt, x-1, y-1, cols) { // a big one hangs from a hook, if nothing is written above
							c.SetBG(x, y-1, '╽', RGB(200, 170, 60), c.Get(x, y-1).BG)
						}
					}
					fg = col
				}
				if x > 0 && RuneWidth(c.Get(x-1, y).R) == 2 && c.Get(x, y).R == 0 {
					continue // the second column of an emoji: the emulator put the next character here, the screen can't show it
				}
				c.SetBG(x, y, ch, fg, bg)
			}
		}
		cur, visible := vt.Cursor(), vt.CursorVisible()
		vt.Unlock()

		if prev == nil || prev.W != c.W || prev.H != c.H {
			out.WriteString("\x1b[0m\x1b[2J")
			prev = nil
		}
		renderDiff(out, prev, c)
		prev = c
		out.WriteString(fmt.Sprintf("\x1b[%d;%dH", cur.Y+1, cur.X+1))
		if visible {
			out.WriteString("\x1b[?25h")
		} else {
			out.WriteString("\x1b[?25l")
		}
		out.Flush()
	}
}

// renderDiff only sends the cells that changed: twinkling over ssh stays cheap.
func renderDiff(w *bufio.Writer, prev, cur *Canvas) {
	lastX, lastY := -1, -1
	for y := 0; y < cur.H; y++ {
		for x := 0; x < cur.W; x++ {
			cl := cur.C[y*cur.W+x]
			if prev != nil && prev.C[y*cur.W+x] == cl {
				continue
			}
			if cl.R == 0 {
				continue
			}
			if x != lastX || y != lastY {
				w.WriteString("\x1b[" + strconv.Itoa(y+1) + ";" + strconv.Itoa(x+1) + "H")
			}
			w.WriteString("\x1b[0")
			if cl.FG != "" {
				w.WriteString(";" + cl.FG)
			}
			if cl.BG != "" {
				w.WriteString(";" + cl.BG)
			}
			w.WriteByte('m')
			w.WriteRune(cl.R)
			lastX, lastY = x+RuneWidth(cl.R), y
		}
	}
	w.WriteString("\x1b[0m")
}
