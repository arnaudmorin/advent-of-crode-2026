// ssh-chess: chess over ssh. One player connects as white (ssh white@ip), the other
// as black (ssh black@ip), and they play on the same board, with the mouse.
// The game lives in a file: disconnect, reconnect, and it goes on.
// r (by both players) starts a new game, q quits.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// Overridable at build time (-ldflags "-X main.maxDuration=1h") or with SESSION_MAX.
var maxDuration = ""

// ---------------------------------------------------------------- the shared game

type State struct {
	FEN     string          `json:"fen"`
	Moves   []string        `json:"moves"`   // in algebraic notation
	Keys    []string        `json:"keys"`    // every position, for the threefold repetition
	Last    [2]int          `json:"last"`    // the last move, for the highlight (-1 if none)
	Restart map[string]bool `json:"restart"` // who asked for a new game
	Result  string          `json:"result"`  // "", "1-0", "0-1", "½-½"
	Reason  string          `json:"reason"`
}

func newState() State {
	p, _ := ParseFEN(StartFEN)
	return State{FEN: StartFEN, Keys: []string{p.Key()}, Last: [2]int{-1, -1}, Restart: map[string]bool{}}
}

type store struct{ path string }

func (s store) load() State {
	st := newState()
	if b, err := os.ReadFile(s.path); err == nil {
		json.Unmarshal(b, &st)
	}
	if st.Restart == nil {
		st.Restart = map[string]bool{}
	}
	return st
}

// update runs fn on the latest state, under a lock, and saves it (atomically).
func (s store) update(fn func(*State) bool) State {
	lock, err := os.OpenFile(s.path+".lock", os.O_CREATE|os.O_RDWR, 0o664)
	if err == nil {
		defer lock.Close()
		syscall.Flock(int(lock.Fd()), syscall.LOCK_EX)
		defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	}
	st := s.load()
	if !fn(&st) {
		return st
	}
	b, _ := json.MarshalIndent(st, "", " ")
	tmp := fmt.Sprintf("%s.%d.tmp", s.path, os.Getpid())
	if os.WriteFile(tmp, b, 0o664) == nil {
		os.Rename(tmp, s.path)
	}
	return st
}

func (s store) modTime() time.Time {
	if fi, err := os.Stat(s.path); err == nil {
		return fi.ModTime()
	}
	return time.Time{}
}

// presence: each player touches a file; the opponent sees it.
func (s store) here(color string) {
	p := filepath.Join(filepath.Dir(s.path), color+".here")
	if os.WriteFile(p, nil, 0o664) == nil {
		now := time.Now()
		os.Chtimes(p, now, now)
	}
}

func (s store) online(color string) bool {
	fi, err := os.Stat(filepath.Join(filepath.Dir(s.path), color+".here"))
	return err == nil && time.Since(fi.ModTime()) < 6*time.Second
}

// play checks and plays a move for color; it returns why it was refused, if it was.
func play(st *State, color string, m Move) string {
	if st.Result != "" {
		return "the game is over: r for a new one"
	}
	p, err := ParseFEN(st.FEN)
	if err != nil {
		return "the game is broken: r for a new one"
	}
	if (color == "white") != p.White {
		return "it's not your turn"
	}
	legal := p.Legal()
	ok := false
	for _, l := range legal {
		if l == m {
			ok = true
		}
	}
	if !ok {
		return "that move is not allowed"
	}
	san := p.SAN(m, legal)
	n := p.Apply(m)
	st.FEN, st.Last = n.FEN(), [2]int{m.From, m.To}
	st.Moves = append(st.Moves, san)
	st.Keys = append(st.Keys, n.Key())
	st.Restart = map[string]bool{}
	// is it over?
	reps := 0
	for _, k := range st.Keys {
		if k == n.Key() {
			reps++
		}
	}
	switch {
	case len(n.Legal()) == 0 && n.InCheck():
		st.Result, st.Reason = map[bool]string{true: "0-1", false: "1-0"}[n.White], "checkmate"
	case len(n.Legal()) == 0:
		st.Result, st.Reason = "½-½", "stalemate"
	case n.InsufficientMaterial():
		st.Result, st.Reason = "½-½", "insufficient material"
	case reps >= 3:
		st.Result, st.Reason = "½-½", "threefold repetition"
	case n.Half >= 100:
		st.Result, st.Reason = "½-½", "50-move rule"
	}
	return ""
}

// ---------------------------------------------------------------- main

func main() {
	color := flag.String("color", "", "white or black (default: from the login name)")
	hotseat := flag.Bool("hotseat", false, "both colors on this screen, a private game")
	statePath := flag.String("state", "", "the game file (default: /var/lib/ssh-chess/game.json if it exists, else in /tmp)")
	flag.Parse()

	if *color == "" {
		if u := os.Getenv("USER"); u == "white" || u == "black" {
			*color = u
		}
	}
	if *hotseat {
		*color = "hotseat"
	}
	if *color != "white" && *color != "black" && *color != "hotseat" {
		fmt.Fprintln(os.Stderr, "ssh-chess: -color white, -color black, or -hotseat")
		os.Exit(1)
	}
	syscall.Umask(0o002) // the two players are two users of the same group: they share the files
	path := *statePath
	switch {
	case path != "":
	case *hotseat:
		path = filepath.Join(os.TempDir(), fmt.Sprintf("ssh-chess-hotseat-%d.json", os.Getpid()))
		defer os.Remove(path)
		defer os.Remove(path + ".lock")
	default:
		path = "/var/lib/ssh-chess/game.json"
		if _, err := os.Stat(filepath.Dir(path)); err != nil {
			path = filepath.Join(os.TempDir(), "ssh-chess.json")
		}
	}
	os.MkdirAll(filepath.Dir(path), 0o2775)
	ui(store{path}, *color)
}
