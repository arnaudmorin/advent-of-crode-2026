# Day 9 — December 9, 2026

## The app

**llehs** — a mirrored shell where everything reads right to left. 🪞

```
                                      "!blrow ,olleH" ohce $~:shell
                                                      !blrow ,olleH
```

Your `$SHELL` runs in a PTY ([creack/pty](https://github.com/creack/pty)), and its output is fed into a virtual terminal emulator ([vt10x](https://github.com/hinshun/vt10x)). The emulated screen is then redrawn with every row reversed. Because it mirrors the screen and not the byte stream, full-screen apps work too: `htop`, `vim` and `less` all come out mirrored.

Crade extras:

- **Glyphs are mirrored**: `(`↔`)`, `<`↔`>`, `/`↔`\`, `┌`↔`┐`, and even `b`↔`d`, `p`↔`q`.
- **Keys are swapped "for consistency"**: `←` moves right, `→` moves left, `Ctrl-A` goes to the end and `Ctrl-E` to the start.
- **`-evil`**: starts normal, then flips at a random moment (and keeps flipping every 20–80 s).
- **`Ctrl-]`**: flips the mirror on demand, the emergency exit for your sanity.

## Usage

```sh
go run .                     # your $SHELL, mirrored
go run . -- htop             # any command
go run . -evil               # send it to a colleague
go run . -no-glyphs -no-keys # mirror only the screen
go run . -demo               # a fake user types fixed commands (the anonymous mirror@ account of the day 0 server)
```

Exit the shell (`exit`) to come back.

## Deploy on OpenStack (ssh santa@ip)

With your `openrc` sourced, from the root of this repository:

```sh
./day-09/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-09`, waits until it is ready (a minute or two), and prints the `ssh` command. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

Log in as `santa`, password **`santacrode`** (no ssh key needed): you land straight in a real shell, mirrored. Even the motd is mirrored: read it right to left, or press `Ctrl-]` to flip back to normal (and again). Then type real commands: `ls -l /`, `htop`, `vim`.

`ssh host 'cmd'` without a terminal, `scp` and `sftp` get a plain bash, no mirror, so they keep working.
