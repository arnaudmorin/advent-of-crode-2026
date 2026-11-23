package main

// chess.go — the rules. A position is a FEN-like struct; moves are checked for real:
// piece moves, captures, check, castling, en passant, promotion, mate, stalemate.
// Squares: 0 = a1 … 7 = h1, 8 = a2 … 63 = h8.

import (
	"fmt"
	"strconv"
	"strings"
)

type Pos struct {
	B      [64]byte // '.' empty, PNBRQK white, pnbrqk black
	White  bool     // white to move
	Castle string   // subset of "KQkq"
	EP     int      // en passant target square, -1 if none
	Half   int      // halfmoves since the last capture or pawn move (50-move rule)
	Full   int      // move number
}

type Move struct {
	From, To int
	Promo    byte // 'q', 'r', 'b', 'n' (lowercase), 0 if none
}

const StartFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

func isWhite(c byte) bool { return c >= 'A' && c <= 'Z' }
func isBlack(c byte) bool { return c >= 'a' && c <= 'z' }
func lower(c byte) byte {
	if isWhite(c) {
		return c + 32
	}
	return c
}
func sq(f, r int) int          { return r*8 + f }
func onBoard(f, r int) bool    { return f >= 0 && f < 8 && r >= 0 && r < 8 }
func SquareName(s int) string  { return string([]byte{byte('a' + s%8), byte('1' + s/8)}) }
func (p *Pos) own(c byte) bool { return c != '.' && isWhite(c) == p.White }

func ParseFEN(fen string) (Pos, error) {
	var p Pos
	f := strings.Fields(fen)
	if len(f) < 4 {
		return p, fmt.Errorf("bad FEN %q", fen)
	}
	for i := range p.B {
		p.B[i] = '.'
	}
	r, file := 7, 0
	for _, c := range []byte(f[0]) {
		switch {
		case c == '/':
			r, file = r-1, 0
		case c >= '1' && c <= '8':
			file += int(c - '0')
		default:
			if !onBoard(file, r) {
				return p, fmt.Errorf("bad FEN %q", fen)
			}
			p.B[sq(file, r)] = c
			file++
		}
	}
	p.White = f[1] == "w"
	if f[2] != "-" {
		p.Castle = f[2]
	}
	p.EP = -1
	if f[3] != "-" && len(f[3]) == 2 {
		p.EP = sq(int(f[3][0]-'a'), int(f[3][1]-'1'))
	}
	p.Full = 1
	if len(f) >= 6 {
		p.Half, _ = strconv.Atoi(f[4])
		p.Full, _ = strconv.Atoi(f[5])
	}
	return p, nil
}

func (p Pos) FEN() string {
	var b strings.Builder
	for r := 7; r >= 0; r-- {
		empty := 0
		for f := 0; f < 8; f++ {
			c := p.B[sq(f, r)]
			if c == '.' {
				empty++
				continue
			}
			if empty > 0 {
				b.WriteByte(byte('0' + empty))
				empty = 0
			}
			b.WriteByte(c)
		}
		if empty > 0 {
			b.WriteByte(byte('0' + empty))
		}
		if r > 0 {
			b.WriteByte('/')
		}
	}
	side, castle, ep := "b", p.Castle, "-"
	if p.White {
		side = "w"
	}
	if castle == "" {
		castle = "-"
	}
	if p.EP >= 0 {
		ep = SquareName(p.EP)
	}
	return fmt.Sprintf("%s %s %s %s %d %d", b.String(), side, castle, ep, p.Half, p.Full)
}

// Key identifies a position for the threefold repetition: no move counters.
func (p Pos) Key() string {
	f := strings.Fields(p.FEN())
	return strings.Join(f[:4], " ")
}

var (
	knightD = [][2]int{{1, 2}, {2, 1}, {2, -1}, {1, -2}, {-1, -2}, {-2, -1}, {-2, 1}, {-1, 2}}
	kingD   = [][2]int{{1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}, {1, -1}}
	rookD   = [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	bishopD = [][2]int{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
)

// Attacked: is square s attacked by the given side?
func (p *Pos) Attacked(s int, byWhite bool) bool {
	f, r := s%8, s/8
	piece := func(c byte) byte { // the attacker's letter for this side
		if byWhite {
			return c - 32
		}
		return c
	}
	// pawns
	pr := r - 1
	if !byWhite {
		pr = r + 1
	}
	for _, df := range []int{-1, 1} {
		if onBoard(f+df, pr) && p.B[sq(f+df, pr)] == piece('p') {
			return true
		}
	}
	for _, d := range knightD {
		if onBoard(f+d[0], r+d[1]) && p.B[sq(f+d[0], r+d[1])] == piece('n') {
			return true
		}
	}
	for _, d := range kingD {
		if onBoard(f+d[0], r+d[1]) && p.B[sq(f+d[0], r+d[1])] == piece('k') {
			return true
		}
	}
	slide := func(dirs [][2]int, a, b byte) bool {
		for _, d := range dirs {
			for x, y := f+d[0], r+d[1]; onBoard(x, y); x, y = x+d[0], y+d[1] {
				c := p.B[sq(x, y)]
				if c == '.' {
					continue
				}
				if c == piece(a) || c == piece(b) {
					return true
				}
				break
			}
		}
		return false
	}
	return slide(rookD, 'r', 'q') || slide(bishopD, 'b', 'q')
}

func (p *Pos) king(white bool) int {
	k := byte('k')
	if white {
		k = 'K'
	}
	for i, c := range p.B {
		if c == k {
			return i
		}
	}
	return -1
}

func (p *Pos) InCheck() bool {
	k := p.king(p.White)
	return k >= 0 && p.Attacked(k, !p.White)
}

// pseudo: moves that follow the pieces' rules, without checking our king's safety.
func (p *Pos) pseudo() []Move {
	var ms []Move
	add := func(from, to int) {
		c := p.B[from]
		if lower(c) == 'p' && (to/8 == 7 || to/8 == 0) {
			for _, pr := range []byte("qrbn") {
				ms = append(ms, Move{from, to, pr})
			}
			return
		}
		ms = append(ms, Move{From: from, To: to})
	}
	for s, c := range p.B {
		if !p.own(c) {
			continue
		}
		f, r := s%8, s/8
		switch lower(c) {
		case 'p':
			dir, start := 1, 1
			if !p.White {
				dir, start = -1, 6
			}
			if onBoard(f, r+dir) && p.B[sq(f, r+dir)] == '.' {
				add(s, sq(f, r+dir))
				if r == start && p.B[sq(f, r+2*dir)] == '.' {
					add(s, sq(f, r+2*dir))
				}
			}
			for _, df := range []int{-1, 1} {
				if !onBoard(f+df, r+dir) {
					continue
				}
				t := sq(f+df, r+dir)
				if (p.B[t] != '.' && !p.own(p.B[t])) || t == p.EP {
					add(s, t)
				}
			}
		case 'n', 'k':
			dirs := knightD
			if lower(c) == 'k' {
				dirs = kingD
			}
			for _, d := range dirs {
				if onBoard(f+d[0], r+d[1]) {
					t := sq(f+d[0], r+d[1])
					if !p.own(p.B[t]) {
						add(s, t)
					}
				}
			}
		default: // sliders
			var dirs [][2]int
			switch lower(c) {
			case 'r':
				dirs = rookD
			case 'b':
				dirs = bishopD
			case 'q':
				dirs = append(append([][2]int{}, rookD...), bishopD...)
			}
			for _, d := range dirs {
				for x, y := f+d[0], r+d[1]; onBoard(x, y); x, y = x+d[0], y+d[1] {
					t := sq(x, y)
					if p.own(p.B[t]) {
						break
					}
					add(s, t)
					if p.B[t] != '.' {
						break
					}
				}
			}
		}
	}
	// castling: the king and the rook have not moved, nothing between them,
	// and the king does not start, cross or land on an attacked square
	castle := func(right byte, king, rook, to int, between, safe []int) {
		if !strings.ContainsRune(p.Castle, rune(right)) {
			return
		}
		k, rk := byte('K'), byte('R')
		if !p.White {
			k, rk = 'k', 'r'
		}
		if p.B[king] != k || p.B[rook] != rk {
			return
		}
		for _, b := range between {
			if p.B[b] != '.' {
				return
			}
		}
		for _, s := range safe {
			if p.Attacked(s, !p.White) {
				return
			}
		}
		ms = append(ms, Move{From: king, To: to})
	}
	if p.White {
		castle('K', 4, 7, 6, []int{5, 6}, []int{4, 5, 6})
		castle('Q', 4, 0, 2, []int{1, 2, 3}, []int{4, 3, 2})
	} else {
		castle('k', 60, 63, 62, []int{61, 62}, []int{60, 61, 62})
		castle('q', 60, 56, 58, []int{57, 58, 59}, []int{60, 59, 58})
	}
	return ms
}

// Apply plays a move (assumed legal) and returns the new position.
func (p Pos) Apply(m Move) Pos {
	n := p
	c := n.B[m.From]
	captured := n.B[m.To]
	n.B[m.To], n.B[m.From] = c, '.'
	switch lower(c) {
	case 'p':
		if m.To == p.EP { // en passant: the captured pawn is behind
			if p.White {
				n.B[m.To-8] = '.'
			} else {
				n.B[m.To+8] = '.'
			}
		}
		if m.Promo != 0 {
			n.B[m.To] = m.Promo
			if p.White {
				n.B[m.To] = m.Promo - 32
			}
		}
	case 'k':
		if m.To-m.From == 2 { // castling: the rook jumps over
			n.B[m.From+1], n.B[m.From+3] = n.B[m.From+3], '.'
		}
		if m.From-m.To == 2 {
			n.B[m.From-1], n.B[m.From-4] = n.B[m.From-4], '.'
		}
	}
	// castling rights: lost when the king moves, or a rook moves or is captured
	drop := func(r string) { n.Castle = strings.ReplaceAll(n.Castle, r, "") }
	if c == 'K' {
		drop("K")
		drop("Q")
	}
	if c == 'k' {
		drop("k")
		drop("q")
	}
	for s, r := range map[int]string{7: "K", 0: "Q", 63: "k", 56: "q"} {
		if m.From == s || m.To == s {
			drop(r)
		}
	}
	n.EP = -1
	if lower(c) == 'p' && (m.To-m.From == 16 || m.From-m.To == 16) {
		n.EP = (m.From + m.To) / 2
	}
	n.Half++
	if lower(c) == 'p' || captured != '.' {
		n.Half = 0
	}
	if !p.White {
		n.Full++
	}
	n.White = !p.White
	return n
}

// Legal: the moves that do not leave our own king in check.
func (p Pos) Legal() []Move {
	var ms []Move
	for _, m := range p.pseudo() {
		n := p.Apply(m)
		k := n.king(p.White)
		if k >= 0 && !n.Attacked(k, !p.White) {
			ms = append(ms, m)
		}
	}
	return ms
}

// SAN writes a legal move in standard algebraic notation: Nf3, exd5, O-O, e8=Q+, Qxf7#.
func (p Pos) SAN(m Move, legal []Move) string {
	c := p.B[m.From]
	var s string
	switch {
	case lower(c) == 'k' && m.To-m.From == 2:
		s = "O-O"
	case lower(c) == 'k' && m.From-m.To == 2:
		s = "O-O-O"
	case lower(c) == 'p':
		if m.From%8 != m.To%8 {
			s = string(rune('a'+m.From%8)) + "x"
		}
		s += SquareName(m.To)
		if m.Promo != 0 {
			s += "=" + strings.ToUpper(string(m.Promo))
		}
	default:
		s = strings.ToUpper(string(lower(c)))
		sameFile, sameRank, other := false, false, false
		for _, o := range legal {
			if o.To == m.To && o.From != m.From && p.B[o.From] == c {
				other = true
				if o.From%8 == m.From%8 {
					sameFile = true
				}
				if o.From/8 == m.From/8 {
					sameRank = true
				}
			}
		}
		if other {
			switch {
			case !sameFile:
				s += string(rune('a' + m.From%8))
			case !sameRank:
				s += string(rune('1' + m.From/8))
			default:
				s += SquareName(m.From)
			}
		}
		if p.B[m.To] != '.' {
			s += "x"
		}
		s += SquareName(m.To)
	}
	n := p.Apply(m)
	if n.InCheck() {
		if len(n.Legal()) == 0 {
			s += "#"
		} else {
			s += "+"
		}
	}
	return s
}

// InsufficientMaterial: nobody can ever mate (king alone, or king and one minor piece).
func (p *Pos) InsufficientMaterial() bool {
	minors := 0
	for _, c := range p.B {
		switch lower(c) {
		case 'p', 'r', 'q':
			return false
		case 'b', 'n':
			minors++
		}
	}
	return minors <= 1
}
