// log-snake: Snake where the food is ERROR lines tailed live from your logs.
// The longer the snake, the worse your day.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// Overridable at build time: -ldflags "-X main.maxDuration=3m"
var maxDuration = ""

var (
	errRe  = regexp.MustCompile(`(?i)\b(error|err|crit|critical|fatal|panic|exception|failed|oom|segfault)\b`)
	warnRe = regexp.MustCompile(`(?i)\b(warn|warning|timeout|retry|deprecated)\b`)
)

// tailFile follows a file like tail -F.
func tailFile(path string, out chan<- string) {
	var off int64 = -1
	for {
		f, err := os.Open(path)
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		fi, _ := f.Stat()
		if off < 0 || fi.Size() < off { // first time: start at the end; truncated: restart
			off = fi.Size()
			if off < 0 {
				off = 0
			}
		}
		f.Seek(off, io.SeekStart)
		r := bufio.NewReader(f)
		for {
			line, err := r.ReadString('\n')
			if len(line) > 0 && strings.HasSuffix(line, "\n") {
				off += int64(len(line))
				out <- strings.TrimSpace(line)
				continue
			}
			if err != nil {
				time.Sleep(300 * time.Millisecond)
				if fi2, err := os.Stat(path); err != nil || fi2.Size() < off || !os.SameFile(fi, fi2) {
					break // rotated or truncated
				}
				r.Reset(f)
				f.Seek(off, io.SeekStart)
			}
		}
		f.Close()
	}
}

func tailCmd(cmdline string, out chan<- string) {
	cmd := exec.Command("sh", "-c", cmdline)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	cmd.Stderr = nil
	if cmd.Start() != nil {
		return
	}
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		out <- sc.Text()
	}
}

func demo(out chan<- string) {
	svc := []string{"nginx", "api", "postgres", "kubelet", "nova-compute", "neutron-agent", "cron", "sshd", "redis"}
	ok := []string{"GET /health 200 3ms", "connection accepted", "job finished in 1.2s", "cache hit ratio 0.97", "user arnaud logged in", "backup completed", "heartbeat ok"}
	warn := []string{"WARNING slow query (2.3s)", "WARN retry 3/5 on upstream", "timeout talking to rabbitmq, retrying", "DEPRECATED config option used"}
	bad := []string{"ERROR connection refused", "CRITICAL disk full on /var", "FATAL could not bind :8080", "panic: runtime error: nil pointer dereference", "ERROR OOM killed worker 4", "ERROR certificate has expired", "Exception in thread main java.lang.OutOfMemoryError", "ERROR it was DNS"}
	for {
		time.Sleep(time.Duration(300+rand.Intn(1200)) * time.Millisecond)
		s := svc[rand.Intn(len(svc))]
		var m string
		switch r := rand.Intn(10); {
		case r < 3:
			m = bad[rand.Intn(len(bad))]
		case r < 5:
			m = warn[rand.Intn(len(warn))]
		default:
			m = ok[rand.Intn(len(ok))]
		}
		out <- fmt.Sprintf("%s %s[%d]: %s", time.Now().Format("15:04:05"), s, 1000+rand.Intn(9000), m)
	}
}

type pt struct{ x, y int }

type food struct {
	pt
	line string
	bad  bool // error (worth 3) or warning (worth 1)
	born time.Time
}

func main() {
	file := flag.String("f", "", "log file to follow (like tail -F)")
	cmdline := flag.String("cmd", "", "command whose output to follow, e.g. 'journalctl -f'")
	demoMode := flag.Bool("demo", false, "fake logs (default when no -f/-cmd)")
	flag.Parse()
	lines := make(chan string, 256)
	src := "demo logs"
	switch {
	case *file != "":
		src = *file
		go tailFile(*file, lines)
	case *cmdline != "":
		src = *cmdline
		go tailCmd(*cmdline, lines)
	default:
		_ = demoMode
		go demo(lines)
	}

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

	var (
		snake   []pt
		dir     pt
		next    pt
		foods   []food
		eaten   []string
		recent  []string
		dead    bool
		ignored int
		errorsN int
		grow    int
	)
	fieldW := func() int { return max(10, (t.W-2)/2) }
	fieldH := func() int { return max(5, t.H-10) }
	reset := func() {
		snake = []pt{{fieldW() / 2, fieldH() / 2}, {fieldW()/2 - 1, fieldH() / 2}, {fieldW()/2 - 2, fieldH() / 2}}
		dir, next = pt{1, 0}, pt{1, 0}
		foods, eaten, dead, grow, ignored, errorsN = nil, nil, false, 0, 0, 0
	}
	reset()
	tick := time.NewTicker(110 * time.Millisecond)

	for {
		select {
		case k := <-t.Keys:
			switch {
			case k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q':
				return
			case k.R == 'r' && dead:
				reset()
			case (k.Kind == KeyUp || k.R == 'z' || k.R == 'w') && dir.y == 0:
				next = pt{0, -1}
			case (k.Kind == KeyDown || k.R == 's') && dir.y == 0:
				next = pt{0, 1}
			case (k.Kind == KeyLeft || k.R == 'a') && dir.x == 0:
				next = pt{-1, 0}
			case (k.Kind == KeyRight || k.R == 'd') && dir.x == 0:
				next = pt{1, 0}
			}
			continue
		case <-t.Resize:
			t.Refresh()
			reset()
		case <-deadline:
			return
		case l := <-lines:
			recent = append(recent, l)
			if len(recent) > 50 {
				recent = recent[1:]
			}
			bad, warn := errRe.MatchString(l), warnRe.MatchString(l)
			if (bad || warn) && !dead {
				if bad {
					errorsN++
				}
				p := pt{rand.Intn(fieldW()), rand.Intn(fieldH())}
				foods = append(foods, food{p, l, bad, time.Now()})
			}
			continue
		case <-tick.C:
		}

		W, H := fieldW(), fieldH()
		if !dead {
			dir = next
			head := pt{snake[0].x + dir.x, snake[0].y + dir.y}
			if head.x < 0 || head.y < 0 || head.x >= W || head.y >= H {
				dead = true
			}
			for _, s := range snake[:len(snake)-1] {
				if s == head {
					dead = true
				}
			}
			if !dead {
				snake = append([]pt{head}, snake...)
				for i, f := range foods {
					if f.pt == head {
						if f.bad {
							grow += 3
						} else {
							grow++
						}
						eaten = append(eaten, f.line)
						foods = append(foods[:i], foods[i+1:]...)
						break
					}
				}
				if grow > 0 {
					grow--
				} else {
					snake = snake[:len(snake)-1]
				}
			}
			kept := foods[:0]
			for _, f := range foods { // unanswered alerts rot after 30s
				if time.Since(f.born) < 30*time.Second {
					kept = append(kept, f)
				} else {
					ignored++
				}
			}
			foods = kept
		}

		c := NewCanvas(t.W, t.H)
		ox, oy := 1, 1
		c.Fill(BgRGB(12, 14, 18))
		for y := 0; y < H; y++ {
			for x := 0; x < W; x++ {
				c.SetBG(ox+2*x, oy+y, ' ', "", BgRGB(20, 26, 30))
				c.SetBG(ox+2*x+1, oy+y, ' ', "", BgRGB(20, 26, 30))
			}
		}
		for _, f := range foods {
			col, ch := Yellow, "⚠"
			if f.bad {
				col, ch = Bold(Red), "✖"
			}
			c.Text(ox+2*f.x, oy+f.y, ch, col)
		}
		for i, s := range snake {
			g := 220 - min(i*6, 150)
			col := RGB(60, g, 90)
			ch := "██"
			if i == 0 {
				col, ch = Bold(RGB(120, 255, 140)), "▓▓"
				if dead {
					col, ch = Bold(Red), "XX"
				}
			}
			c.Text(ox+2*s.x, oy+s.y, ch, col)
		}
		// mood of the day, from the length of the snake
		moods := []string{"Belle journée ☀", "Ça va encore", "Journée chargée", "Mauvaise journée", "Journée pourrie 💀", "Démission imminente 🔥"}
		mood := moods[min(len(moods)-1, (len(snake)-3)/6)]
		head := fmt.Sprintf(" 🐍 log-snake · %s · length %d · errors eaten %d · ignored alerts %d · %s ", src, len(snake), len(eaten), ignored, mood)
		c.Text(0, 0, head, Bold(White))
		// the log panel
		py := oy + H + 1
		c.Text(1, py, "─ last eaten ─", Grey)
		for i := 0; i < 2 && i < len(eaten); i++ {
			l := eaten[len(eaten)-1-i]
			c.Text(1, py+1+i, "🍴 "+trunc(l, t.W-6), RGB(255, 140, 140))
		}
		c.Text(1, py+3, "─ live logs ─", Grey)
		for i := 0; i < 4 && i < len(recent); i++ {
			l := recent[len(recent)-1-i]
			col := RGB(100, 110, 120)
			if errRe.MatchString(l) {
				col = RGB(220, 90, 90)
			} else if warnRe.MatchString(l) {
				col = RGB(210, 180, 80)
			}
			c.Text(1, py+4+i, trunc(l, t.W-3), col)
		}
		if dead {
			msg := fmt.Sprintf("💥 INCIDENT NON RÉSOLU — the snake ate %d alerts before crashing. r: restart · q: quit", len(eaten))
			c.Text(max(0, (t.W-StrWidth(msg))/2), oy+H/2, msg, Bold(RGB(255, 220, 220)))
		}
		c.Render(t.Out)
	}
}

func trunc(s string, w int) string {
	r := []rune(s)
	if w > 1 && len(r) > w {
		return string(r[:w-1]) + "…"
	}
	return s
}
