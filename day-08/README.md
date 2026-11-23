# Day 8 — December 8, 2026

## The app

**snowfall** — `ssh snow@ip`, and watch the snow fall on a night city. ❄

The snow piles up on the roofs and in the streets, and the pile is **shared**: every connected session adds its landed flakes to a common pile (a small JSON file in `/var/tmp/snowfall`, protected by `flock`). The more people are connected, the more snow falls and the deeper it gets. When the pile gets too deep, a snowplow (*CHASSE-NEIGE*) drives through every connected screen and clears it.

Press `space` to shake the sky.

## Usage

```sh
go run .                          # locally
go run . -m "Joyeux Noël"         # with a message
go run . -state /tmp/my-snow      # another shared pile
```

Open it in several terminals at once to see the pile grow faster.

Keys: `space` more snow, `q` quit. A session length can be set at build time: `go build -ldflags "-X main.maxDuration=2m"`.

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-08/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-08`, waits until it is ready (a minute or two), and prints the `ssh` command(s) to use. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

Optionally, put a message under the snow: `MESSAGE="Joyeux Noël" ./day-08/boot.sh`.

[`userdata.sh`](userdata.sh) downloads the prebuilt app (from `https://www.arnaudmorin.fr/d/day-08`), creates a `snow` user with an empty password and the app as its login shell, and locks it down in sshd (`ForceCommand`, no forwarding), exactly like fireworks.
