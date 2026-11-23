// ping-pong: Pong where the ball speed is the real ICMP RTT to a host.
// Packet loss makes the ball vanish. Usage: ping-pong [host]
package main

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
	"time"
)

var rttRe = regexp.MustCompile(`time[=<]([\d.]+) ?ms`)

type pinger struct {
	mu      sync.Mutex
	rtt     float64 // ms, last answer
	lost    bool
	history []float64 // -1 = lost
	sent    int
	lostN   int
}

func (p *pinger) run(host string) {
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		out, err := exec.CommandContext(ctx, "ping", "-n", "-c", "1", "-W", "1", host).Output()
		cancel()
		m := rttRe.FindSubmatch(out)
		p.mu.Lock()
		p.sent++
		if err != nil || m == nil {
			p.lost = true
			p.lostN++
			p.history = append(p.history, -1)
		} else {
			p.rtt, _ = strconv.ParseFloat(string(m[1]), 64)
			p.lost = false
			p.history = append(p.history, p.rtt)
		}
		if len(p.history) > 200 {
			p.history = p.history[1:]
		}
		p.mu.Unlock()
		time.Sleep(400 * time.Millisecond)
	}
}

func main() {
	host := "1.1.1.1"
	if len(os.Args) > 1 {
		host = os.Args[1]
	}
	p := &pinger{rtt: 20}
	go p.run(host)

	t, err := OpenTerm(false)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer t.Close()

	const padH = 5
	fieldTop := 3
	var bx, by, vx, vy float64
	py, cpuY := 0.0, 0.0
	scoreP, scoreC := 0, 0
	rally := 1.0 // every hit speeds the ball up a little, until someone scores
	serve := func(dir float64) {
		rally = 1
		bx, by = float64(t.W)/2, float64(fieldTop+(t.H-fieldTop-3)/2)
		a := (rand.Float64() - 0.5) * 1.2
		vx, vy = dir*math.Cos(a), math.Sin(a)*0.6
	}
	serve(1)
	py = by - padH/2
	cpuY = py
	tick := time.NewTicker(33 * time.Millisecond)
	spark := []rune(" ▁▂▃▄▅▆▇█")

	for {
		bottom := t.H - 3 // last row of the field
		select {
		case k := <-t.Keys:
			switch {
			case k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q':
				return
			case k.Kind == KeyUp || k.R == 'w' || k.R == 'z':
				py -= 2
			case k.Kind == KeyDown || k.R == 's':
				py += 2
			}
			py = math.Max(float64(fieldTop), math.Min(py, float64(bottom-padH+1)))
			continue
		case <-t.Resize:
			t.Refresh()
			serve(1)
		case <-tick.C:
		}

		p.mu.Lock()
		rtt, lost := p.rtt, p.lost
		hist := append([]float64(nil), p.history...)
		sent, lostN := p.sent, p.lostN
		p.mu.Unlock()

		// the RTT is the speed, on a log scale so that a LAN still plays:
		// 1.6 ms ≈ 1.25 cells/frame, 10 ms ≈ 2.1, 30+ ms is a bullet (2.6)
		speed := math.Min(0.7+0.4*math.Log2(1+rtt), 2.6) * rally
		bx += vx * speed
		by += vy * speed
		if by < float64(fieldTop) {
			by, vy = float64(fieldTop), -vy
		}
		if by > float64(bottom) {
			by, vy = float64(bottom), -vy
		}
		// cpu: follows the ball, but is a bit lazy
		target := by - padH/2
		lazy := 0.3 + 0.3*speed // it wakes up a bit when the ball is fast
		cpuY += math.Max(-lazy, math.Min(lazy, target-cpuY))
		cpuY = math.Max(float64(fieldTop), math.Min(cpuY, float64(bottom-padH+1)))

		hit := func(padY float64) bool { return by >= padY-0.5 && by <= padY+padH-0.5 }
		if bx <= 3 && vx < 0 {
			if hit(py) {
				vx = math.Abs(vx)
				vy += (by - (py + padH/2)) * 0.15
				bx = 3
				rally = math.Min(rally*1.06, 1.8)
			} else if bx < 0 {
				scoreC++
				serve(1)
			}
		}
		if bx >= float64(t.W-4) && vx > 0 {
			if hit(cpuY) {
				vx = -math.Abs(vx)
				vy += (by - (cpuY + padH/2)) * 0.15
				bx = float64(t.W - 4)
				rally = math.Min(rally*1.06, 1.8)
			} else if bx > float64(t.W) {
				scoreP++
				serve(-1)
			}
		}

		c := NewCanvas(t.W, t.H)
		c.Fill(BgRGB(8, 12, 10))
		head := fmt.Sprintf(" 🏓 ping-pong vs %s   YOU %d — %d CPU   rtt %.1f ms   rally ×%.2f   loss %d/%d ", host, scoreP, scoreC, rtt, rally, lostN, sent)
		c.Text(0, 0, head, Bold(Green))
		for x := 0; x < t.W; x++ {
			c.Set(x, fieldTop-1, '─', Grey)
			c.Set(x, bottom+1, '─', Grey)
		}
		for y := fieldTop; y <= bottom; y += 2 {
			c.Set(t.W/2, y, '┊', RGB(60, 80, 60))
		}
		for i := 0; i < padH; i++ {
			c.Set(2, int(py)+i, '█', Cyan)
			c.Set(t.W-3, int(cpuY)+i, '█', Pink)
		}
		if lost {
			if time.Now().UnixMilli()/150%4 == 0 { // the ball flickers, mostly gone
				c.Set(int(bx), int(by), '░', Grey)
			}
			c.Text(t.W/2-9, fieldTop+1, "📉 PACKET LOSS!", Bold(Red))
		} else {
			c.Set(int(bx), int(by), '●', Bold(Yellow))
		}
		// rtt history sparkline
		maxR := 1.0
		for _, h := range hist {
			maxR = math.Max(maxR, h)
		}
		start := max(0, len(hist)-(t.W-12))
		c.Text(0, t.H-1, "rtt ", Grey)
		for i, h := range hist[start:] {
			if h < 0 {
				c.Set(4+i, t.H-1, '×', Red)
				continue
			}
			c.Set(4+i, t.H-1, spark[1+int(h/maxR*7)], Green)
		}
		c.Text(t.W-24, t.H-1, "↑/↓ or w/s move · q quit", Grey)
		c.Render(t.Out)
	}
}
