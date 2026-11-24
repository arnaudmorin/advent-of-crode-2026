// merry-keys: every key you type plays the next note of "We Wish You a Merry Christmas".
// Your shell runs in a PTY; each keystroke goes to it, and to a little music box.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/creack/pty"
)

// We Wish You a Merry Christmas (traditional), in G: MIDI notes and their lyrics.
type note struct {
	midi int
	word string
}

var song = func() []note {
	var out []note
	add := func(line string) {
		for _, n := range strings.Fields(line) {
			p := strings.SplitN(n, ":", 2)
			out = append(out, note{midiOf(p[0]), p[1]})
		}
	}
	add("D4:We G4:wish G4:you A4:a G4:mer- F#4:-ry E4:Christ- E4:-mas")
	add("E4:we A4:wish A4:you B4:a A4:mer- G4:-ry F#4:Christ- D4:-mas")
	add("D4:we B4:wish B4:you C5:a B4:mer- A4:-ry G4:Christ- E4:-mas")
	add("D4:and D4:a E4:hap- A4:-py F#4:new G4:year!")
	add("D4:Good G4:ti- G4:-dings G4:we F#4:bring")
	add("F#4:to G4:you F#4:and E4:your D4:kin")
	add("A4:Good B4:ti- A4:-dings G4:for D5:Christ- D4:-mas")
	add("D4:and D4:a E4:hap- A4:-py F#4:new G4:year!")
	return out
}()

func midiOf(name string) int {
	base := map[byte]int{'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11}[name[0]]
	rest := name[1:]
	if strings.HasPrefix(rest, "#") {
		base++
		rest = rest[1:]
	}
	octave := int(rest[0] - '0')
	return 12*(octave+1) + base
}

// ---------------------------------------------------------------- the music box

const rate = 22050

type voice struct{ f, t float64 }

type musicBox struct {
	mu     sync.Mutex
	voices []voice
	volume float64
	out    io.WriteCloser
	cmd    *exec.Cmd
}

// startMusicBox streams audio to the first player found; nil means: no sound, use the bell.
func startMusicBox(volume float64) *musicBox {
	players := [][]string{
		{"pacat", "--raw", "--format=s16le", "--rate=22050", "--channels=1", "--latency-msec=40"},
		{"pw-cat", "--playback", "--format", "s16", "--rate", "22050", "--channels", "1", "--latency", "40ms", "-"},
		{"aplay", "-q", "-t", "raw", "-f", "S16_LE", "-r", "22050", "-c", "1", "--buffer-time=60000"},
	}
	for _, p := range players {
		if _, err := exec.LookPath(p[0]); err != nil {
			continue
		}
		cmd := exec.Command(p[0], p[1:]...)
		in, err := cmd.StdinPipe()
		if err != nil || cmd.Start() != nil {
			continue
		}
		m := &musicBox{volume: volume, out: in, cmd: cmd}
		go m.mix()
		return m
	}
	return nil
}

func (m *musicBox) play(midi int) {
	m.mu.Lock()
	m.voices = append(m.voices, voice{f: 440 * math.Pow(2, float64(midi-69)/12)})
	m.mu.Unlock()
}

// mix writes small chunks forever, paced on the clock: only ~60 ms ahead of real time,
// so a key is heard right away (the pipe and the player could buffer seconds otherwise).
func (m *musicBox) mix() {
	const chunk = 256 // ~12 ms
	const lead = rate * 60 / 1000
	buf := new(bytes.Buffer)
	start := time.Now()
	written := 0
	for {
		if written >= int(time.Since(start).Seconds()*rate)+lead {
			time.Sleep(4 * time.Millisecond)
			continue
		}
		written += chunk
		buf.Reset()
		m.mu.Lock()
		for i := 0; i < chunk; i++ {
			s := 0.0
			for j := range m.voices {
				v := &m.voices[j]
				// a music box: a bright attack, harmonics, and a long decay
				env := math.Exp(-v.t*3.2) * math.Min(1, v.t*600)
				w := 2 * math.Pi * v.f * v.t
				s += (math.Sin(w) + 0.45*math.Sin(2*w) + 0.2*math.Sin(3*w) + 0.08*math.Sin(5*w)) * env
				v.t += 1.0 / rate
			}
			s = math.Tanh(s*0.5) * m.volume * 26000 // soft clip when notes pile up
			binary.Write(buf, binary.LittleEndian, int16(s))
		}
		kept := m.voices[:0]
		for _, v := range m.voices {
			if v.t < 2 {
				kept = append(kept, v)
			}
		}
		m.voices = kept
		m.mu.Unlock()
		if _, err := m.out.Write(buf.Bytes()); err != nil {
			return
		}
	}
}

func (m *musicBox) close() {
	m.out.Close()
	m.cmd.Process.Kill()
}

// ---------------------------------------------------------------- the PTY

func main() {
	volume := flag.Float64("volume", 0.6, "volume, from 0 to 1")
	noTitle := flag.Bool("no-title", false, "do not show the lyrics in the terminal title")
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		sh := os.Getenv("SHELL")
		if sh == "" {
			sh = "/bin/sh"
		}
		args = []string{sh}
	}

	var old syscall.Termios
	if err := ioctl(0, syscall.TCGETS, unsafe.Pointer(&old)); err != nil {
		fmt.Fprintln(os.Stderr, "merry-keys needs a terminal")
		os.Exit(1)
	}
	box := startMusicBox(*volume)
	if box == nil {
		fmt.Fprintln(os.Stderr, "merry-keys: no pacat, pw-cat or aplay found, the terminal bell will sing instead 🔔")
	} else {
		defer box.close()
	}

	W, H := termSize()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "MERRY_KEYS=1")
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(W), Rows: uint16(H)})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer ptmx.Close()

	raw := old
	raw.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	raw.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	raw.Cflag &^= syscall.CSIZE | syscall.PARENB
	raw.Cflag |= syscall.CS8
	raw.Cc[syscall.VMIN], raw.Cc[syscall.VTIME] = 1, 0
	ioctl(0, syscall.TCSETS, unsafe.Pointer(&raw))
	defer func() {
		ioctl(0, syscall.TCSETS, unsafe.Pointer(&old))
		if !*noTitle {
			os.Stdout.WriteString("\x1b]0;\x07")
		}
		fmt.Println("🎄 We wish you a merry Christmas, and a happy new year!")
	}()

	sig := make(chan os.Signal, 2)
	signal.Notify(sig, syscall.SIGWINCH)
	go func() {
		for range sig {
			w, h := termSize()
			pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)})
		}
	}()

	// keyboard → shell, and one note per key
	go func() {
		buf := make([]byte, 1024)
		i := 0
		muted := false
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				ptmx.Close()
				return
			}
			b := buf[:n]
			if bytes.IndexByte(b, 0x1d) >= 0 { // Ctrl-]: mute / unmute
				muted = !muted
				b = bytes.ReplaceAll(b, []byte{0x1d}, nil)
			}
			if !muted && len(b) > 0 {
				nt := song[i%len(song)]
				i++
				if box != nil {
					box.play(nt.midi)
				} else {
					os.Stdout.WriteString("\a")
				}
				if !*noTitle {
					os.Stdout.WriteString("\x1b]0;🎵 " + nt.word + "\x07")
				}
			}
			ptmx.Write(b)
		}
	}()

	io.Copy(os.Stdout, ptmx) // shell → screen, untouched
	cmd.Wait()
}
