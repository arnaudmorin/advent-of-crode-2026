# Day 16 — December 16, 2026

## The app

**hohoho** — every `o` of your terminal becomes une boule de Noël. 🎄

```
père-n●ël@p●le-n●rd:~$ ech● "H● h● h●, j●yeux N●ël à t●us les ●pérateurs !"
H● h● h●, j●yeux N●ël à t●us les ●pérateurs !
```

Your shell runs in a PTY ([creack/pty](https://github.com/creack/pty)), and its output goes into a virtual terminal emulator ([vt10x](https://github.com/hinshun/vt10x)). The emulated screen is then redrawn with:

- every `o` (and `ô`, `ö`, `ó`…) as a small bauble `●`, and every `O` as a big one `◉`;
- each bauble with its own color (red, gold, silver, green, blue, pink), fixed by its position so the screen doesn't flicker;
- a few baubles twinkling now and then. Only the cells that change are sent, so it stays cheap over ssh;
- a little hook `╽` above the big ones, when nothing is written above them.

Because it changes the emulated screen and not the bytes, it works on everything: `ls`, `htop`, `vim`. Your files and commands keep their real `o`s; you just can't see them anymore.

`Ctrl-]` takes the decorations down, or puts them back.

## Usage

```sh
go run .                  # your shell, decorated
go run . -- htop          # any command
go run . -demo            # a fake user types commands full of o's (safe for ssh)
```

`exit` your shell to come back.

## Deploy on OpenStack: decorate everybody

[`userdata.sh`](userdata.sh) installs hohoho as an sshd `ForceCommand` for **everybody** who connects to the server:

- Interactive sessions get a decorated login shell, and `ssh -t host htop` is decorated too.
- Anything without a terminal is passed through untouched: `scp`, `sftp`, `rsync`, ansible.
- The ways out: `Ctrl-]` for the session, `touch ~/.nohohoho` for one user, `touch /etc/hohoho.off` for everybody.
- It also creates an anonymous `hohoho` account that only replays the demo, fireworks style.

With your `openrc` sourced, from the root of this repository:

```sh
./day-16/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-16`, waits until it is ready (a minute or two), and prints the `ssh` command(s) to use. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

To try it with a real shell, no ssh key needed, log in as `santa` with the password **`santacrode`** (`boot.sh` prints the command).

You will be decorated, like everybody: try `ls -l /`, `htop`, `vim`.

Crade disclaimers: the full-screen redraw replaces your terminal's scrollback while you're connected, and apps that want the mouse don't get it.
