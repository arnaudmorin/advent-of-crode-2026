// fortune-ops: French on-call fortunes, told by a grumpy SRE penguin.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"unicode/utf8"
)

//go:embed fortunes.txt
var embedded string

const penguin = `
        \
         \    .--.
             |o_o |   ☕
             |:_/ |  /
            //   \ \
           (|     | )
          /'\_   _/'\
          \___)=(___/  le manchot d'astreinte`

func wrap(s string, w int) []string {
	var lines []string
	cur := ""
	for _, word := range strings.Split(s, " ") { // not Fields: keep French non-breaking spaces
		if word == "" {
			continue
		}
		if cur != "" && utf8.RuneCountInString(cur)+1+utf8.RuneCountInString(word) > w {
			lines = append(lines, cur)
			cur = ""
		}
		if cur != "" {
			cur += " "
		}
		cur += word
	}
	return append(lines, cur)
}

func bubble(lines []string) string {
	w := 0
	for _, l := range lines {
		w = max(w, utf8.RuneCountInString(l))
	}
	var b strings.Builder
	b.WriteString(" " + strings.Repeat("_", w+2) + "\n")
	for i, l := range lines {
		left, right := "|", "|"
		switch {
		case len(lines) == 1:
			left, right = "<", ">"
		case i == 0:
			left, right = "/", "\\"
		case i == len(lines)-1:
			left, right = "\\", "/"
		}
		b.WriteString(fmt.Sprintf("%s %s%s %s\n", left, l, strings.Repeat(" ", w-utf8.RuneCountInString(l)), right))
	}
	b.WriteString(" " + strings.Repeat("-", w+2))
	return b.String()
}

func main() {
	impostor("fortune") // installed as fortune too: see impostor.go
	file := flag.String("f", "", "read fortunes from this file (one per line) instead of the embedded ones")
	quiet := flag.Bool("q", false, "no penguin, just the fortune")
	all := flag.Bool("a", false, "print all fortunes")
	width := flag.Int("w", 50, "bubble width")
	flag.Parse()

	src := embedded
	if *file != "" {
		b, err := os.ReadFile(*file)
		if err != nil {
			fmt.Fprintln(os.Stderr, "le manchot ne trouve pas le fichier :", err)
			os.Exit(1)
		}
		src = string(b)
	}
	var fortunes []string
	for _, l := range strings.Split(src, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			fortunes = append(fortunes, l)
		}
	}
	if *all {
		for _, f := range fortunes {
			fmt.Println("- " + f)
		}
		return
	}
	f := fortunes[rand.Intn(len(fortunes))]
	if flag.NArg() > 0 { // fortune-ops "your own excuse"
		f = strings.Join(flag.Args(), " ")
	}
	if *quiet {
		fmt.Println(f)
		return
	}
	color := func(code, s string) string { return s }
	if fi, err := os.Stdout.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
		color = func(code, s string) string { return "\x1b[" + code + "m" + s + "\x1b[0m" }
	}
	fmt.Println(color("1;33", bubble(wrap(f, *width))))
	fmt.Println(color("36", strings.TrimPrefix(penguin, "\n")))
}
