# Day 14 — December 14, 2026

## The app

**medor** — Médor, a small dog, goes for a walk in your terminal. 🐕

Médor is pixel art: 18×10 truecolor pixels drawn with half blocks, a brown coat, a white belly, a red collar and a pink tongue. He walks along the sidewalk, sniffs around (*sniff sniff*), sits and wags his tail. From time to time he stops, squats and… leaves a little 💩 behind. It stays there. Pick it up, or the neighbor gets angry (*« Le voisin n'est pas content. Ramassez, enfin ! »*).

- Click on a poop (or press `r`) to pick it up. Médor says *merci ♥*.
- `b` throws a bone: he runs after it and chews it.
- `c` (or a click on him) pets him.

### Médor while you work: `--overlay`

```sh
medor --overlay
```

Your shell starts in a PTY ([creack/pty](https://github.com/creack/pty)), and its output goes into a virtual terminal ([vt10x](https://github.com/hinshun/vt10x)) drawn on the top of the screen. Médor walks in his own little street on the last 8 lines, below your shell, while you work. Everything you type goes to your shell, except `Ctrl-]`, which picks up the poops. `exit` your shell and Médor goes home.

```sh
medor --overlay -- htop     # any command instead of $SHELL
```

## Usage

```sh
go run .                # the full walk
go run . -ascii         # @ instead of 💩, for terminals without emoji
go run . --overlay      # your shell, with Médor below
```

The full walk is a pure terminal app, like fireworks: the day 0 server serves it to anybody as `ssh medor@ip`.

## Deploy on OpenStack (ssh santa@ip)

With your `openrc` sourced, from the root of this repository:

```sh
./day-14/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-14`, waits until it is ready (a minute or two), and prints the `ssh` command. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

Log in as `santa`, password **`santacrode`** (no ssh key needed): a real shell, in `medor --overlay`. You work up there, Médor walks down here, and a motd tells you how to pick up after him (`Ctrl-]`). `exit`, and he goes home.

`ssh host 'cmd'` without a terminal, `scp` and `sftp` get a plain bash, no dog, so they keep working.
