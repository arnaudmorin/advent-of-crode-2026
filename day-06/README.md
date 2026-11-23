# Day 6 — December 6, 2026

## The app

**ping-pong** — Pong, where the network plays against you. 🏓

The ball speed is the real ICMP round-trip time to a host:

- 1 ms on your LAN: already a decent rally.
- 10 ms: it gets serious.
- 30 ms and more, the other side of the planet: good luck.
- every hit speeds the ball up a little more (up to ×1.8), until someone scores.
- Packet loss: the ball vanishes, and it keeps moving while you can't see it.

A sparkline at the bottom shows the RTT history (`×` = lost packet). The CPU paddle is a bit lazy, like the on-call engineer at 3 am.

It shells out to the system `ping` (which already has the right capabilities), so no root is needed.

## Usage

```sh
go run .                 # plays against 1.1.1.1
go run . 8.8.8.8
go run . my-flaky-vpn.example.com
```

Keys: `↑`/`↓` (or `w`/`s`, `z` for AZERTY people) move, `q` quit.

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-06/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-06`, waits until it is ready, and prints the `ssh` command. Log in as `santa`, password **`santacrode`** (no ssh key needed): a clean motd tells you what to type. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.
