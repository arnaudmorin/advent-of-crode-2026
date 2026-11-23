# Day 10 — December 10, 2026

## The app

**ssh-chess** — chess over ssh, for two. ♞

One player connects as `white`, the other as `black`, on the same server, and they play on the same board:

```sh
ssh white@<server>      # you
ssh black@<server>      # your opponent, from anywhere
```

- **Christmas looks**: a pine-green and snow board in a candy-cane frame, snow falling around, and pixel-art pieces (8×8 pixels drawn with half blocks, [`sprites.go`](sprites.go)): ivory with a dark outline and red details for white, ebony with a champagne outline and gold details for black. That needs a terminal of about 100×36; smaller ones get the pieces as glyphs on a contrasting pad.
- **With the mouse**: click a piece, its legal moves show up (a dot, or red corners for a capture), click the square. Arrows and `Enter` work too. Black sees the board from its side.
- **Every move is checked**: how each piece moves, captures, check (you can't leave your king in check), castling, en passant, promotion (choose the piece, the queen by default). The game knows checkmate, stalemate, and the draws: threefold repetition, the 50-move rule, insufficient material. The rules engine ([`chess.go`](chess.go)) is checked with perft: it counts every legal position a few moves deep, from five reference positions, against the published numbers (`go test`).
- **Disconnect, reconnect**: the game lives in a file on the server (`/var/lib/ssh-chess/game.json`, written under a lock), not in your session. Come back later, it's still your turn. The panel shows whether your opponent is here, the moves in algebraic notation, and the pieces taken.
- **`r`** asks for a new game: it starts once **both** players pressed it. **`q`** quits.

## Usage

```sh
go run . -color white          # in one terminal
go run . -color black          # in another one: the same game
go run . -hotseat              # both colors on one screen, a private game
go test                        # the rules, checked with perft
```

On the server, the color comes from the login name (`white` or `black`).

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-10/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-10`, waits until it is ready (a minute or two), and prints the two `ssh` commands. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

[`userdata.sh`](userdata.sh) creates the two anonymous accounts, `white` and `black` (empty password, the game as their only command, no forwarding), fireworks style. They're both in the `chess` group, which owns the game in `/var/lib/ssh-chess`.
