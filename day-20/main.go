// matrix-logs: a log viewer in the style of the Matrix digital rain.
// Every log line falls as a column of green glyphs; ERROR and WARN lines fall
// in red and amber, and freeze, readable, at the bottom when they land.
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
	errRe  = regexp.MustCompile(`(?i)\b(error|err|crit|critical|fatal|panic|exception|failed|oom)\b`)
	warnRe = regexp.MustCompile(`(?i)\b(warn|warning|timeout|retry|deprecated)\b`)
	kana   = []rune("ｦｧｨｩｪｫｬｭｮｯｱｲｳｴｵｶｷｸｹｺｻｼｽｾｿﾀﾁﾂﾃﾄﾅﾆﾇﾈﾉﾊﾋﾌﾍﾎﾏﾐﾑﾒﾓﾔﾕﾖﾗﾘﾙﾚﾛﾜﾝ0123456789Z:.=*+-<>¦")
)

const (
	kNoise = iota
	kInfo
	kWarn
	kErr
)

type drop struct {
	x       int
	y       float64
	speed   float64
	text    []rune
	kind    int
	line    string
	landed  bool
	matches bool
}

func follow(r io.Reader, out chan<- string) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		out <- sc.Text()
	}
}

func tailFile(path string, out chan<- string) {
	cmd := exec.Command("tail", "-n", "20", "-F", path) // crade: let tail do the hard part
	p, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		out <- "ERROR cannot follow " + path
		return
	}
	follow(p, out)
}

func demo(out chan<- string) {
	svc := []string{"nginx", "api", "postgres", "kubelet", "nova-compute", "neutron-agent", "keystone", "sshd", "redis", "zion-gate"}
	ok := []string{"GET /health 200 3ms", "connection accepted from 10.0.0.42", "job finished in 1.2s", "cache hit ratio 0.97", "follow the white rabbit", "user neo logged in", "backup completed", "heartbeat ok", "knock knock, Neo"}
	warn := []string{"WARNING slow query (2.3s)", "WARN retry 3/5 on upstream", "timeout talking to the oracle, retrying", "DEPRECATED red pill API used"}
	bad := []string{"ERROR agent smith detected in pod api-7f9c", "CRITICAL disk full on /var", "FATAL could not bind :8080", "panic: there is no spoon", "ERROR OOM killed worker 4", "ERROR certificate has expired", "ERROR it was DNS"}
	for {
		time.Sleep(time.Duration(80+rand.Intn(400)) * time.Millisecond)
		var m string
		switch r := rand.Intn(12); {
		case r < 2:
			m = bad[rand.Intn(len(bad))]
		case r < 4:
			m = warn[rand.Intn(len(warn))]
		default:
			m = ok[rand.Intn(len(ok))]
		}
		out <- fmt.Sprintf("%s %s[%d]: %s", time.Now().Format("15:04:05"), svc[rand.Intn(len(svc))], 1000+rand.Intn(9000), m)
	}
}

func main() {
	var files multi
	flag.Var(&files, "f", "file to follow (repeatable)")
	cmdline := flag.String("cmd", "", "command to follow, e.g. 'journalctl -f'")
	demoMode := flag.Bool("demo", false, "fake logs (default when nothing else is given and stdin is a terminal)")
	flag.Parse()

	lines := make(chan string, 1024)
	src := "demo"
	stdinPiped := false
	if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice == 0 {
		stdinPiped = true
	}
	switch {
	case len(files) > 0:
		src = strings.Join(files, ", ")
		for _, f := range files {
			go tailFile(f, lines)
		}
	case *cmdline != "":
		src = *cmdline
		cmd := exec.Command("sh", "-c", *cmdline)
		p, _ := cmd.StdoutPipe()
		if cmd.Start() == nil {
			go follow(p, lines)
		}
	case stdinPiped && !*demoMode:
		src = "stdin"
		go follow(os.Stdin, lines)
	default:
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

	var drops []*drop
	var frozen []string
	var filter *regexp.Regexp
	typing := false
	var query []rune
	paused := false
	speed := 1.0
	count := 0
	tick := time.NewTicker(50 * time.Millisecond)

	newDrop := func(line string, kind int) *drop {
		text := []rune(line)
		if len(text) > 60 {
			text = text[:60]
		}
		return &drop{x: rand.Intn(max(1, t.W)), y: -float64(rand.Intn(10)), speed: 0.4 + rand.Float64()*0.6, text: text, kind: kind, line: line}
	}

	for {
		select {
		case k := <-t.Keys:
			if typing {
				switch k.Kind {
				case KeyEnter:
					typing = false
					filter = nil
					if len(query) > 0 {
						if re, err := regexp.Compile("(?i)" + string(query)); err == nil {
							filter = re
						}
					}
				case KeyEsc:
					typing, query, filter = false, nil, nil
				case KeyBackspace:
					if len(query) > 0 {
						query = query[:len(query)-1]
					}
				case KeyRune:
					query = append(query, k.R)
				case KeyCtrlC:
					return
				}
				continue
			}
			switch {
			case k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q':
				return
			case k.R == 'p' || k.R == ' ':
				paused = !paused
			case k.R == '/':
				typing, query = true, nil
			case k.R == '+':
				speed = min(speed*1.3, 6)
			case k.R == '-':
				speed = max(speed/1.3, 0.1)
			case k.R == 'c':
				frozen = nil
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case <-deadline:
			return
		case <-tick.C:
		}
		frozenH := min(6, max(2, t.H/5))
		rainH := t.H - frozenH - 1

		// new lines become drops (errors always, the rest if there is room)
		for i := 0; i < 20 && !paused; i++ {
			select {
			case l := <-lines:
				count++
				kind := kInfo
				if errRe.MatchString(l) {
					kind = kErr
				} else if warnRe.MatchString(l) {
					kind = kWarn
				}
				if kind != kInfo || len(drops) < t.W*2 {
					d := newDrop(l, kind)
					d.matches = filter == nil || filter.MatchString(l)
					drops = append(drops, d)
				}
			default:
				i = 20
			}
		}
		if !paused && len(drops) < t.W/2 && rand.Intn(2) == 0 { // pure noise, for the atmosphere
			n := make([]rune, 8+rand.Intn(20))
			for i := range n {
				n[i] = kana[rand.Intn(len(kana))]
			}
			d := newDrop(string(n), kNoise)
			d.matches = true
			drops = append(drops, d)
		}

		c := NewCanvas(t.W, t.H)
		c.Fill(BgRGB(0, 0, 0))
		kept := drops[:0]
		for _, d := range drops {
			if !paused {
				d.y += d.speed * speed
				if rand.Intn(8) == 0 && d.kind == kNoise { // glyphs flicker
					d.text[rand.Intn(len(d.text))] = kana[rand.Intn(len(kana))]
				}
			}
			head := int(d.y)
			L := len(d.text)
			for i := 0; i < L; i++ {
				y := head - (L - 1 - i)
				if y < 0 || y >= rainH {
					continue
				}
				ch := d.text[i]
				if !d.matches || (filter != nil && d.kind == kNoise) {
					ch = kana[(i*7+int(d.y))%len(kana)] // dissolved
				}
				dist := L - 1 - i
				fade := 1 - float64(dist)/float64(L+4)
				var col string
				switch {
				case dist == 0:
					col = Bold(RGB(220, 255, 220))
				case d.kind == kErr && d.matches:
					col = RGB(int(255*fade), int(40*fade), int(40*fade))
				case d.kind == kWarn && d.matches:
					col = RGB(int(255*fade), int(170*fade), 0)
				case !d.matches:
					col = RGB(0, int(70*fade), 0)
				default:
					col = RGB(0, int(60+180*fade), int(40*fade))
				}
				c.Set(d.x, y, ch, col)
			}
			if !d.landed && head >= rainH-1 {
				d.landed = true
				if (d.kind == kErr || d.kind == kWarn) && d.matches {
					frozen = append(frozen, d.line)
					if len(frozen) > 50 {
						frozen = frozen[1:]
					}
				}
			}
			if head-L < rainH {
				kept = append(kept, d)
			}
		}
		drops = kept

		// the frozen alerts, readable at last
		for x := 0; x < t.W; x++ {
			c.Set(x, rainH, '▁', RGB(0, 90, 0))
		}
		for i := 0; i < frozenH && i < len(frozen); i++ {
			l := frozen[len(frozen)-1-i]
			col := RGB(255, 170, 0)
			if errRe.MatchString(l) {
				col = Bold(RGB(255, 70, 70))
			}
			if len([]rune(l)) > t.W-2 {
				l = string([]rune(l)[:t.W-3]) + "…"
			}
			c.Text(1, rainH+1+i, l, col)
		}
		status := fmt.Sprintf(" %s · %d lines · speed ×%.1f · p pause · / filter · +/- speed · c clear · q quit ", src, count, speed)
		if paused {
			status = " ⏸ PAUSED ·" + status
		}
		if filter != nil {
			status = " filter: " + filter.String()[4:] + " ·" + status
		}
		if typing {
			status = " /" + string(query) + "▏  (Enter apply · Esc clear)"
		}
		c.Text(0, t.H-1, status, RGB(0, 200, 0))
		c.Render(t.Out)
	}
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(s string) error { *m = append(*m, s); return nil }
