// boot-au-pif: boots an OpenStack server "au pif" (at random):
// random region, random flavor, random image, random silly French name.
// Dry run by default. --go to really boot, --reap to clean up expired ones.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"time"
)

const (
	reset  = "\x1b[0m"
	gold   = "\x1b[1;38;2;255;200;60m"
	pink   = "\x1b[1;38;2;255;110;190m"
	grey   = "\x1b[38;2;140;140;140m"
	green  = "\x1b[1;38;2;90;220;110m"
	red    = "\x1b[1;38;2;240;70;70m"
	cyan   = "\x1b[38;2;90;220;230m"
	reelW  = 34
	labelW = 10
)

func ask(q string) bool {
	fmt.Print(q + " [o/N] ")
	l, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	l = strings.ToLower(strings.TrimSpace(l))
	return l == "o" || l == "oui" || l == "y" || l == "yes"
}

func fit(s string, w int) string {
	r := []rune(s)
	if len(r) > w {
		return string(r[:w-1]) + "…"
	}
	return s + strings.Repeat(" ", w-len(r))
}

// spin animates the slot machine; reel i stops on final[i].
func spin(labels []string, cands [][]string, final []string) {
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	fmt.Print("\x1b[?25l")
	defer fmt.Print("\x1b[?25h")
	n := len(labels)
	start := time.Now()
	stops := make([]time.Duration, n)
	for i := range stops {
		stops[i] = time.Duration(900+i*700) * time.Millisecond
	}
	first := true
	if fi, err := os.Stdout.Stat(); err == nil && fi.Mode()&os.ModeCharDevice == 0 {
		start = start.Add(-time.Hour) // not a terminal: no animation, straight to the result
	}
	lights := []string{"●", "○"}
	for {
		el := time.Since(start)
		if !first {
			fmt.Printf("\x1b[%dA", n+2)
		}
		first = false
		f := int(el / (120 * time.Millisecond))
		fmt.Printf("%s╔%s╗%s\n", gold, strings.Repeat("═", labelW+reelW+7), reset)
		done := true
		for i := 0; i < n; i++ {
			v, col := "", gold
			if el >= stops[i] {
				v, col = final[i], green
			} else {
				done = false
				v = cands[i][rng.Intn(len(cands[i]))]
				col = []string{pink, cyan, gold}[rng.Intn(3)]
			}
			fmt.Printf("%s║%s %s%s %s│ %s%s %s%s║%s\n", gold, lights[(f+i)%2], grey, fit(labels[i], labelW), gold, col, fit(v, reelW), gold, lights[(f+i+1)%2], reset)
		}
		fmt.Printf("%s╚%s╝%s\n", gold, strings.Repeat("═", labelW+reelW+7), reset)
		if done {
			return
		}
		time.Sleep(60 * time.Millisecond)
	}
}

func boot(ctx context.Context, cloud *Cloud, maxVCPUs int, keyName, network string, ttl time.Duration, really, yes bool) error {
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	regions := append([]string(nil), cloud.Regions...)
	rng.Shuffle(len(regions), func(i, j int) { regions[i], regions[j] = regions[j], regions[i] })

	fmt.Printf("%s🎲 boot-au-pif%s — on tire au sort parmi %d régions…\n\n", gold, reset, len(regions))
	var (
		region string
		fl     []Flavor
		im     []Image
		nets   []Network
	)
	for _, r := range regions { // a region that doesn't answer is skipped, au pif aussi
		f, err1 := cloud.Flavors(ctx, r)
		i, err2 := cloud.Images(ctx, r)
		n, err3 := cloud.Networks(ctx, r)
		var ok []Flavor
		for _, x := range f {
			if x.VCPUs <= maxVCPUs {
				ok = append(ok, x)
			}
		}
		if err1 == nil && err2 == nil && err3 == nil && len(ok) > 0 && len(i) > 0 && len(n) > 0 {
			region, fl, im, nets = r, ok, i, n
			break
		}
		fmt.Printf("%s  (%s ne joue pas ce soir, on passe)%s\n", grey, r, reset)
	}
	if region == "" {
		return fmt.Errorf("aucune région jouable")
	}
	net, err := PickNetwork(nets, network)
	if err != nil {
		return err
	}
	flavor := fl[rng.Intn(len(fl))]
	image := im[rng.Intn(len(im))]
	name := FrenchName(rng)

	var flN, imN, names []string
	for _, f := range fl {
		flN = append(flN, fmt.Sprintf("%s (%d vCPU, %d Go)", f.Name, f.VCPUs, f.RAM/1024))
	}
	for _, i := range im {
		imN = append(imN, i.Name)
	}
	for i := 0; i < 30; i++ {
		names = append(names, FrenchName(rng))
	}
	spin([]string{"RÉGION", "FLAVOR", "IMAGE", "NOM"}, [][]string{cloud.Regions, flN, imN, names},
		[]string{region, fmt.Sprintf("%s (%d vCPU, %d Go)", flavor.Name, flavor.VCPUs, flavor.RAM/1024), image.Name, name})

	fmt.Printf("\n  réseau: %s%s%s", cyan, net.Name, reset)
	if keyName != "" {
		fmt.Printf(" · clé: %s%s%s", cyan, keyName, reset)
	}
	if ttl > 0 {
		fmt.Printf(" · expire dans %s%s%s", cyan, ttl, reset)
	}
	fmt.Println()
	if image.MinDisk > flavor.Disk && flavor.Disk > 0 {
		fmt.Printf("  %s⚠ l'image veut %d Go de disque, la flavor n'en a que %d. Ça va sans doute rater. Au pif, on a dit.%s\n", red, image.MinDisk, flavor.Disk, reset)
	}
	if flavor.VCPUs >= 16 {
		fmt.Printf("  %s💸 %d vCPU… pensez à votre facture.%s\n", red, flavor.VCPUs, reset)
	}
	if !really {
		fmt.Printf("\n  %sdry-run%s: rien n'a été créé. Relancez avec %s--go%s pour booter pour de vrai.\n", gold, reset, green, reset)
		return nil
	}
	if !yes && !ask(fmt.Sprintf("\n  On boote %s%s%s dans %s ?", pink, name, reset, region)) {
		fmt.Println("  Dégonflé. 🐔")
		return nil
	}
	meta := map[string]string{"au-pif": "true", "au-pif-booted": time.Now().UTC().Format(time.RFC3339)}
	if ttl > 0 {
		meta["au-pif-expires"] = time.Now().Add(ttl).UTC().Format(time.RFC3339)
	}
	id, err := cloud.Create(ctx, CreateReq{Region: region, Name: name, FlavorID: flavor.ID, ImageID: image.ID,
		NetworkID: net.ID, KeyName: keyName, Metadata: meta})
	if err != nil {
		return err
	}
	fmt.Printf("\n  %s🚀 %s est en train de booter dans %s (id %s).%s\n", green, name, region, id, reset)
	if ttl == 0 {
		fmt.Printf("  %sAstuce : --ttl 1h puis --reap pour le faire disparaître plus tard.%s\n", grey, reset)
	}
	return nil
}

func reap(ctx context.Context, cloud *Cloud, really, yes, all bool) error {
	servers, errs := cloud.AllServers(ctx)
	for r, err := range errs {
		fmt.Printf("%s  (%s: %v)%s\n", grey, r, err, reset)
	}
	var victims []Server
	for _, s := range servers {
		if s.Metadata["au-pif"] != "true" {
			continue
		}
		exp, err := time.Parse(time.RFC3339, s.Metadata["au-pif-expires"])
		expired := err == nil && time.Now().After(exp)
		state := "garde"
		if expired || all {
			state = "à supprimer"
			victims = append(victims, s)
		}
		fmt.Printf("  %-8s %-32s %-10s %s\n", s.Region, s.Name, s.Status, state)
	}
	if len(victims) == 0 {
		fmt.Println("  Rien à moissonner. 🌾")
		return nil
	}
	if !really {
		fmt.Printf("\n  %sdry-run%s: %d serveur(s) seraient supprimés. Relancez avec --go.\n", gold, reset, len(victims))
		return nil
	}
	if !yes && !ask(fmt.Sprintf("\n  Supprimer %d serveur(s) au-pif ?", len(victims))) {
		return nil
	}
	for _, v := range victims {
		if err := cloud.Action(ctx, v.Region, v.ID, "delete"); err != nil {
			fmt.Printf("  %s✗ %s: %v%s\n", red, v.Name, err, reset)
		} else {
			fmt.Printf("  %s✓ %s supprimé%s\n", green, v.Name, reset)
		}
	}
	return nil
}

func main() {
	mock := flag.Bool("mock", false, "use a fake cloud")
	really := flag.Bool("go", false, "really boot (or delete with --reap); dry run otherwise")
	yes := flag.Bool("y", false, "do not ask for confirmation")
	maxVCPUs := flag.Int("max-vcpus", 8, "never draw a flavor with more vCPUs than this")
	key := flag.String("key-name", "", "keypair to inject")
	network := flag.String("network", "", "network to use (default: Ext-Net, public, or the first one)")
	ttl := flag.Duration("ttl", 0, "mark the server to expire after this duration (see --reap)")
	doReap := flag.Bool("reap", false, "delete expired au-pif servers in every region")
	all := flag.Bool("all", false, "with --reap: every au-pif server, expired or not")
	flag.Parse()

	ctx := context.Background()
	cloud, err := NewCloud(ctx, *mock)
	if err == nil {
		if *doReap {
			err = reap(ctx, cloud, *really, *yes, *all)
		} else {
			err = boot(ctx, cloud, *maxVCPUs, *key, *network, *ttl, *really, *yes)
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%sboot-au-pif: %v%s\n", red, err, reset)
		os.Exit(1)
	}
}
