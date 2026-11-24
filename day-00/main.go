// ssh-advent: ssh advent@ip — day 0, the advent calendar: its doors open on their date
// and show the card of that day's app: how to try it over ssh (with -ssh-only=false, they
// launch it too, in a PTY, then you come back to the calendar).
// Bonus: a festive NOC wall (noc.go), with -noc.
package main

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/creack/pty"
)

// Overridable at build time (-ldflags "-X main.maxDuration=10m") or with SESSION_MAX.
var maxDuration = ""

type app struct {
	day        int
	name, icon string
	args       []string // how to run it safely on a shared server (nil = not runnable here)
	desc       string
}

var apps = []app{
	{1, "uptime-tree", "🎄", []string{}, "A Christmas tree decorated with the server's uptime."},
	{2, "dmesg-karaoke", "🎤", []string{"-f", "/dev/null"}, "Sing along with the kernel (greatest hits edition)."},
	{3, "sl-but-pods", "🚂", []string{}, "Typo kubectl, get a train of pods."},
	{4, "fortune-ops", "🐧", []string{}, "French on-call fortunes told by a grumpy penguin."},
	{5, "rm-rf-roulette", "🔫", []string{}, "Russian roulette with rm -rf (on a fake prod)."},
	{6, "ping-pong", "🏓", []string{}, "Pong where the ball speed is the RTT."},
	{7, "nova-aquarium", "🐠", []string{"--mock"}, "OpenStack servers from every region, as fish."},
	{8, "snowfall", "❄", []string{}, "Shared snow: the more people, the deeper."},
	{9, "llehs", "🪞", []string{"-demo"}, "A shell that reads right to left."},
	{10, "ssh-chess", "♞", []string{"-hotseat"}, "Chess with the mouse: here both colors on one screen; on the server, ssh white@ and ssh black@."},
	{11, "costard", "🎩", []string{"--mock"}, "OpenStack in a suit, served by a maître d'hôtel."},
	{12, "boot-au-pif", "🎲", nil, "Boots a random server in a random region. Not over ssh, sorry."},
	{13, "merry-keys", "🎵", nil, "Every key you type plays a note of We Wish You a Merry Christmas. Run it on your own computer: here, nobody would hear it."},
	{14, "medor", "🐕", []string{}, "A small dog walks by, and poops."},
	{15, "log-snake", "🐍", []string{"-demo"}, "Snake that eats ERROR lines."},
	{16, "hohoho", "🎄", []string{"-demo"}, "Every o of the terminal becomes une boule de Noël."},
	{17, "cadeau", "🎁", []string{"-demo"}, "Every folder hides a gift: ls to find it, cat to open it."},
	{18, "pocket-fireworks", "🎆", []string{}, "Fireworks, and your message in sparks for everyone."},
	{19, "ssh-guestbook", "📖", []string{}, "Leave a message, watch them all in sparks."},
	{20, "matrix-logs", "🟩", []string{"-demo"}, "Logs falling like the Matrix rain."},
	{21, "roue-de-secours", "🚲", []string{}, "An incident? Spin the bicycle wheel, it picks the solution."},
	{22, "traineau-route", "🛷", []string{}, "traceroute, by sleigh: hop by hop over the roofs of the routers."},
	{23, "sobriety-gate", "🍺", []string{"-demo"}, "Solve a puzzle before reaching production."},
	{24, "chaos-santa", "🎅", []string{"--mock"}, "A very mad Santa reboots a random server."},
}

func findBin(name string) string {
	self, _ := os.Executable()
	for _, p := range []string{filepath.Join(filepath.Dir(self), name), "/usr/local/bin/" + name} {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return ""
}

// run launches an app in a PTY, forwarding keys and resizes, until it exits.
func run(t *Term, a app, bin string) {
	t.Close()
	os.Stdout.WriteString("\x1b[2J\x1b[H")
	cmd := exec.Command(bin, a.args...)
	cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	W, H := termSize()
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(W), Rows: uint16(H)})
	if err != nil {
		t.Raw()
		return
	}
	t.Raw()                              // our own tty stays raw: the child's pty does the line discipline
	os.Stdout.WriteString("\x1b[?1049l") // let the child draw on the main screen
	t.Passthrough(ptmx)
	done := make(chan struct{})
	go func() {
		io.Copy(os.Stdout, ptmx)
		close(done)
	}()
	wait := make(chan struct{})
	go func() {
		cmd.Wait()
		close(wait)
	}()
loop:
	for {
		select {
		case <-t.Resize:
			W, H = termSize()
			pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(W), Rows: uint16(H)})
		case <-wait:
			break loop
		}
	}
	<-done
	ptmx.Close()
	t.Passthrough(nil)
	if a.name == "fortune-ops" { // it prints and exits: give people time to read
		os.Stdout.WriteString("\r\n  (press any key)")
		<-t.Keys
	}
	t.Raw()
	t.Refresh()
}

// sshOnly: the apps are to be tried over ssh, it's more fun; the calendar doesn't launch them.
var sshOnly = true

// onAdventServer: the advent server (day-00/userdata.sh) keeps the days of its accounts there.
var adventDir = "/etc/advent" // overridable at build time, to test

func onAdventServer() bool {
	_, err := os.Stat(adventDir)
	return err == nil
}

func main() {
	fake := flag.String("today", "", "pretend today is this date (YYYY-MM-DD)")
	unlock := flag.Bool("unlock-all", false, "open every door, whatever the date")
	noc := flag.Bool("noc", false, "the bonus: a festive NOC wall")
	flag.BoolVar(&sshOnly, "ssh-only", true, "the cards only give the ssh command: no launching the apps from the calendar (-ssh-only=false to launch them)")
	host := flag.String("host", "advent.opensteak.fr", "the advent server, printed in the ssh commands of the cards")
	mock := flag.Bool("mock", false, "with -noc: a fake cloud for the aquarium")
	logCmd := flag.String("logs", "", "with -noc: command feeding the logs panel, e.g. 'journalctl -f -n 20'")
	flag.Parse()

	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		paris = time.Local
	}
	today := time.Now().In(paris)

	// on the advent server, nobody but root travels in time: no peeking at the days to come
	if onAdventServer() && os.Geteuid() != 0 {
		*fake = ""
		// root opened everything (touch /etc/advent/unlock-all): the doors and the NOC follow
		_, err := os.Stat(filepath.Join(adventDir, "unlock-all"))
		*unlock = err == nil
		if christmas := time.Date(2026, 12, 25, 0, 0, 0, 0, paris); *noc && !*unlock && today.Before(christmas) {
			days := int(math.Ceil(christmas.Sub(today).Hours() / 24))
			fmt.Printf("\n  🔒  Patience ! The NOC wall is a Christmas present: it opens on December 25, in %d day(s).\n      No peeking. 🎄\n\n", days)
			return
		}
	}
	if *noc {
		runNOC(*mock, *logCmd)
		return
	}
	if *fake != "" {
		if d, err := time.ParseInLocation("2006-01-02", *fake, paris); err == nil {
			today = d
		}
	}
	opened := func(day int) bool {
		if *unlock {
			return true
		}
		door := time.Date(2026, 12, day, 0, 0, 0, 0, paris)
		return !today.Before(door)
	}

	calendar(today, opened, paris, *host)
}
