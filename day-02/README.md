# Day 2 — December 2, 2026

## The app

**dmesg-karaoke** — sing along with your kernel. 🎤

The last kernel messages are displayed karaoke-style: words light up one by one while a red ball bounces over the current word. The previous line fades above and the next lyrics wait below. Musical notes dance in the background.

Lyrics come from `dmesg`, then `journalctl -k`, then `journalctl`, whichever works first. When none is readable (dmesg usually needs root), it sings *the greatest kernel hits*: OOM killer, soft lockups, links going down…

## Usage

```sh
go run .                       # sing the last 40 kernel lines
sudo go run .                  # with real dmesg
go run . -f /var/log/syslog    # sing any file
go run . -n 100 -tempo 1.5     # more lines, faster
```

Keys: `space` pause, `←`/`→` previous/next line, `+`/`-` tempo, `q` quit.

On the server, it's also installed as `dmesg` (in `/usr/local/bin`, the real `/usr/bin/dmesg` is untouched): typed in a terminal, `dmesg` sings. With arguments or through a pipe (`dmesg -T`, `dmesg | grep usb`), the real `dmesg` answers, so scripts keep working, and so does the karaoke itself, which reads the real one.

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-02/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-02`, waits until it is ready, and prints the `ssh` command. Log in as `santa`, password **`santacrode`** (no ssh key needed): a clean motd tells you what to type. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

`santa` is in the `adm` and `systemd-journal` groups, so the karaoke can read the kernel logs from the journal (`dmesg` itself is for root).
