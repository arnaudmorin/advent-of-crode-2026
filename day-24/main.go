// chaos-santa: chaos monkey with a beard.
// Like ola, it lists the servers of every region; then a VERY mad Santa picks a
// random region, a random naughty server there, and reboots it.
// Dry run by default (--go to reboot for real), with a confirmation.
package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Overridable at build time: -ldflags "-X main.maxDuration=3m"
var maxDuration = ""

type puff struct{ x, y, age float64 }

// drawSanta draws a furious Santa centered on cx, from row top.
// anger goes from 0 to 1, frame animates the trembling, shake offsets everything.
func drawSanta(c *Canvas, cx, top int, anger float64, frame int, rng *rand.Rand, puffs *[]puff) {
	red := RGB(200, 20, 30)
	white := RGB(245, 245, 245)
	// the hat
	for i := 0; i < 5; i++ {
		w := 3 + i*3
		for x := -w; x <= w; x++ {
			c.SetBG(cx+x+(4-i), top+i, ' ', "", BgRGB(190-i*5, 15, 25))
		}
	}
	c.Text(cx+10, top, "●", Bold(white)) // pompom
	c.Text(cx+8, top, "▄▄", red)
	for x := -16; x <= 16; x++ { // white trim
		c.SetBG(cx+x, top+5, '▓', white, BgRGB(230, 230, 230))
	}
	// the face, redder and redder
	fr := 235
	fg := int(185 - 150*anger)
	fb := int(160 - 130*anger)
	for y := 0; y < 7; y++ {
		half := int(13 * math.Sqrt(1-math.Pow((float64(y)-2.5)/4.5, 2)))
		for x := -half; x <= half; x++ {
			c.SetBG(cx+x, top+6+y, ' ', "", BgRGB(fr, fg, fb))
		}
	}
	// ears
	c.SetBG(cx-14, top+8, '(', RGB(120, 30, 20), BgRGB(fr, fg, fb))
	c.SetBG(cx+14, top+8, ')', RGB(120, 30, 20), BgRGB(fr, fg, fb))
	// furious eyebrows, a vein, the eyes
	brow := Bold(RGB(250, 250, 250))
	c.Text(cx-9, top+6, `\\\\\\`, brow)
	c.Text(cx+4, top+6, `//////`, brow)
	if anger > 0.5 {
		c.Text(cx-1, top+6, "╬", Bold(RGB(140, 0, 0))) // the vein
	}
	eye := '●'
	if frame%14 == 0 {
		eye = '━' // a furious blink
	}
	c.SetBG(cx-6, top+7, eye, Bold(RGB(20, 20, 20)), BgRGB(255, 255, 255))
	c.SetBG(cx-5, top+7, ' ', "", BgRGB(255, 255, 255))
	c.SetBG(cx+5, top+7, eye, Bold(RGB(20, 20, 20)), BgRGB(255, 255, 255))
	c.SetBG(cx+6, top+7, ' ', "", BgRGB(255, 255, 255))
	c.Text(cx-1, top+8, "▄█▄", RGB(170, 30, 30)) // the nose
	// the beard, trembling with rage
	for y := 0; y < 9; y++ {
		half := 15 - y*y/5
		if half < 1 {
			half = 1
		}
		j := 0
		if anger > 0.3 {
			j = rng.Intn(3) - 1
		}
		for x := -half; x <= half; x++ {
			if y < 2 && x > -12 && x < 12 && y == 0 {
				continue // the beard starts under the cheeks
			}
			ch := []rune("░▒▓")[(x+y+frame/2)&1+1]
			c.SetBG(cx+x+j, top+10+y, ch, RGB(220, 220, 225), BgRGB(250, 250, 250))
		}
	}
	// the mouth: wide open, yelling
	for x := -5; x <= 5; x++ {
		c.SetBG(cx+x, top+10, '▀', RGB(250, 250, 250), BgRGB(40, 0, 0)) // teeth
		c.SetBG(cx+x, top+11, ' ', "", BgRGB(40, 0, 0))
	}
	for x := -2; x <= 2; x++ {
		c.SetBG(cx+x, top+12, '▀', RGB(40, 0, 0), BgRGB(200, 60, 80)) // tongue
	}
	// steam out of the ears
	if rng.Float64() < anger {
		*puffs = append(*puffs, puff{float64(cx - 15), float64(top + 8), 0}, puff{float64(cx + 15), float64(top + 8), 0})
	}
	kept := (*puffs)[:0]
	for _, p := range *puffs {
		p.age++
		p.y -= 0.35
		if p.x < float64(cx) {
			p.x -= 0.5
		} else {
			p.x += 0.5
		}
		if p.age < 18 {
			kept = append(kept, p)
			g := 255 - int(p.age)*8
			c.Set(int(p.x), int(p.y), []rune("~≈°o")[int(p.age)/5%4], RGB(g, g, g))
		}
	}
	*puffs = kept
	// the shaking fist
	fx := cx + 20 + int(2*math.Sin(float64(frame)*1.3))
	fy := top + 11 + int(math.Round(math.Sin(float64(frame)*0.9)))
	c.Text(fx, fy, "✊", "")
	c.Text(fx, fy+1, "║", red)
}

func main() {
	mock := flag.Bool("mock", false, "use a fake cloud")
	really := flag.Bool("go", false, "really reboot (dry run otherwise)")
	yes := flag.Bool("y", false, "do not ask for confirmation")
	hard := flag.Bool("hard", false, "hard reboot: the angry version")
	onlyTag := flag.String("only-tag", "", "only servers having this metadata key (openstack server set --property naughty=true)")
	exRegion := flag.String("exclude-region", "", "regex of regions to spare")
	exName := flag.String("exclude-name", "", "regex of server names to spare")
	flag.Parse()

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

	type loaded struct {
		cloud   *Cloud
		servers []Server
		errs    map[string]error
		err     error
	}
	ch := make(chan loaded, 1)
	go func() {
		ctx := context.Background()
		cl, err := NewCloud(ctx, *mock)
		if err != nil {
			ch <- loaded{err: err}
			return
		}
		s, errs := cl.AllServers(ctx)
		ch <- loaded{cl, s, errs, nil}
	}()

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	var data loaded
	var victim *Server
	var candidates []Server
	state := "loading" // loading, picked, rebooting, done, none, error
	msg := ""
	var shakeUntil, start time.Time
	start = time.Now()
	var puffs []puff
	tick := time.NewTicker(70 * time.Millisecond)
	frame := 0
	yells := []string{"TU N'AS PAS ÉTÉ SAGE, %s !", "%s ! AU COIN ! REBOOT !", "PAS DE CADEAU POUR %s !", "%s, JE T'AI VU FAIRE DES 500 !"}
	yell := yells[rng.Intn(len(yells))]

	reboot := func() {
		state, shakeUntil = "rebooting", time.Now().Add(1200*time.Millisecond)
		action := "reboot-soft"
		if *hard {
			action = "reboot-hard"
		}
		v := *victim
		go func() {
			err := data.cloud.Action(context.Background(), v.Region, v.ID, action)
			time.Sleep(1200 * time.Millisecond)
			if err != nil {
				msg = "Santa failed: " + err.Error()
			} else {
				msg = fmt.Sprintf("💥 %s (%s) rebooted. Let that be a lesson.", v.Name, v.Region)
			}
			state = "done"
		}()
	}

	for {
		select {
		case k := <-t.Keys:
			switch {
			case k.Kind == KeyCtrlC || k.Kind == KeyEsc || k.R == 'q' || k.R == 'n':
				return
			case (k.R == 'y' || k.R == 'Y') && state == "picked" && *really:
				reboot()
			case k.R == 'r' && (state == "picked" || state == "done") && len(candidates) > 0:
				state = "loading"
				data.servers = nil
				go func() { ch <- data }() // pick again among the same servers
			}
			continue
		case d := <-ch:
			data = d
			if d.err != nil {
				state, msg = "error", d.err.Error()
				break
			}
			candidates = candidates[:0]
			reR, _ := regexp.Compile(orNever(*exRegion))
			reN, _ := regexp.Compile(orNever(*exName))
			for _, s := range d.servers {
				if s.Status != "ACTIVE" || reR.MatchString(s.Region) || reN.MatchString(s.Name) {
					continue
				}
				if *onlyTag != "" {
					if _, ok := s.Metadata[*onlyTag]; !ok {
						continue
					}
				}
				candidates = append(candidates, s)
			}
			if len(candidates) == 0 {
				state = "none"
				break
			}
			// a random region first (like ola, they are all equal), then a random server in it
			byRegion := map[string][]Server{}
			for _, s := range candidates {
				byRegion[s.Region] = append(byRegion[s.Region], s)
			}
			var regions []string
			for r := range byRegion {
				regions = append(regions, r)
			}
			sort.Strings(regions)
			r := regions[rng.Intn(len(regions))]
			v := byRegion[r][rng.Intn(len(byRegion[r]))]
			victim, state, start = &v, "picked", time.Now()
			yell = yells[rng.Intn(len(yells))]
			if *really && *yes {
				reboot()
			}
		case <-t.Resize:
			t.Refresh()
		case <-deadline:
			return
		case <-tick.C:
		}
		frame++

		anger := math.Min(1, 0.3+time.Since(start).Seconds()/3)
		if state == "rebooting" || state == "done" {
			anger = 1
		}
		c := NewCanvas(t.W, t.H)
		bg := BgRGB(15, 25, 45)
		if state == "rebooting" && frame%2 == 0 {
			bg = BgRGB(120, 0, 0)
		}
		c.Fill(bg)
		dx, dy := 0, 0
		if time.Now().Before(shakeUntil) || (anger >= 1 && frame%3 == 0) {
			dx, dy = rng.Intn(5)-2, rng.Intn(3)-1
		}
		cx, top := t.W/2-6+dx, max(1, (t.H-26)/2)+dy
		drawSanta(c, cx, top, anger, frame, rng, &puffs)

		line := top + 21
		center := func(s, col string) {
			c.Text(max(0, (t.W-StrWidth(s))/2+dx), line, s, col)
			line++
		}
		switch state {
		case "loading":
			center("🎅 Santa is checking his list… twice. (every region, in parallel)", Bold(White))
		case "error":
			center("Santa cannot reach the North Pole: "+msg, Bold(Red))
		case "none":
			center("Nobody on the naughty list. Santa is still mad, but leaves. 😤", Bold(White))
		case "picked", "rebooting", "done":
			v := victim
			curse := []string{"#@!%", "%&*!", "@#$!", "!!!!"}[frame/3%4]
			center(fmt.Sprintf(yell, strings.ToUpper(v.Name))+" "+curse, Bold(RGB(255, 80, 80)))
			center(fmt.Sprintf("naughty list: %s · region %s · %s · %d candidates in %d regions", v.Name, v.Region, v.FlavorName, len(candidates), len(data.cloud.Regions)), RGB(220, 220, 240))
			switch {
			case state == "rebooting":
				center("💥 REBOOOOOOT! 💥", Bold(RGB(255, 230, 80)))
			case state == "done":
				center(msg, Bold(RGB(255, 230, 80)))
			case !*really:
				center("dry-run: Santa only yells. Run with --go to reboot for real. (r: pick another · q: quit)", Grey)
			default:
				kind := "soft"
				if *hard {
					kind = "HARD"
				}
				center(fmt.Sprintf("Let Santa %s-reboot %s? [y/N] (r: pick another)", kind, v.Name), Bold(White))
			}
		}
		if data.cloud != nil && data.cloud.Mock {
			c.Text(1, 0, "[mock cloud]", Grey)
		}
		c.Render(t.Out)
	}
}

func orNever(re string) string {
	if re == "" {
		return `$^never`
	}
	return re
}
