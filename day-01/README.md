# Day 1 — December 1, 2026

## The app

**uptime-tree** — an ASCII Christmas tree that decorates itself with your server's uptime.

- One bauble per minute of uptime: you can watch it fill. Once the tree is full, it gently suggests a reboot.
- The tree feels the heat of the server (the CPU usage, read from `/proc/stat` and smoothed over a second, or the load average if it is higher):
  - **calme**: gentle snow, slow lights;
  - **tranquille**: the wind rises, the snow falls faster, the lights blink faster;
  - **ça chauffe**: the snow turns into rain, and the tree warms up, from green to orange, starting from the bottom;
  - **EN FEU**: every CPU is busy, and the tree burns. Flames climb it, embers fly, smoke rises above the spinning star, the sky turns red and the whole thing shakes.
- A thermometer on the right shows the heat, with the CPU usage.
- The status line tells you how the server feels.

Useless? Absolutely.

## Usage

```sh
go run .
```

Keys: `q` / `Esc` quit.

Pure standard library, Linux only (it reads `/proc/uptime`, `/proc/loadavg` and `/proc/stat`).

On the server, it's also installed as `uptime` (in `/usr/local/bin`, the real `/usr/bin/uptime` is untouched): typed in a terminal, `uptime` shows the tree. With arguments or through a pipe (`uptime -p`, `uptime | cut …`), the real `uptime` answers, so scripts keep working.

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-01/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-01`, waits until it is ready, and prints the `ssh` command. Log in as `santa`, password **`santacrode`** (no ssh key needed): a clean motd tells you what to type. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

The tree gets one bauble per minute of uptime, so on a fresh server you can watch it fill. The motd explains how to keep every CPU busy, to set the tree on fire.
