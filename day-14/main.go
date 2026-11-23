// medor: a small dog walks through your terminal and poops from time to time.
// Pick it up (click or r), throw a bone (b). --overlay: your shell runs above,
// in a PTY, and Médor walks in a little street below while you work.
package main

import (
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"time"
)

// Overridable at build time: -ldflags "-X main.maxDuration=2m"
var maxDuration = ""

type poop struct {
	x    int
	born time.Time
}

const (
	walking = iota
	sitting
	sniffing
	squatting
	fetching
	chewing
)

func main() {
	overlay := flag.Bool("overlay", false, "start your shell with Médor walking below it")
	ascii := flag.Bool("ascii", false, "@ instead of 💩")
	flag.Parse()
	poo := "💩"
	if *ascii {
		poo = "@"
	}
	if *overlay {
		walkies(poo, flag.Args())
		return
	}

	t, err := OpenTerm(true)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer t.Close()
	var deadline <-chan time.Time
	if d, err := time.ParseDuration(maxDuration); err == nil && d > 0 {
		deadline = time.After(d)
	}

	x, dir, speed := 5.0, 1.0, 0.5
	state, until := walking, time.Now().Add(3*time.Second)
	var poops []poop
	picked := 0
	bone := -1.0
	bubble := ""
	var bubbleUntil time.Time
	hearts := 0
	tick := time.NewTicker(90 * time.Millisecond)
	frame := 0
	say := func(s string, d time.Duration) { bubble, bubbleUntil = s, time.Now().Add(d) }

	for {
		ground := t.H - 3
		select {
		case k := <-t.Keys:
			switch {
			case k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q':
				return
			case k.R == 'r' && len(poops) > 0:
				poops = poops[1:]
				picked++
				say("merci ! ♥", 2*time.Second)
				hearts = 10
			case k.R == 'b' && bone < 0:
				bone = float64(5 + rand.Intn(max(1, t.W-20)))
				state = fetching
				say("WOUF !", 1500*time.Millisecond)
			case k.R == 'c' || k.R == 'p': // pet the dog
				hearts = 15
				state, until = sitting, time.Now().Add(3*time.Second)
				say("♥ ♥ ♥", 2*time.Second)
			case k.Kind == KeyMouse:
				for i, p := range poops {
					if k.Y >= ground-1 && k.Y <= ground && k.X >= p.x-1 && k.X <= p.x+2 {
						poops = append(poops[:i], poops[i+1:]...)
						picked++
						say("merci ! ♥", 2*time.Second)
						break
					}
				}
				if k.X >= int(x) && k.X < int(x)+dogW && k.Y >= ground-5 && k.Y <= ground-1 {
					hearts = 15
					say("♥", time.Second)
				}
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case <-deadline:
			return
		case <-tick.C:
		}
		frame++

		// the dog's little brain
		now := time.Now()
		switch state {
		case walking:
			x += dir * speed
			if x < 1 || x > float64(t.W-dogW-1) {
				dir = -dir
				x = math.Max(1, math.Min(x, float64(t.W-dogW-1)))
			}
			if now.After(until) {
				switch r := rand.Intn(10); {
				case r < 3:
					state, until = sniffing, now.Add(2*time.Second)
					say("sniff sniff", 2*time.Second)
				case r < 5:
					state, until = sitting, now.Add(3*time.Second)
				case r < 7:
					state, until = squatting, now.Add(2500*time.Millisecond)
					say("…", 2*time.Second)
				default:
					dir = []float64{-1, 1}[rand.Intn(2)]
					speed = 0.4 + rand.Float64()*0.5
					until = now.Add(time.Duration(2+rand.Intn(5)) * time.Second)
				}
			}
		case sitting, sniffing, chewing:
			if now.After(until) {
				state, until = walking, now.Add(time.Duration(2+rand.Intn(4))*time.Second)
			}
		case squatting:
			if now.After(until) {
				px := int(x) + 1
				if dir < 0 {
					px = int(x) + dogW - 3
				}
				poops = append(poops, poop{px, now})
				state, until = walking, now.Add(time.Duration(3+rand.Intn(4))*time.Second)
				say("ouf.", 1500*time.Millisecond)
			}
		case fetching:
			target := bone - 6
			if math.Abs(target-x) < 1.2 {
				bone = -1
				state, until = chewing, now.Add(4*time.Second)
				say("miam crunch crunch", 3*time.Second)
			} else {
				dir = math.Copysign(1, target-x)
				x += dir * 1.4
			}
		}

		c := NewCanvas(t.W, t.H)
		c.Fill(BgRGB(135, 190, 235))
		for y := ground + 1; y < t.H; y++ { // the sidewalk
			for xx := 0; xx < t.W; xx++ {
				ch := ' '
				if (xx+y*3)%9 == 0 {
					ch = '·'
				}
				c.SetBG(xx, y, ch, Grey, BgRGB(170, 165, 160))
			}
		}
		for xx := 0; xx < t.W; xx++ {
			c.SetBG(xx, ground+1, '▔', RGB(120, 120, 120), BgRGB(170, 165, 160))
		}
		// a tree and a lamppost, for the dog
		drawScenery(c, t.W, ground)
		c.Text(t.W-6, 1, "☀", Bold(Yellow))

		for _, p := range poops {
			c.Text(p.x, ground, poo, Brown)
			if time.Since(p.born) > 4*time.Second && frame%8 < 4 { // stinks after a while
				c.Text(p.x, ground-1, "~", RGB(120, 140, 60))
			}
		}
		if bone >= 0 {
			c.Text(int(bone), ground, "═o", Bold(White))
		}

		drawDog(c, int(x), ground, state, frame, dir)
		dy := ground - 4
		if hearts > 0 {
			hearts--
			c.Text(int(x)+dogW/2, dy-1-(15-hearts)/5, "♥", Bold(Red))
		}
		if time.Now().Before(bubbleUntil) {
			bx := int(x) + dogW
			if dir < 0 {
				bx = int(x) - StrWidth(bubble) - 2
			}
			c.Text(max(0, bx), dy-1, "("+bubble+")", Bold(White))
		}
		status := fmt.Sprintf(" 🐕 Médor · %d on the sidewalk · %d picked up ", len(poops), picked)
		c.Text(0, 0, status, Bold(RGB(30, 30, 60)))
		help := "r/click pick up · b throw a bone · c pet · q quit"
		c.Text(t.W-StrWidth(help)-1, t.H-1, help, RGB(60, 60, 60))
		if len(poops) >= 8 {
			c.Text(2, 2, "😠 Le voisin n'est pas content. Ramassez, enfin !", Bold(Red))
		}
		c.Render(t.Out)
	}
}
