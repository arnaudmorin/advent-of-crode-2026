package main

// term.go — a tiny raw-terminal kit, copy-pasted into every day that needs it.
// Pure standard library, Linux only (ioctl), in the spirit of arnaudmorin/fireworks.

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"
	"unsafe"
)

const (
	KeyRune = iota
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyEnter
	KeyEsc
	KeyBackspace
	KeyTab
	KeyMouse
	KeyCtrlC
)

type Key struct {
	Kind int
	R    rune
	X, Y int // mouse click position, 0-based
}

type Term struct {
	W, H   int
	Keys   chan Key
	Resize chan struct{}
	Out    *bufio.Writer
	old    syscall.Termios
	mouse  bool

	passMu sync.Mutex
	pass   io.Writer
}

// Passthrough sends raw keyboard bytes to w (nil to go back to parsed keys).
func (t *Term) Passthrough(w io.Writer) {
	t.passMu.Lock()
	t.pass = w
	t.passMu.Unlock()
}

// Raw re-enables raw mode and the alternate screen after a child app ran.
func (t *Term) Raw() {
	var raw syscall.Termios
	ioctl(0, syscall.TCGETS, unsafe.Pointer(&raw))
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	ioctl(0, syscall.TCSETS, unsafe.Pointer(&raw))
	t.Out.WriteString("\x1b[?1049h\x1b[?25l\x1b[2J")
	if t.mouse { // the app we launched may have switched the mouse off
		t.Out.WriteString("\x1b[?1000h\x1b[?1006h")
	}
	t.Out.Flush()
}

func ioctl(fd int, req uintptr, arg unsafe.Pointer) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(arg)); e != 0 {
		return e
	}
	return nil
}

func termSize() (int, int) {
	var ws struct{ Row, Col, X, Y uint16 }
	if ioctl(1, syscall.TIOCGWINSZ, unsafe.Pointer(&ws)) != nil || ws.Col == 0 {
		return 80, 24
	}
	return int(ws.Col), int(ws.Row)
}

// OpenTerm switches to raw mode + alternate screen and starts reading keys.
func OpenTerm(mouse bool) (*Term, error) {
	t := &Term{Keys: make(chan Key, 64), Resize: make(chan struct{}, 1), Out: bufio.NewWriterSize(os.Stdout, 1<<17), mouse: mouse}
	if err := ioctl(0, syscall.TCGETS, unsafe.Pointer(&t.old)); err != nil {
		return nil, fmt.Errorf("not a terminal: %w", err)
	}
	raw := t.old
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	if err := ioctl(0, syscall.TCSETS, unsafe.Pointer(&raw)); err != nil {
		return nil, err
	}
	t.W, t.H = termSize()
	t.Out.WriteString("\x1b[?1049h\x1b[?25l\x1b[2J")
	if mouse {
		t.Out.WriteString("\x1b[?1000h\x1b[?1006h")
	}
	t.Out.Flush()

	sig := make(chan os.Signal, 4)
	signal.Notify(sig, syscall.SIGWINCH, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		for s := range sig {
			if s == syscall.SIGWINCH {
				select {
				case t.Resize <- struct{}{}:
				default:
				}
				continue
			}
			t.Close()
			os.Exit(0)
		}
	}()
	go t.readKeys()
	return t, nil
}

// Refresh re-reads the terminal size (call it after a Resize event).
func (t *Term) Refresh() { t.W, t.H = termSize() }

// Close restores the terminal as it was.
func (t *Term) Close() {
	if t.mouse {
		t.Out.WriteString("\x1b[?1006l\x1b[?1000l")
	}
	t.Out.WriteString("\x1b[0m\x1b[?25h\x1b[?1049l")
	t.Out.Flush()
	ioctl(0, syscall.TCSETS, unsafe.Pointer(&t.old))
}

func (t *Term) readKeys() {
	buf := make([]byte, 512)
	for {
		n, err := os.Stdin.Read(buf)
		if err != nil || n == 0 {
			t.Keys <- Key{Kind: KeyCtrlC} // EOF (ssh hang-up): quit
			return
		}
		t.passMu.Lock()
		p := t.pass
		t.passMu.Unlock()
		if p != nil {
			p.Write(buf[:n])
			continue
		}
		t.parse(buf[:n])
	}
}

func (t *Term) parse(b []byte) {
	for len(b) > 0 {
		switch {
		case b[0] == 0x1b && len(b) >= 3 && b[1] == '[' && b[2] == '<': // SGR mouse
			end := strings.IndexAny(string(b), "Mm")
			if end < 0 {
				return
			}
			p := strings.Split(string(b[3:end]), ";")
			if len(p) == 3 && b[end] == 'M' {
				btn, _ := strconv.Atoi(p[0])
				x, _ := strconv.Atoi(p[1])
				y, _ := strconv.Atoi(p[2])
				if btn == 0 {
					t.Keys <- Key{Kind: KeyMouse, X: x - 1, Y: y - 1}
				}
			}
			b = b[end+1:]
		case b[0] == 0x1b && len(b) >= 3 && (b[1] == '[' || b[1] == 'O'):
			i := 2
			for i < len(b) && !(b[i] >= 0x40 && b[i] <= 0x7e) {
				i++
			}
			if i < len(b) {
				switch b[i] {
				case 'A':
					t.Keys <- Key{Kind: KeyUp}
				case 'B':
					t.Keys <- Key{Kind: KeyDown}
				case 'C':
					t.Keys <- Key{Kind: KeyRight}
				case 'D':
					t.Keys <- Key{Kind: KeyLeft}
				}
			}
			b = b[min(i+1, len(b)):]
		case b[0] == 0x1b:
			t.Keys <- Key{Kind: KeyEsc}
			b = b[1:]
		case b[0] == '\r' || b[0] == '\n':
			t.Keys <- Key{Kind: KeyEnter}
			b = b[1:]
		case b[0] == 127 || b[0] == 8:
			t.Keys <- Key{Kind: KeyBackspace}
			b = b[1:]
		case b[0] == 3 || b[0] == 4:
			t.Keys <- Key{Kind: KeyCtrlC}
			b = b[1:]
		case b[0] == '\t':
			t.Keys <- Key{Kind: KeyTab}
			b = b[1:]
		default:
			r, sz := utf8.DecodeRune(b)
			t.Keys <- Key{Kind: KeyRune, R: r}
			b = b[sz:]
		}
	}
}

// ---------------------------------------------------------------- canvas

type Cell struct {
	R      rune
	FG, BG string // SGR parameters, e.g. "38;2;255;0;0" — empty means default
}

type Canvas struct {
	W, H int
	C    []Cell
}

func NewCanvas(w, h int) *Canvas {
	c := &Canvas{W: w, H: h, C: make([]Cell, w*h)}
	c.Clear()
	return c
}

func (c *Canvas) Clear() {
	for i := range c.C {
		c.C[i] = Cell{R: ' '}
	}
}

func (c *Canvas) Fill(bg string) {
	for i := range c.C {
		c.C[i] = Cell{R: ' ', BG: bg}
	}
}

func (c *Canvas) In(x, y int) bool { return x >= 0 && y >= 0 && x < c.W && y < c.H }

func (c *Canvas) Get(x, y int) Cell {
	if !c.In(x, y) {
		return Cell{}
	}
	return c.C[y*c.W+x]
}

// Set draws one rune, keeping the background already there when bg is "".
func (c *Canvas) Set(x, y int, r rune, fg string) { c.SetBG(x, y, r, fg, "") }

func (c *Canvas) SetBG(x, y int, r rune, fg, bg string) {
	if !c.In(x, y) {
		return
	}
	i := y*c.W + x
	if bg == "" {
		bg = c.C[i].BG
	}
	c.C[i] = Cell{R: r, FG: fg, BG: bg}
	if RuneWidth(r) == 2 {
		if x+1 < c.W {
			c.C[i+1] = Cell{R: 0, BG: bg}
		} else {
			c.C[i].R = ' '
		}
	}
}

// Text writes a string, returns the number of columns used. '\x00' bytes are transparent.
func (c *Canvas) Text(x, y int, s, fg string) int {
	x0 := x
	for _, r := range s {
		if r != 0 {
			c.Set(x, y, r, fg)
		}
		x += RuneWidth(r)
	}
	return x - x0
}

// Sprite draws a multi-line string, spaces are transparent.
func (c *Canvas) Sprite(x, y int, s, fg string) {
	for dy, line := range strings.Split(s, "\n") {
		dx := 0
		for _, r := range line {
			if r != ' ' {
				c.Set(x+dx, y+dy, r, fg)
			}
			dx += RuneWidth(r)
		}
	}
}

func (c *Canvas) Render(w *bufio.Writer) {
	cur := "\x00"
	for y := 0; y < c.H; y++ {
		w.WriteString("\x1b[" + strconv.Itoa(y+1) + ";1H")
		for x := 0; x < c.W; x++ {
			cell := c.C[y*c.W+x]
			if cell.R == 0 {
				continue
			}
			if st := cell.FG + "|" + cell.BG; st != cur {
				w.WriteString("\x1b[0")
				if cell.FG != "" {
					w.WriteString(";" + cell.FG)
				}
				if cell.BG != "" {
					w.WriteString(";" + cell.BG)
				}
				w.WriteByte('m')
				cur = st
			}
			w.WriteRune(cell.R)
		}
	}
	w.WriteString("\x1b[0m")
	w.Flush()
}

func RuneWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r >= 0x1100 && r <= 0x115F, r >= 0x2E80 && r <= 0xA4CF, r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF, r >= 0xFE30 && r <= 0xFE4F, r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6, r >= 0x1F300 && r <= 0x1FAFF, r >= 0x20000,
		r == 0x2705, r == 0x274C, r == 0x2B50, r == 0x26A1, r == 0x2615, r == 0x23F3, r == 0x231B, r == 0x23F0, r == 0x2728:
		return 2
	}
	return 1
}

func StrWidth(s string) int {
	n := 0
	for _, r := range s {
		n += RuneWidth(r)
	}
	return n
}

// ---------------------------------------------------------------- colors

func RGB(r, g, b int) string   { return fmt.Sprintf("38;2;%d;%d;%d", clamp8(r), clamp8(g), clamp8(b)) }
func BgRGB(r, g, b int) string { return fmt.Sprintf("48;2;%d;%d;%d", clamp8(r), clamp8(g), clamp8(b)) }
func Bold(fg string) string    { return "1;" + fg }

func clamp8(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

var (
	Red    = RGB(230, 60, 60)
	Green  = RGB(80, 220, 100)
	Yellow = RGB(240, 210, 80)
	Blue   = RGB(90, 150, 255)
	Cyan   = RGB(80, 220, 230)
	White  = RGB(240, 240, 240)
	Grey   = RGB(130, 130, 130)
	Orange = RGB(255, 150, 40)
	Pink   = RGB(255, 120, 200)
	Brown  = RGB(150, 95, 45)
)
