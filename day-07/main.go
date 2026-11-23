// nova-aquarium: your OpenStack servers, from every region, swim as fish.
// Size = flavor, color = region species, status = mood. ERROR fish float belly-up.
package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strings"
	"time"
)

type fish struct {
	srv      Server
	x, y, vx float64
	born     time.Time
	eaten    bool
	shark    *shark
}

type shark struct {
	x, y, vx float64
	target   *fish
	done     bool
}

type snapshot struct {
	servers []Server
	errs    map[string]error
}

var species = []string{RGB(255, 140, 40), RGB(80, 220, 240), RGB(250, 230, 70), RGB(255, 110, 190), RGB(170, 120, 255), RGB(140, 240, 90), RGB(255, 90, 90), RGB(120, 160, 255)}

func sprite(f *fish) string {
	s := "><>"
	switch v := f.srv.VCPUs; {
	case time.Since(f.born) < 20*time.Second && !f.born.IsZero():
		s = "°>" // baby fish
	case v >= 32:
		s = "><(((((((((((°>"
	case v >= 16:
		s = "><(((((((°>"
	case v >= 8:
		s = "><((((°>"
	case v >= 4:
		s = "><(((°>"
	case v >= 2:
		s = "><))°>"
	}
	if f.srv.Status == "ERROR" {
		s = strings.ReplaceAll(s, "°", "x")
	}
	if f.vx < 0 {
		s = mirror(s)
	}
	return s
}

func mirror(s string) string {
	r := []rune(s)
	sw := map[rune]rune{'>': '<', '<': '>', '(': ')', ')': '(', '/': '\\', '\\': '/'}
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	for i, c := range r {
		if m, ok := sw[c]; ok {
			r[i] = m
		}
	}
	return string(r)
}

func main() {
	mock := flag.Bool("mock", false, "use a fake cloud")
	every := flag.Duration("refresh", 30*time.Second, "refresh interval")
	flag.Parse()
	ctx := context.Background()
	cloud, err := NewCloud(ctx, *mock)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	snaps := make(chan snapshot, 1)
	refresh := make(chan struct{}, 1)
	go func() {
		for {
			if cloud.Mock { // the fake cloud lives: servers are born and die
				all, _ := cloud.AllServers(ctx)
				if rand.Intn(2) == 0 && len(all) > 0 {
					s := all[rand.Intn(len(all))]
					cloud.Action(ctx, s.Region, s.ID, "delete")
				} else {
					fl := mockFlavors[rand.Intn(len(mockFlavors)-2)]
					cloud.Create(ctx, CreateReq{Region: cloud.Regions[rand.Intn(len(cloud.Regions)-1)], Name: FrenchName(rand.New(rand.NewSource(time.Now().UnixNano()))), FlavorID: fl.ID})
				}
			}
			s, e := cloud.AllServers(ctx)
			snaps <- snapshot{s, e}
			select {
			case <-time.After(*every):
			case <-refresh:
			}
		}
	}()

	t, err := OpenTerm(false)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer t.Close()

	fishes := map[string]*fish{}
	var sharks []*shark
	errs := map[string]error{}
	showNames := true
	loaded := false
	type bubble struct{ x, y float64 }
	var bubbles []bubble
	tick := time.NewTicker(70 * time.Millisecond)
	frame := 0

	layerOf := func(region string) (int, int) {
		n := len(cloud.Regions)
		top, h := 2, max(3, (t.H-4)/n)
		for i, r := range cloud.Regions {
			if r == region {
				return top + i*h, h
			}
		}
		return top, h
	}

	for {
		select {
		case k := <-t.Keys:
			switch {
			case k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q':
				return
			case k.R == 'n':
				showNames = !showNames
			case k.R == 'r':
				select {
				case refresh <- struct{}{}:
				default:
				}
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case s := <-snaps:
			errs = s.errs
			seen := map[string]bool{}
			for _, srv := range s.servers {
				seen[srv.ID] = true
				if f, ok := fishes[srv.ID]; ok {
					f.srv = srv
					continue
				}
				ly, lh := layerOf(srv.Region)
				f := &fish{srv: srv, x: rand.Float64() * float64(t.W-12), y: float64(ly + rand.Intn(max(1, lh-1))), vx: (0.15 + rand.Float64()*0.35) * float64(1-2*rand.Intn(2))}
				if loaded {
					f.born = time.Now() // a new server: baby fish
				}
				fishes[srv.ID] = f
			}
			for id, f := range fishes {
				if !seen[id] && f.shark == nil { // deleted server: here comes the shark
					sk := &shark{x: -18, y: f.y, vx: 1.2, target: f}
					if f.x > float64(t.W/2) {
						sk.x, sk.vx = float64(t.W+2), -1.2
					}
					f.shark = sk
					sharks = append(sharks, sk)
				}
			}
			loaded = true
		case <-tick.C:
		}
		frame++

		c := NewCanvas(t.W, t.H)
		for y := 0; y < t.H; y++ {
			k := float64(y) / float64(t.H)
			bg := BgRGB(int(20-15*k), int(90-70*k), int(150-110*k))
			for x := 0; x < t.W; x++ {
				c.SetBG(x, y, ' ', "", bg)
			}
		}
		for x := 0; x < t.W; x++ { // waves
			c.Set(x, 1, []rune("~≈")[(x+frame/4)%2], RGB(180, 220, 255))
		}
		// regions = depth layers
		for _, r := range cloud.Regions {
			ly, lh := layerOf(r)
			if err, bad := errs[r]; bad {
				for y := ly; y < ly+lh && y < t.H-1; y++ {
					for x := 0; x < t.W; x++ {
						if (x*7+y*13+frame/5)%5 == 0 {
							c.SetBG(x, y, '░', RGB(110, 100, 60), BgRGB(60, 55, 30))
						} else {
							c.SetBG(x, y, ' ', "", BgRGB(60, 55, 30))
						}
					}
				}
				msg := fmt.Sprintf(" %s: murky waters (%v) ", r, err)
				c.Text(2, ly+lh/2, msg[:min(len(msg), t.W-4)], RGB(200, 180, 120))
			}
			c.Text(0, ly, "▸"+r, Bold(RGB(200, 230, 255)))
		}
		// seaweed and sand
		for x := 0; x < t.W; x++ {
			c.SetBG(x, t.H-1, '░', RGB(200, 180, 120), BgRGB(120, 100, 60))
			if x%9 == 3 {
				for h := 1; h <= 2+x%4; h++ {
					ch := ')'
					if (h+frame/6+x)%2 == 0 {
						ch = '('
					}
					c.Set(x, t.H-1-h, ch, RGB(40, 160, 60))
				}
			}
		}
		// bubbles
		if rand.Intn(3) == 0 {
			bubbles = append(bubbles, bubble{rand.Float64() * float64(t.W), float64(t.H - 2)})
		}
		kept := bubbles[:0]
		for _, b := range bubbles {
			b.y -= 0.4
			b.x += math.Sin(b.y) * 0.2
			if b.y > 2 {
				kept = append(kept, b)
				c.Set(int(b.x), int(b.y), 'o', RGB(170, 210, 255))
			}
		}
		bubbles = kept

		// fishes, sorted for stable drawing
		ids := make([]string, 0, len(fishes))
		for id := range fishes {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		count := map[string]int{}
		for _, id := range ids {
			f := fishes[id]
			if f.eaten {
				delete(fishes, id)
				continue
			}
			count[f.srv.Status]++
			ly, lh := layerOf(f.srv.Region)
			ri := sort.SearchStrings(cloud.Regions, f.srv.Region)
			col := species[ri%len(species)]
			sp := sprite(f)
			switch f.srv.Status {
			case "ERROR": // belly-up, floating to the top of its layer
				f.y = math.Max(float64(ly), f.y-0.05)
				col = Bold(Red)
				sp = strings.NewReplacer("(", "‿", ")", "‿").Replace(sp)
			case "SHUTOFF", "SUSPENDED", "PAUSED", "SHELVED_OFFLOADED": // sleeping at the bottom of the layer
				f.y = math.Min(float64(ly+lh-1), f.y+0.05)
				col = Grey
				if frame%20 < 10 {
					c.Text(int(f.x)+len([]rune(sp)), int(f.y)-1, "z", Grey)
				}
			default:
				speed := 1.0
				if f.srv.Status == "BUILD" || f.srv.Status == "REBOOT" || f.srv.Status == "HARD_REBOOT" {
					speed = 3 // excited
					if frame%4 < 2 {
						col = Bold(White)
					}
				}
				f.x += f.vx * speed
				if f.x < 3 || f.x > float64(t.W-len([]rune(sp))-1) {
					f.vx = -f.vx
				}
				f.y += math.Sin(float64(frame)/15+f.x/7) * 0.03
				f.y = math.Max(float64(ly), math.Min(f.y, float64(ly+lh-1)))
			}
			c.Text(int(f.x), int(f.y), sp, col)
			if showNames {
				c.Text(int(f.x), int(f.y)+1, f.srv.Name, RGB(150, 180, 210))
			}
		}
		// sharks hunting deleted servers
		keptS := sharks[:0]
		for _, sk := range sharks {
			sk.x += sk.vx
			body := "▲\n<=====°>"
			if sk.vx < 0 {
				body = "     ▲\n<°=====>"
			}
			c.Sprite(int(sk.x), int(sk.y)-1, body, Bold(RGB(200, 210, 220)))
			if !sk.target.eaten && math.Abs(sk.x+4-sk.target.x) < 3 {
				sk.target.eaten = true
				c.Text(int(sk.x), int(sk.y)-2, "CHOMP!", Bold(Red))
			}
			if sk.x > -20 && sk.x < float64(t.W+20) {
				keptS = append(keptS, sk)
			}
		}
		sharks = keptS

		var parts []string
		for s, n := range count {
			parts = append(parts, fmt.Sprintf("%d %s", n, s))
		}
		sort.Strings(parts)
		mode := ""
		if cloud.Mock {
			mode = " [mock]"
		}
		head := fmt.Sprintf(" 🐠 nova-aquarium%s · %d fish in %d regions · %s · n names · r refresh · q quit ", mode, len(fishes), len(cloud.Regions), strings.Join(parts, " · "))
		if !loaded {
			head = " 🐠 nova-aquarium · fishing servers in every region… "
		}
		c.Text(0, 0, head, Bold(White))
		c.Render(t.Out)
	}
}
