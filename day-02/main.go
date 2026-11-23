// dmesg-karaoke: sing along with your kernel.
// Lines come from dmesg, journalctl or a file, highlighted karaoke style with a bouncing ball.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var fallbackLyrics = []string{
	"Linux version 6.12.0 (root@localhost) (gcc) #1 SMP PREEMPT_DYNAMIC",
	"Command line: BOOT_IMAGE=/vmlinuz root=/dev/sda1 ro quiet splash",
	"Out of memory: Killed process 1337 (java) total-vm:42GB",
	"EXT4-fs (sda1): mounted filesystem with ordered data mode",
	"usb 1-1: new high-speed USB device number 2 using xhci_hcd",
	"eth0: Link is Down",
	"eth0: Link is Up - 1Gbps/Full - flow control rx/tx",
	"systemd[1]: Started Daily apt download activities.",
	"CPU0: Core temperature above threshold, cpu clock throttled",
	"perf: interrupt took too long (2504 > 2500), lowering kernel.perf_event_max_sample_rate",
	"BUG: soft lockup - CPU#3 stuck for 22s! [kworker/3:1:4242]",
	"nouveau 0000:01:00.0: fifo: SCHED_ERROR 0a [CTXSW_TIMEOUT]",
}

var stamp = regexp.MustCompile(`^\s*\[[^\]]*\]\s*|^\w{3} \d+ [\d:]+ \S+ (kernel: )?`)

func loadLines(file string, n int) ([]string, string) {
	var out []byte
	src := ""
	if file != "" {
		b, err := os.ReadFile(file)
		if err == nil {
			out, src = b, file
		}
	} else {
		for _, cmd := range [][]string{{"dmesg"}, {"journalctl", "-k", "-n", "300", "--no-pager"}, {"journalctl", "-n", "300", "--no-pager"}} {
			b, err := exec.Command(cmd[0], cmd[1:]...).Output()
			if err == nil && len(strings.TrimSpace(string(b))) > 0 {
				out, src = b, strings.Join(cmd, " ")
				break
			}
		}
	}
	var lines []string
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		l := strings.TrimSpace(stamp.ReplaceAllString(sc.Text(), ""))
		if l != "" && !strings.HasPrefix(l, "-- ") {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return fallbackLyrics, "the greatest kernel hits (dmesg needs root?)"
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines, src
}

// wrap splits a line into words, then into rows that fit the width.
func wrap(line string, w int) [][]string {
	var rows [][]string
	var cur []string
	width := 0
	for _, word := range strings.Fields(line) {
		if len([]rune(word)) > w {
			word = string([]rune(word)[:w-1]) + "…"
		}
		ww := StrWidth(word)
		if width > 0 && width+1+ww > w {
			rows, cur, width = append(rows, cur), nil, 0
		}
		if width > 0 {
			width++
		}
		cur = append(cur, word)
		width += ww
	}
	if len(cur) > 0 {
		rows = append(rows, cur)
	}
	return rows
}

func main() {
	impostor("dmesg") // installed as dmesg too: see impostor.go
	file := flag.String("f", "", "sing this file instead of dmesg")
	n := flag.Int("n", 40, "number of last lines to sing")
	tempo := flag.Float64("tempo", 1, "tempo multiplier (2 = twice as fast)")
	flag.Parse()

	lines, src := loadLines(*file, *n)
	t, err := OpenTerm(false)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer t.Close()

	li, wi := 0, 0 // current line, current word in line
	wordStart := time.Now()
	paused := false
	tick := time.NewTicker(40 * time.Millisecond)
	notes := []rune("♪♫♬♩")

	for {
		select {
		case k := <-t.Keys:
			switch {
			case k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q':
				return
			case k.R == ' ':
				paused = !paused
			case k.Kind == KeyRight || k.R == 'n':
				li, wi, wordStart = (li+1)%len(lines), 0, time.Now()
			case k.Kind == KeyLeft || k.R == 'p':
				li, wi, wordStart = (li-1+len(lines))%len(lines), 0, time.Now()
			case k.R == '+':
				*tempo *= 1.25
			case k.R == '-':
				*tempo /= 1.25
			}
		case <-t.Resize:
			t.Refresh()
		case <-tick.C:
		}

		maxW := max(20, t.W-10)
		rows := wrap(lines[li], maxW)
		var words []string
		for _, r := range rows {
			words = append(words, r...)
		}
		dur := time.Duration(float64(220*time.Millisecond+time.Duration(35*len(words[min(wi, len(words)-1)]))*time.Millisecond) / *tempo)
		el := time.Since(wordStart)
		if paused {
			wordStart = time.Now().Add(-el)
			el = time.Since(wordStart)
		}
		if el >= dur {
			wi++
			wordStart = time.Now()
			el = 0
			if wi >= len(words) {
				time.Sleep(time.Duration(float64(400*time.Millisecond) / *tempo))
				li, wi = (li+1)%len(lines), 0
				continue
			}
		}
		progress := float64(el) / float64(dur)

		c := NewCanvas(t.W, t.H)
		for y := 0; y < t.H; y++ { // karaoke-bar gradient
			k := float64(y) / float64(t.H)
			for x := 0; x < t.W; x++ {
				c.SetBG(x, y, ' ', "", BgRGB(int(40+60*k), 10, int(90-40*k)))
			}
		}
		title := "🎤 dmesg-karaoke"
		c.Text((t.W-StrWidth(title))/2, 1, title, Bold(Pink))
		sub := fmt.Sprintf("now singing: %s · track %d/%d · tempo ×%.2f", src, li+1, len(lines), *tempo)
		c.Text(max(0, (t.W-StrWidth(sub))/2), 2, sub, Grey)

		// previous and next lines, dimmed
		cy := t.H/2 - len(rows)/2
		if li > 0 {
			prev := wrap(lines[li-1], maxW)
			last := strings.Join(prev[len(prev)-1], " ")
			c.Text((t.W-StrWidth(last))/2, cy-4, last, RGB(110, 90, 140))
		}
		for k := 1; k <= 2; k++ {
			if li+k < len(lines) {
				nxt := strings.Join(wrap(lines[li+k], maxW)[0], " ")
				c.Text((t.W-StrWidth(nxt))/2, cy+len(rows)*2+k*2, nxt, RGB(150-30*k, 130-30*k, 190-30*k))
			}
		}

		// current line, word by word, with the ball bouncing over the current word
		idx := 0
		for ri, row := range rows {
			lineW := StrWidth(strings.Join(row, " "))
			x := (t.W - lineW) / 2
			y := cy + ri*2
			for _, w := range row {
				col := White
				switch {
				case idx < wi:
					col = Bold(Cyan)
				case idx == wi:
					col = Bold(Yellow)
				}
				c.Text(x, y, w, col)
				if idx == wi {
					// the sung part of the current word turns cyan letter by letter
					rs := []rune(w)
					done := int(progress * float64(len(rs)))
					c.Text(x, y, string(rs[:done]), Bold(Cyan))
					bx := x + int(progress*float64(StrWidth(w)))
					by := y - 1 - int(math.Round(math.Abs(math.Sin(progress*math.Pi))*1.6))
					c.Set(bx, by, '●', Bold(RGB(255, 80, 80)))
				}
				x += StrWidth(w) + 1
				idx++
			}
		}
		// dancing notes
		ph := time.Now().UnixMilli() / 300
		for i := 0; i < 6; i++ {
			x := int((int64(i)*17 + ph) % int64(max(1, t.W-2)))
			y := 4 + int((int64(i)*7+ph/2)%int64(max(1, t.H/4)))
			c.Set(x, y, notes[(i+int(ph))%len(notes)], RGB(200, 150, 255))
		}
		help := "space pause · ←/→ previous/next · +/- tempo · q quit"
		if paused {
			help = "⏸  PAUSE — " + help
		}
		c.Text(max(0, (t.W-StrWidth(help))/2), t.H-1, help, Grey)
		c.Render(t.Out)
	}
}
