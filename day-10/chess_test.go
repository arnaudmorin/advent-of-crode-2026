package main

import "testing"

func perft(p Pos, depth int) int {
	if depth == 0 {
		return 1
	}
	ms := p.Legal()
	if depth == 1 {
		return len(ms)
	}
	n := 0
	for _, m := range ms {
		n += perft(p.Apply(m), depth-1)
	}
	return n
}

// The reference numbers of the chess programming wiki: every legal move, counted.
func TestPerft(t *testing.T) {
	cases := []struct {
		name, fen string
		counts    []int
	}{
		{"start", StartFEN, []int{20, 400, 8902, 197281}},
		// kiwipete: castling, en passant, promotions, pins everywhere
		{"kiwipete", "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1", []int{48, 2039, 97862}},
		// position 3: en passant and discovered checks along the rank
		{"position3", "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", []int{14, 191, 2812, 43238}},
		// position 4: promotions, castling through check
		{"position4", "r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1", []int{6, 264, 9467}},
		// position 5
		{"position5", "rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8", []int{44, 1486, 62379}},
	}
	for _, c := range cases {
		p, err := ParseFEN(c.fen)
		if err != nil {
			t.Fatal(err)
		}
		for d, want := range c.counts {
			if got := perft(p, d+1); got != want {
				t.Errorf("%s depth %d: %d moves, want %d", c.name, d+1, got, want)
			}
		}
	}
}

func TestFENRoundTrip(t *testing.T) {
	for _, fen := range []string{StartFEN, "r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1"} {
		p, _ := ParseFEN(fen)
		if p.FEN() != fen {
			t.Errorf("%s became %s", fen, p.FEN())
		}
	}
}

func TestSAN(t *testing.T) {
	p, _ := ParseFEN(StartFEN)
	play := func(from, to string) string {
		f := int(from[0]-'a') + int(from[1]-'1')*8
		tt := int(to[0]-'a') + int(to[1]-'1')*8
		legal := p.Legal()
		for _, m := range legal {
			if m.From == f && m.To == tt && (m.Promo == 0 || m.Promo == 'q') {
				s := p.SAN(m, legal)
				p = p.Apply(m)
				return s
			}
		}
		t.Fatalf("%s%s is not legal", from, to)
		return ""
	}
	// the scholar's mate
	got := []string{play("e2", "e4"), play("e7", "e5"), play("f1", "c4"), play("b8", "c6"), play("d1", "h5"), play("g8", "f6"), play("h5", "f7")}
	want := []string{"e4", "e5", "Bc4", "Nc6", "Qh5", "Nf6", "Qxf7#"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("move %d: %s, want %s", i, got[i], want[i])
		}
	}
	if len(p.Legal()) != 0 || !p.InCheck() {
		t.Error("it should be checkmate")
	}
}
