# Day 19 — December 19, 2026

## The app

**ssh-guestbook** — `ssh guestbook@ip`: leave a message, then watch everyone's messages go by in sparks. 📖

1. You're asked to sign the guestbook: one line, 60 characters max (`Esc` to just watch).
2. Then every message scrolls across the screen as a twinkling marquee, written with the 5×7 **sparks font** of [fireworks](https://github.com/arnaudmorin/fireworks). The latest messages are listed below with their date.

Storage is a single flat file (`/var/tmp/guestbook/book.txt`, one `RFC3339<TAB>message` per line, the last 500 kept), written under `flock` with an atomic rename. Crade but safe enough.

**Moderation**: a comma-separated list of banned words comes from the `guestbook_banned` instance property (passed as `GUESTBOOK_BANNED`). Banned words are replaced by `♥♥♥`.

## Usage

```sh
go run .                                  # uses /var/tmp/guestbook/book.txt
go run . -book /tmp/my-book.txt
GUESTBOOK_BANNED="prod,friday" go run .
```

Keys: type then `Enter` to sign, `Esc` to just watch, `n` next message, `q` quit.

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-19/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-19`, waits until it is ready (a minute or two), and prints the `ssh` command(s) to use. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

Optionally, ban some words: `BANNED="badword,otherbadword" ./day-19/boot.sh`.

[`userdata.sh`](userdata.sh) sets up the anonymous `guestbook` account, fireworks style (sessions of 5 minutes max).
