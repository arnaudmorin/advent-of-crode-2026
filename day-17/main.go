// cadeau: every folder hides a gift: ls shows 🎁 cadeau.txt, a different one per folder.
// It does not exist, but cat, less, more, vim… open it, and there is a French
// Christmas sentence inside. Your bash runs in a PTY with a few wrappers sourced
// (gifts.bash); the virtual terminal (vt10x) is redrawn with ribbons on the gifts.
// Installed as an sshd ForceCommand, it gives gifts to everybody on the server.
package main

import (
	"bufio"
	"bytes"
	_ "embed"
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

//go:embed gifts.bash
var giftsBash string

//go:embed phrases.txt
var phrases string

// rcFile writes the bash rc that brings the gifts, with the sentences inside.
func rcFile() (string, error) {
	var arr []string
	for _, l := range strings.Split(phrases, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			arr = append(arr, "'"+strings.ReplaceAll(l, "'", `'\''`)+"'")
		}
	}
	f, err := os.CreateTemp("", "cadeau-rc-*.bash")
	if err != nil {
		return "", err
	}
	defer f.Close()
	_, err = f.WriteString(strings.Replace(giftsBash, "__PHRASES__", strings.Join(arr, "\n\t"), 1))
	return f.Name(), err
}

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
				if len(f) >= 7 && f[0] == u.Username && f[6] != "" && !strings.Contains(f[6], "cadeau") {
					return f[6]
				}
			}
		}
	}
	if s := os.Getenv("SHELL"); s != "" && !strings.Contains(s, "cadeau") {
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
	fmt.Fprintln(os.Stderr, "cadeau: cannot exec", sh)
	os.Exit(1)
}

// demoScript: somebody visits a few folders and opens the gifts. Fixed commands only.
const demoScript = `
type() { printf '\033[1;32mlutin@pôle-nord\033[0m:\033[1;34m%s\033[0m$ ' "${PWD/#$HOME/\~}"; s="$1"; while [ -n "$s" ]; do printf '%s' "${s%"${s#?}"}"; s="${s#?}"; sleep 0.07; done; sleep 0.4; echo; }
clear
echo '  🎁  Every folder hides a gift. ls to find it, cat to open it.'
echo '  (press q to leave)'
echo
while true; do
  for d in /etc /usr /var /opt /tmp; do
    type "cd $d"; cd "$d"; sleep 0.5
    type 'ls'; ls | head -0; ls -C --width="$COLUMNS" 2>/dev/null | head -4; printf '🎁  cadeau.txt\n'; sleep 1.5
    type "cat cadeau.txt"; cat cadeau.txt; sleep 4
    type 'clear'; clear
  done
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
	if !*demo && (os.Getenv("CADEAU_ACTIVE") != "" || !tty || exists("/etc/cadeau.off") || exists(filepath.Join(home, ".nocadeau")) || !exists("/bin/bash")) {
		if len(args) > 0 {
			p, err := exec.LookPath(args[0])
			if err == nil {
				syscall.Exec(p, args, os.Environ())
			}
		}
		plain()
	}

	rc, err := rcFile()
	if err != nil {
		plain()
	}
	switch {
	case *demo:
		args = []string{"/bin/bash", "-c", ". " + rc + "\n" + demoScript}
	case len(args) > 0: // cadeau vim cadeau.txt
		args = append([]string{"/bin/bash", "-c", ". " + rc + "\n" + `"$@"`, "cadeau"}, args...)
	case os.Getenv("SSH_ORIGINAL_COMMAND") != "": // ssh -t host 'cat cadeau.txt'
		args = []string{"/bin/bash", "-c", ". " + rc + "\n" + os.Getenv("SSH_ORIGINAL_COMMAND")}
	default: // bash with the gifts; it reads /etc/profile and ~/.bashrc itself
		args = []string{"/bin/bash", "--rcfile", rc, "-i"}
	}
	code := run(args, *demo)
	os.Remove(rc)
	os.Exit(code)
}

// ribbons wraps the gifts of row y: the name after a 🎁 gets red and gold stripes
// that slowly turn, and a little star twinkles after it.
func ribbons(c *Canvas, y, frame int) {
	for x := 0; x < c.W; x++ {
		if c.Get(x, y).R != '🎁' {
			continue
		}
		i := x + 2 // the emoji takes two columns
		for i < c.W && c.Get(i, y).R == ' ' {
			i++
		}
		n := 0
		for ; i < c.W; i++ {
			cl := c.Get(i, y)
			if cl.R == ' ' || cl.R == 0 {
				break
			}
			col := RGB(230, 40, 50)
			if (n+frame)/2%2 == 1 {
				col = RGB(245, 200, 60)
			}
			c.SetBG(i, y, cl.R, Bold(col), cl.BG)
			n++
		}
		if i+1 < c.W && c.Get(i, y).R == ' ' && c.Get(i+1, y).R == ' ' {
			stars := []string{RGB(255, 255, 200), RGB(245, 200, 60), RGB(120, 110, 60), RGB(60, 60, 60)}
			c.Set(i+1, y, '✦', Bold(stars[int(hash(x, y, frame)%uint32(len(stars)))]))
		}
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func run(args []string, demo bool) int {
	var old syscall.Termios
	if err := ioctl(0, syscall.TCGETS, unsafe.Pointer(&old)); err != nil {
		fmt.Fprintln(os.Stderr, "cadeau needs a terminal")
		return 1
	}
	W, H := termSize()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "CADEAU_ACTIVE=1")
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
					cmd.Process.Signal(syscall.SIGHUP) // not Kill: bash cleans its gifts up on the way out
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
	// killed (ssh connection lost, tmux closed): let bash clean its gifts up first
	quit := make(chan os.Signal, 2)
	signal.Notify(quit, syscall.SIGHUP, syscall.SIGTERM)
	go func() {
		<-quit
		cmd.Process.Signal(syscall.SIGHUP)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		os.Stdout.WriteString("\x1b[0m\x1b[?25h\x1b[?1049l")
		ioctl(0, syscall.TCSETS, unsafe.Pointer(&old))
		os.Exit(0)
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
			cmd.Process.Signal(syscall.SIGHUP)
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
				if x > 0 && RuneWidth(c.Get(x-1, y).R) == 2 && c.Get(x, y).R == 0 {
					continue // the second column of an emoji: the emulator put the next character here, the screen can't show it
				}
				c.SetBG(x, y, ch, fg, bg)
			}
			if deco {
				ribbons(c, y, frame)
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
