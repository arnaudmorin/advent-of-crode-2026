// snowfall: ssh snow@ip — snow falls on a night skyline and piles up.
// Every connected session adds snow to a shared pile (a file in /var/tmp),
// so the more people are connected, the deeper the snow. A snowplow clears it now and then.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// Overridable at build time: -ldflags "-X main.maxDuration=2m"
var maxDuration = ""

const buckets = 240 // the pile is stored in screen-independent buckets

type state struct {
	Pile   [buckets]float64 `json:"pile"`
	Plowed int64            `json:"plowed"`
	Total  int64            `json:"total"` // flakes landed, ever
}

type store struct{ dir string }

func (s store) update(add *[buckets]float64, plowAt float64, landed int64) state {
	os.MkdirAll(filepath.Join(s.dir, "sessions"), 0o1777)
	lock, err := os.OpenFile(filepath.Join(s.dir, "lock"), os.O_CREATE|os.O_RDWR, 0o666)
	var st state
	if err != nil {
		return st
	}
	defer lock.Close()
	syscall.Flock(int(lock.Fd()), syscall.LOCK_EX)
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	if b, err := os.ReadFile(filepath.Join(s.dir, "pile.json")); err == nil {
		json.Unmarshal(b, &st)
	}
	sum := 0.0
	for i := range st.Pile {
		st.Pile[i] += add[i]
		add[i] = 0
		sum += st.Pile[i]
	}
	st.Total += landed
	if sum/buckets > plowAt { // too much snow: call the snowplow
		st.Pile = [buckets]float64{}
		st.Plowed = time.Now().UnixMilli()
	}
	b, _ := json.Marshal(st)
	tmp := filepath.Join(s.dir, fmt.Sprintf("pile.%d.tmp", os.Getpid()))
	if os.WriteFile(tmp, b, 0o666) == nil {
		os.Rename(tmp, filepath.Join(s.dir, "pile.json"))
	}
	return st
}

// sessions touches our own session file and counts the live ones.
func (s store) sessions() int {
	me := filepath.Join(s.dir, "sessions", strconv.Itoa(os.Getpid()))
	os.WriteFile(me, nil, 0o666)
	now := time.Now()
	os.Chtimes(me, now, now)
	n := 0
	entries, _ := os.ReadDir(filepath.Join(s.dir, "sessions"))
	for _, e := range entries {
		if fi, err := e.Info(); err == nil {
			if now.Sub(fi.ModTime()) < 5*time.Second {
				n++
			} else if now.Sub(fi.ModTime()) > time.Minute {
				os.Remove(filepath.Join(s.dir, "sessions", e.Name()))
			}
		}
	}
	return max(n, 1)
}

func (s store) leave() { os.Remove(filepath.Join(s.dir, "sessions", strconv.Itoa(os.Getpid()))) }

// the skyline lives in bucket space, so every session sees the same city
type building struct {
	from, to, h int
	seed        int64
}

func skyline() []building {
	r := rand.New(rand.NewSource(2026))
	var bs []building
	for x := 0; x < buckets; {
		w := 8 + r.Intn(18)
		bs = append(bs, building{x, min(x+w, buckets), 3 + r.Intn(10), r.Int63()})
		x += w + r.Intn(4)
	}
	return bs
}

type flake struct{ x, y, v float64 }

func main() {
	stateDir := flag.String("state", envOr("SNOWFALL_STATE", "/var/tmp/snowfall"), "shared state directory")
	msg := flag.String("m", os.Getenv("SNOWFALL_MESSAGE"), "message shown under the snow")
	flag.Parse()
	st := store{*stateDir}
	defer st.leave()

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

	city := skyline()
	var pending [buckets]float64
	var landed int64
	cur := st.update(&pending, 1e9, 0)
	lastPlow := cur.Plowed
	var plowStart time.Time
	var oldPile [buckets]float64
	sessions := st.sessions()
	var flakes []flake
	tick := time.NewTicker(60 * time.Millisecond)
	sync := time.NewTicker(700 * time.Millisecond)
	frame := 0

	for {
		select {
		case k := <-t.Keys:
			if k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q' {
				return
			}
			if k.R == ' ' { // shake the sky
				for i := 0; i < 200; i++ {
					flakes = append(flakes, flake{rand.Float64() * float64(t.W), rand.Float64() * float64(t.H/2), 0.2 + rand.Float64()*0.4})
				}
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case <-deadline:
			return
		case <-sync.C:
			sessions = st.sessions()
			plowAt := float64(t.H) * 0.22 // mean pile height (rows) that calls the plow
			prev := cur.Pile
			cur = st.update(&pending, plowAt, landed)
			landed = 0
			if cur.Plowed != lastPlow {
				lastPlow, plowStart, oldPile = cur.Plowed, time.Now(), prev
			}
			continue
		case <-tick.C:
		}
		frame++
		W, H := t.W, t.H
		ground := H - 2
		bucketOf := func(x int) int { return min(buckets-1, x*buckets/max(W, 1)) }

		plowing := !plowStart.IsZero() && time.Since(plowStart) < 4*time.Second
		plowX := -12.0
		if plowing {
			plowX = -12 + time.Since(plowStart).Seconds()/4*float64(W+24)
		}
		pileAt := func(x int) float64 {
			b := bucketOf(x)
			p := cur.Pile[b] + pending[b]
			if plowing && float64(x) > plowX { // not plowed yet
				p = oldPile[b]
			}
			return p
		}
		roofAt := func(x int) int { // height of the roof at column x, in rows above the ground
			b := bucketOf(x)
			for _, bd := range city {
				if b >= bd.from && b < bd.to {
					return bd.h * H / 40
				}
			}
			return 0
		}

		// more people connected, more snow
		for i := 0; i < sessions*W/60+1; i++ {
			if rand.Intn(3) == 0 {
				flakes = append(flakes, flake{rand.Float64() * float64(W), 0, 0.15 + rand.Float64()*0.35})
			}
		}

		c := NewCanvas(W, H)
		for y := 0; y < H; y++ {
			k := float64(y) / float64(H)
			bg := BgRGB(int(5+15*k), int(8+15*k), int(30+30*k))
			for x := 0; x < W; x++ {
				c.SetBG(x, y, ' ', "", bg)
			}
		}
		c.Set(W-8, 2, '☾', Bold(RGB(250, 240, 200)))
		// buildings with lit windows
		for x := 0; x < W; x++ {
			h := roofAt(x)
			b := bucketOf(x)
			for y := 0; y < h; y++ {
				ch, col := ' ', ""
				var seed int64
				for _, bd := range city {
					if b >= bd.from && b < bd.to {
						seed = bd.seed
					}
				}
				if x%2 == 0 && y%2 == 1 && (seed>>(uint(x+y*7)%60))&1 == 1 {
					ch, col = '▪', RGB(250, 210, 110)
					if (seed>>(uint(x*3+y+frame/80)%60))&3 == 0 {
						col = RGB(80, 70, 50) // someone turned the light off
					}
				}
				c.SetBG(x, ground-y, ch, col, BgRGB(25, 25, 40))
			}
		}
		// the pile, on top of roofs and streets
		blocks := []rune(" ▁▂▃▄▅▆▇█")
		for x := 0; x < W; x++ {
			base := ground - roofAt(x)
			p := pileAt(x)
			full := int(p)
			for i := 0; i < full && base-i >= 0; i++ {
				c.Set(x, base-i, '█', RGB(235, 240, 255))
			}
			if frac := p - float64(full); frac > 0.05 && base-full >= 0 {
				c.Set(x, base-full, blocks[int(frac*8)], RGB(235, 240, 255))
			}
		}
		for x := 0; x < W; x++ {
			c.SetBG(x, ground+1, '▀', RGB(90, 90, 100), BgRGB(40, 40, 45))
		}
		// falling flakes
		kept := flakes[:0]
		for _, f := range flakes {
			f.y += f.v
			f.x += math.Sin(f.y/3+f.v*10) * 0.25
			x := int(f.x)
			if x < 0 || x >= W {
				continue
			}
			top := float64(ground-roofAt(x)) - pileAt(x) + 1
			if f.y >= top {
				b := bucketOf(x) // landed: part of the shared pile now
				pending[b] += 0.25
				pending[max(b-1, 0)] += 0.1
				pending[min(b+1, buckets-1)] += 0.1
				landed++
				continue
			}
			kept = append(kept, f)
			ch := '·'
			if f.v > 0.35 {
				ch = '*'
			} else if f.v > 0.25 {
				ch = '❄'
			}
			c.Set(x, int(f.y), ch, RGB(220, 225, 255))
		}
		flakes = kept

		if plowing {
			plow := " ___[]\n|CHASSE-|\\\n o----o  \\"
			c.Sprite(int(plowX)-10, ground-2, plow, Bold(Orange))
			if frame%4 < 2 {
				c.Set(int(plowX)-7, ground-3, '●', Bold(Orange))
			}
		}

		head := fmt.Sprintf(" ❄ snowfall · %d connected · %d flakes landed so far · space: shake the sky ", sessions, cur.Total)
		c.Text(0, 0, head, RGB(200, 210, 240))
		if *msg != "" {
			c.Text(max(0, (W-StrWidth(*msg))/2), 2, *msg, Bold(White))
		}
		c.Render(t.Out)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
