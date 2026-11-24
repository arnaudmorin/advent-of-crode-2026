package main

// cards.go — the full-screen card of a day: what it does, how to try it over ssh,
// and where its code lives.

import (
	"fmt"
	"strings"
)

const repoURL = "https://github.com/arnaudmorin/advent-of-crode-2026/tree/master"

// the longer story of each day
var stories = map[int]string{
	1:  "An ASCII Christmas tree that decorates itself with the uptime of the server: one bauble per minute. And it feels the heat: when the CPUs work, the wind rises, the snow turns to rain… and when they are all busy, the tree burns. Type uptime.",
	2:  "The kernel's messages, karaoke style, with a red ball bouncing over the words. Type dmesg, and sing along with your kernel.",
	3:  "A real OpenStack control plane runs in k3s on this server. Type kubectl get pods… or make a typo, kubeclt, and a train of pods crosses your screen. Ctrl-C won't stop it. Well, after 5 tries it will.",
	4:  "A grumpy SRE penguin tells you French on-call truths at every login: C'est le DNS. Type fortune for another one.",
	5:  "Russian roulette with rm -rf, on a fake prod created just for you. A spinning cylinder, six chambers, one bullet. BANG, and the fake prod is really deleted, file by file.",
	6:  "Pong, where the ball speed is the real ping time to a host. The higher the ping, the faster the ball, every hit speeds it up, and packet loss hides it.",
	7:  "The servers of your OpenStack swim as fish, from every region: size is the flavor, color is the status, ERROR servers float belly-up, and a shark eats the deleted ones. Take it home and point it at your own cloud.",
	8:  "Snow falls on a night city and piles up. The pile is shared: the more people connected, the deeper the snow. Then a snowplow comes.",
	9:  "A real shell, mirrored: everything reads right to left, even htop and vim. The glyphs too, and the arrows. Ctrl-] flips it back.",
	10: "Chess for two, with the mouse: one player as white, the other as black, on the same board. Every move is checked, and the game survives disconnections. r by both players for a new game.",
	11: "OpenStack in a suit: the flavors are a menu, the images a wine list, the servers tables, all served by a very formal maître d'hôtel. And you can order. Take it home, to your own cloud: it's no fun on someone else's.",
	12: "Boots a server au pif: random region, flavor, image and name, with slot-machine reels. Take it home, to your own cloud: without --go, it only spins the reels.",
	13: "Every key you type plays the next note of We Wish You a Merry Christmas, on a little music box. It needs your speakers: take it home.",
	14: "A real shell, with Médor walking below it. He sniffs, sits, wags his tail… and poops on the sidewalk. Ctrl-] picks up after him.",
	15: "An OpenStack control plane runs in k3s here, and somebody broke Placement: errors keep coming. Feed them to the snake: log-snake -cmd \"stern . -o raw\".",
	16: "On this account, every o of your terminal becomes une boule de Noël, colored, twinkling. ls, htop, vim: everything is decorated. Ctrl-] takes the decorations down.",
	17: "Every folder hides a gift: ls shows 🎁 cadeau.txt, and cat, less or vim open it, with a French Christmas sentence inside. Tab completion knows about the gifts too.",
	18: "Fireworks over a night city. Type a message and press Enter: it is written in sparks on the screen of everyone connected.",
	19: "A guestbook: leave a one-line message, then watch everyone's messages go by in sparks.",
	20: "An OpenStack control plane runs in k3s here, and a little robot calls its APIs: logs keep falling, like the Matrix rain. matrix-logs -cmd \"stern . -o raw\".",
	21: "An incident? Spin the bicycle wheel and let it choose: scale-out, add more cpu, download more ram, call guillaume, shutdown the whole rack, or close eyes and pray.",
	22: "traceroute, by sleigh: Santa flies hop by hop over the roofs of the routers to the chimney of your choice. The longer the latency, the longer the flight (a big jump is an ocean), and a router that doesn't answer is a snowstorm. Try pole-nord.",
	23: "This account is production: before your shell, prove you are sober. Mental arithmetic, a sentence backwards, reflexes, memory. 3 failures and you are locked out for 15 minutes.",
	24: "A chaos monkey with a beard: a very mad Santa picks a random server in a random region, and reboots it. The whole screen shakes. Take it home, to your own cloud (if you dare): without --go, it only says who would be rebooted.",
}

// account is the ssh account of a day on the advent server: the name of its app, so that
// nobody guesses it before the door opens.
func account(day int) string {
	if day == 19 {
		return "guestbook"
	}
	for _, a := range apps {
		if a.day == day {
			return a.name
		}
	}
	return ""
}

// atHome: the apps to run on your own computer (your own cloud, your speakers), not over ssh:
// they are taken from the hotte (Santa's sack), a read-only sftp account of the advent server.
var atHome = map[int]string{
	7:  "source your openrc.sh, then ./nova-aquarium",
	11: "source your openrc.sh, then ./costard",
	12: "source your openrc.sh, then ./boot-au-pif   (--go to really boot)",
	13: "./merry-keys   and turn up your speakers",
	24: "source your openrc.sh, then ./chaos-santa   (--go to really reboot)",
}

// trySSH tells how to try a day from the advent server: over ssh, or taken home with scp.
func trySSH(day int, host string) []string {
	if run, ok := atHome[day]; ok {
		return []string{fmt.Sprintf("scp hotte@%s:%s .   (no password, linux amd64)", host, account(day)), run}
	}
	switch day {
	case 10:
		return []string{"ssh white@" + host, "ssh black@" + host + "   (your opponent)"}
	}
	shell := map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 9: true, 12: true, 14: true, 15: true, 16: true, 17: true, 20: true, 23: true}
	cmd := fmt.Sprintf("ssh %s@%s", account(day), host)
	if shell[day] {
		return []string{cmd + "   password: santacrode"}
	}
	return []string{cmd + "   (no password)"}
}

// wrap cuts s into lines of at most w columns.
func wrap(s string, w int) []string {
	var out []string
	cur := ""
	for _, word := range strings.Fields(s) {
		if cur != "" && StrWidth(cur)+1+StrWidth(word) > w {
			out = append(out, cur)
			cur = ""
		}
		if cur != "" {
			cur += " "
		}
		cur += word
	}
	return append(out, cur)
}

type button struct {
	r      tile
	action string
}

// drawDayCard draws the card of a day over the calendar; it returns its buttons.
func drawDayCard(c *Canvas, a app, host string, frameN int) []button {
	W, H := c.W, c.H
	cw, ch := min(W-4, 96), min(H-2, 24)
	x0, y0 := (W-cw)/2, (H-ch)/2
	paper := papers[(a.day*5)%len(papers)]
	for y := y0; y < y0+ch; y++ { // the card, with a band of the gift's paper on top
		for x := x0; x < x0+cw; x++ {
			bg := col{18, 20, 40}
			if y < y0+6 {
				bg = paper.mix(col{18, 20, 40}, 0.35)
			}
			c.SetBG(x, y, ' ', "", bg.bg())
		}
	}
	frame(c, tile{x0, y0, cw, ch}, Bold(gold.fg()))

	// the day, big, and the app
	num := fmt.Sprint(a.day)
	w := bigText(c, x0+3, y0+1, num, frameN)
	tx := x0 + 3 + w + 3
	name := a.name
	c.Text(tx, y0+1, fmt.Sprintf("%s  %s", a.icon, name), Bold(cream.fg()))
	c.Text(tx, y0+2, fmt.Sprintf("December %d, 2026", a.day), gold.fg())
	tag := a.desc
	if StrWidth(tag) > x0+cw-tx-2 {
		tag = string([]rune(tag)[:max(1, x0+cw-tx-3)]) + "…"
	}
	c.Text(tx, y0+4, tag, RGB(225, 225, 240))

	// the story
	y := y0 + 7
	for _, l := range wrap(stories[a.day], cw-8) {
		if y > y0+ch-9 {
			break
		}
		c.Text(x0+4, y, l, RGB(205, 208, 230))
		y++
	}

	// try it, and the code
	y = y0 + ch - 7
	c.Text(x0+4, y, "▶ Try it", Bold(gold.fg()))
	for i, l := range trySSH(a.day, host) {
		c.Text(x0+16, y+i, l, Bold(RGB(140, 230, 150)))
	}
	c.Text(x0+4, y+2, "📖 Code", Bold(gold.fg()))
	c.Text(x0+16, y+2, fmt.Sprintf("%s/day-%02d", repoURL, a.day), RGB(130, 180, 255))

	// the buttons
	var buttons []button
	by := y0 + ch - 3
	back := "  ✕  Back  "
	bw := StrWidth(back)
	if sshOnly { // try it over ssh: just the way back
		bx := x0 + (cw-bw)/2
		for i, r := range back {
			c.SetBG(bx+i, by, r, Bold(cream.fg()), col{120, 40, 50}.bg())
		}
		c.Text(x0+(cw-24)/2, y0+ch-1, " Enter or Esc: back ", RGB(150, 150, 180))
		return []button{{tile{bx, by, bw, 1}, "back"}}
	}
	launch := "  ▶  Launch it here  "
	if a.args == nil {
		launch = "  can't run here  "
	}
	lw := StrWidth(launch)
	lx := x0 + (cw-lw-bw-4)/2
	bx := lx + lw + 4
	lbg := col{60, 150, 80}
	if a.args == nil {
		lbg = col{70, 70, 85}
	}
	if frameN%20 < 10 && a.args != nil {
		lbg = lbg.mix(col{255, 255, 255}, 0.12)
	}
	for i, r := range launch {
		c.SetBG(lx+i, by, r, Bold(cream.fg()), lbg.bg())
	}
	for i, r := range back {
		c.SetBG(bx+i, by, r, Bold(cream.fg()), col{120, 40, 50}.bg())
	}
	if a.args != nil {
		buttons = append(buttons, button{tile{lx, by, lw, 1}, "launch"})
	}
	buttons = append(buttons, button{tile{bx, by, bw, 1}, "back"})
	c.Text(x0+(cw-30)/2, y0+ch-1, " Enter: launch · Esc: back ", RGB(150, 150, 180))
	return buttons
}
