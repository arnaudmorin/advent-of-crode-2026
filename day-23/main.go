// sobriety-gate: an SSH gate that keeps drunk people off production.
// Hooked as an sshd ForceCommand: before your shell (or command) starts, solve a
// quick puzzle against the clock. 3 failures and you are locked out for 15 minutes.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log/syslog"
	"math/rand"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Overridable at build time: -ldflags "-X main.maxDuration=3m"
var maxDuration = ""

type config struct {
	hosts               *regexp.Regexp
	lockout             time.Duration
	attempts            int
	bypassFile          string
	allowNonInteractive bool
	stateDir            string
}

func loadConfig(path string) config {
	c := config{hosts: regexp.MustCompile(`.*`), lockout: 15 * time.Minute, attempts: 3,
		bypassFile: "/etc/sobriety-gate.bypass", allowNonInteractive: true, stateDir: "/var/tmp/sobriety-gate"}
	f, err := os.Open(path)
	if err != nil {
		return c
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(strings.SplitN(sc.Text(), "#", 2)[0])
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "hosts":
			if re, err := regexp.Compile(v); err == nil {
				c.hosts = re
			}
		case "lockout":
			if d, err := time.ParseDuration(v); err == nil {
				c.lockout = d
			}
		case "attempts":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				c.attempts = n
			}
		case "bypass_file":
			c.bypassFile = v
		case "allow_non_interactive":
			c.allowNonInteractive = v == "true" || v == "yes"
		case "state_dir":
			c.stateDir = v
		}
	}
	return c
}

func loginShell() string {
	u, err := user.Current()
	if err == nil {
		if b, err := os.ReadFile("/etc/passwd"); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				f := strings.Split(l, ":")
				if len(f) >= 7 && f[0] == u.Username && f[6] != "" && !strings.Contains(f[6], "sobriety-gate") {
					return f[6]
				}
			}
		}
	}
	if s := os.Getenv("SHELL"); s != "" && !strings.Contains(s, "sobriety-gate") {
		return s
	}
	return "/bin/bash"
}

// welcome hands over to the real shell or the original ssh command.
func welcome() {
	sh := loginShell()
	if cmd := os.Getenv("SSH_ORIGINAL_COMMAND"); cmd != "" {
		syscall.Exec(sh, []string{filepath.Base(sh), "-c", cmd}, os.Environ())
	}
	syscall.Exec(sh, []string{"-" + filepath.Base(sh)}, os.Environ())
	fmt.Fprintln(os.Stderr, "sobriety-gate: cannot exec", sh)
	os.Exit(1)
}

func logAuth(msg string) {
	if w, err := syslog.New(syslog.LOG_AUTH|syslog.LOG_WARNING, "sobriety-gate"); err == nil {
		w.Warning(msg)
		w.Close()
	}
}

func lockFile(c config, who string) string { return filepath.Join(c.stateDir, who+".lock") }

func lockedUntil(c config, who string) time.Time {
	b, err := os.ReadFile(lockFile(c, who))
	if err != nil {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, strings.TrimSpace(string(b)))
	return t
}

// ---------------------------------------------------------------- puzzles

type puzzle struct {
	title, question string
	answer          string
	limit           time.Duration
	kind            string // "type", "reflex", "memory"
	show            time.Duration
}

var sentences = []string{"je ne suis pas ivre", "la prod c'est sacre", "pas de deploy ce soir", "un dernier verre", "le DNS est innocent"}

func newPuzzle(r *rand.Rand) puzzle {
	switch r.Intn(4) {
	case 0:
		a, b, c := 7+r.Intn(13), 3+r.Intn(7), r.Intn(30)
		return puzzle{"Mental arithmetic", fmt.Sprintf("%d × %d − %d = ?", a, b, c), strconv.Itoa(a*b - c), 12 * time.Second, "type", 0}
	case 1:
		s := sentences[r.Intn(len(sentences))]
		rs := []rune(s)
		for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 {
			rs[i], rs[j] = rs[j], rs[i]
		}
		return puzzle{"Backwards", "Type this sentence backwards:  « " + s + " »", string(rs), 25 * time.Second, "type", 0}
	case 2:
		return puzzle{"Reflexes", "Press SPACE as soon as the light turns GREEN. Not before.", "", 8 * time.Second, "reflex", time.Duration(1500+r.Intn(3500)) * time.Millisecond}
	}
	d := ""
	for i := 0; i < 6; i++ {
		d += strconv.Itoa(r.Intn(10))
	}
	return puzzle{"Memory", "Memorize these digits:", d, 12 * time.Second, "memory", 3 * time.Second}
}

// run plays one puzzle; it returns ok and a comment.
func run(t *Term, p puzzle, attempt, attempts int, host string, demo bool) (bool, string) {
	start := time.Now()
	var input []rune
	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	green := time.Time{}
	for {
		el := time.Since(start)
		select {
		case k := <-t.Keys:
			if k.Kind == KeyCtrlC || k.Kind == KeyEsc {
				return false, "gave up"
			}
			switch p.kind {
			case "reflex":
				if k.R == ' ' || k.Kind == KeyEnter {
					if el < p.show {
						return false, "too early! Somebody is jumpy tonight."
					}
					rt := time.Since(green)
					if rt > 700*time.Millisecond {
						return false, fmt.Sprintf("%d ms. Too slow, sir.", rt.Milliseconds())
					}
					return true, fmt.Sprintf("%d ms. Sharp!", rt.Milliseconds())
				}
			default:
				if p.kind == "memory" && el < p.show {
					continue
				}
				switch k.Kind {
				case KeyEnter:
					if strings.EqualFold(strings.TrimSpace(string(input)), p.answer) {
						return true, "correct"
					}
					return false, fmt.Sprintf("wrong (expected %s)", p.answer)
				case KeyBackspace:
					if len(input) > 0 {
						input = input[:len(input)-1]
					}
				case KeyRune:
					input = append(input, k.R)
				}
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case <-tick.C:
		}
		if el > p.limit+p.show {
			return false, "too slow"
		}

		c := NewCanvas(t.W, t.H)
		c.Fill(BgRGB(15, 15, 25))
		bw := min(76, t.W-4)
		ox, oy := (t.W-bw)/2, max(1, t.H/2-8)
		head := "🍺 SOBRIETY GATE — " + host
		if demo {
			head += " (demo)"
		}
		c.Text(ox, oy, head, Bold(RGB(255, 200, 80)))
		c.Text(ox, oy+1, "This is a production server. Prove you are fit to touch it.", Grey)
		c.Text(ox, oy+3, fmt.Sprintf("Attempt %d/%d · %s", attempt, attempts, p.title), Bold(White))
		left := p.limit + p.show - el
		// the timer bar
		frac := float64(left) / float64(p.limit+p.show)
		bar := int(frac * float64(bw))
		col := Green
		if frac < 0.5 {
			col = Yellow
		}
		if frac < 0.25 {
			col = Red
		}
		c.Text(ox, oy+4, strings.Repeat("█", bar)+strings.Repeat("░", bw-bar), col)
		c.Text(ox, oy+6, p.question, White)
		switch p.kind {
		case "reflex":
			light, lc := "●  WAIT", Bold(Red)
			if el >= p.show {
				if green.IsZero() {
					green = time.Now()
				}
				light, lc = "●  GO GO GO!", Bold(Green)
			}
			c.Text(ox+4, oy+8, light, lc)
		case "memory":
			if el < p.show {
				c.Text(ox+4, oy+8, strings.Join(strings.Split(p.answer, ""), " "), Bold(RGB(120, 200, 255)))
			} else {
				c.Text(ox+4, oy+8, "Now type them, then Enter:", White)
				c.Text(ox+4, oy+9, "> "+string(input)+"▏", Bold(RGB(255, 230, 150)))
			}
		default:
			c.Text(ox+4, oy+8, "> "+string(input)+"▏", Bold(RGB(255, 230, 150)))
		}
		c.Text(ox, oy+12, "Esc: give up", Grey)
		c.Render(t.Out)
	}
}

func message(t *Term, lines []string, col string, wait time.Duration) {
	c := NewCanvas(t.W, t.H)
	c.Fill(BgRGB(15, 15, 25))
	y := t.H/2 - len(lines)/2
	for i, l := range lines {
		c.Text(max(0, (t.W-StrWidth(l))/2), y+i, l, col)
	}
	c.Render(t.Out)
	select {
	case <-time.After(wait):
	case <-t.Keys:
	}
}

func main() {
	cfgPath := flag.String("config", "/etc/sobriety-gate.conf", "configuration file")
	demo := flag.Bool("demo", false, "play the puzzles, never exec a shell (safe for an anonymous ssh account)")
	flag.Parse()
	cfg := loadConfig(*cfgPath)
	host, _ := os.Hostname()
	who := "unknown"
	if u, err := user.Current(); err == nil {
		who = u.Username
	}

	if !*demo {
		if !cfg.hosts.MatchString(host) {
			welcome() // not a prod host: drink responsibly, but go ahead
		}
		if _, err := os.Stat(cfg.bypassFile); err == nil {
			logAuth(fmt.Sprintf("break-glass: %s bypassed the gate on %s (%s exists)", who, host, cfg.bypassFile))
			welcome()
		}
		if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice == 0 {
			if cfg.allowNonInteractive {
				welcome() // scp, rsync, ansible: they don't drink
			}
			fmt.Fprintln(os.Stderr, "sobriety-gate: interactive sessions only")
			os.Exit(1)
		}
		if until := lockedUntil(cfg, who); time.Now().Before(until) {
			fmt.Printf("🍺 Locked out until %s. Drink some water. 💧\n", until.Local().Format("15:04:05"))
			os.Exit(1)
		}
	}

	t, err := OpenTerm(false)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	for attempt := 1; attempt <= cfg.attempts; attempt++ {
		ok, why := run(t, newPuzzle(rng), attempt, cfg.attempts, host, *demo)
		if why == "gave up" {
			t.Close()
			fmt.Println("Wise choice. Go to bed. 🛏")
			os.Exit(1)
		}
		if ok {
			message(t, []string{"✅ " + why, "", "Access granted. Be careful out there."}, Bold(Green), 1500*time.Millisecond)
			t.Close()
			if *demo {
				fmt.Println("(demo: no shell for you, but you passed. 🎉)")
				return
			}
			logAuth(fmt.Sprintf("%s passed the sobriety test on %s (attempt %d)", who, host, attempt))
			welcome()
		}
		message(t, []string{"❌ " + why, "", fmt.Sprintf("%d attempt(s) left.", cfg.attempts-attempt)}, Bold(Red), 2*time.Second)
	}
	until := time.Now().Add(cfg.lockout)
	if !*demo {
		os.MkdirAll(cfg.stateDir, 0o1777)
		os.WriteFile(lockFile(cfg, who), []byte(until.Format(time.RFC3339)), 0o600)
		logAuth(fmt.Sprintf("too many 🍺: %s failed the sobriety test %d times on %s, locked out until %s", who, cfg.attempts, host, until.Format(time.RFC3339)))
	}
	message(t, []string{"🍺🍺🍺 TOO MANY BEERS 🍺🍺🍺", "", fmt.Sprintf("Locked out for %s. This incident has been reported to syslog.", cfg.lockout), "Drink some water. Call a colleague. Go to bed."}, Bold(Red), 4*time.Second)
	t.Close()
	os.Exit(1)
}
