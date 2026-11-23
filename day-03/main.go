// sl-but-pods: typo kubectl and a train of pods crosses your screen.
// Like sl, you cannot stop it. Install with: alias kubeclt=sl-but-pods (see -install).
package main

import (
	"context"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type pod struct{ name, status string }

var loco = [][]string{{
	`                       `,
	`        ___    _______ `,
	` ______|☸ |___|  KUBE |`,
	`|  ___  K8S  EXPRESS  |>`,
	`|_( o )___( o )___( o )|`,
}, {
	`                       `,
	`        ___    _______ `,
	` ______|☸ |___|  KUBE |`,
	`|  ___  K8S  EXPRESS  |>`,
	`|_( O )___( O )___( O )|`,
}}

const wagonW = 24

func wagon(p pod, frame int) []string {
	name := p.name
	if len([]rune(name)) > wagonW-4 {
		name = string([]rune(name)[:wagonW-5]) + "…"
	}
	w := "o"
	if frame%2 == 1 {
		w = "O"
	}
	return []string{
		` ` + strings.Repeat("_", wagonW-2) + ` `,
		fmt.Sprintf("| %-*s |", wagonW-4, name),
		fmt.Sprintf("| ● %-*s |", wagonW-6, p.status),
		`|__(` + w + `)` + strings.Repeat("_", wagonW-12) + `(` + w + `)__|`,
	}
}

func statusColor(s string) string {
	switch {
	case s == "Running" || s == "Succeeded" || s == "Completed":
		return Green
	case s == "Pending" || s == "ContainerCreating":
		return Yellow
	}
	return Red
}

func getPods() []pod {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "kubectl", "get", "pods", "-A", "--no-headers",
		"-o", "custom-columns=NAME:.metadata.name,STATUS:.status.phase").Output()
	var pods []pod
	if err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			f := strings.Fields(l)
			if len(f) == 2 {
				pods = append(pods, pod{f[0], f[1]})
			}
		}
	}
	if len(pods) == 0 {
		names := []string{"nginx-7d9f8c", "redis-master-0", "api-5f6b7", "coredns-xk2l", "postgres-0", "frontend-abc12", "worker-9z8y", "grafana-77c", "prometheus-0", "legacy-php-1999"}
		status := []string{"Running", "Running", "Running", "Pending", "CrashLoopBackOff", "OOMKilled", "ImagePullBackOff"}
		for _, n := range names {
			pods = append(pods, pod{n, status[rand.Intn(len(status))]})
		}
	}
	rand.Shuffle(len(pods), func(i, j int) { pods[i], pods[j] = pods[j], pods[i] })
	if len(pods) > 8 {
		pods = pods[:8]
	}
	return pods
}

func main() {
	impostor("sl") // installed as sl too: see impostor.go
	install := flag.Bool("install", false, "print the shell aliases to add to your ~/.bashrc")
	flag.Parse()
	if *install {
		self, _ := os.Executable()
		for _, typo := range []string{"kubeclt", "kubetcl", "kubctl", "kubecl", "kuebctl", "kubetl", "kbuectl"} {
			fmt.Printf("alias %s=%q\n", typo, self)
		}
		return
	}
	called := filepath.Base(os.Args[0])
	pods := getPods()

	t, err := OpenTerm(false)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer t.Close()

	trainW := len([]rune(loco[0][2])) + 2 + len(pods)*(wagonW+2)
	x := t.W
	frame := 0
	tick := time.NewTicker(45 * time.Millisecond)
	escapes := 0
	type puff struct {
		x, y float64
		age  int
	}
	var smoke []puff

	for x > -trainW-15 {
		select {
		case k := <-t.Keys:
			if k.Kind == KeyCtrlC {
				escapes++ // like sl: you cannot escape. Well, after 5 tries, fine.
				if escapes >= 5 {
					return
				}
			}
			continue
		case <-t.Resize:
			t.Refresh()
		case <-tick.C:
		}
		frame++
		x--

		c := NewCanvas(t.W, t.H)
		y := t.H/2 - 2
		// rails
		for i := 0; i < t.W; i++ {
			c.Set(i, y+5, '=', Grey)
			if i%3 == 0 {
				c.Set(i, y+6, '┴', Brown)
			}
		}
		// smoke rises from the chimney
		if frame%2 == 0 {
			smoke = append(smoke, puff{float64(x + 10), float64(y), 0})
		}
		kept := smoke[:0]
		for _, p := range smoke {
			p.age++
			p.y -= 0.25
			p.x += 0.35
			if p.age < 40 {
				kept = append(kept, p)
				ch := []rune("oO@()")[p.age/8%5]
				g := 240 - p.age*4
				c.Set(int(p.x), int(p.y), ch, RGB(g, g, g))
			}
		}
		smoke = kept

		for i, l := range loco[frame/3%2] {
			c.Text(x, y+i, l, Bold(Blue))
		}
		wx := x + len([]rune(loco[0][2])) + 2
		for _, p := range pods {
			for i, l := range wagon(p, frame/3) {
				col := White
				if i == 2 {
					col = statusColor(p.status)
				}
				c.Text(wx, y+1+i, l, col)
			}
			c.Text(wx-2, y+3, "==", Grey)
			wx += wagonW + 2
		}
		msg := fmt.Sprintf("%s: command not found. Did you mean kubectl? Enjoy the pods. 🚂", called)
		if called == "sl" {
			msg = "sl, but with pods. 🚂"
		}
		if escapes > 0 {
			msg = strings.Repeat("Ctrl-C won't save you. ", escapes)
		}
		c.Text(max(0, (t.W-StrWidth(msg))/2), t.H-3, msg, Yellow)
		c.Render(t.Out)
	}
}
