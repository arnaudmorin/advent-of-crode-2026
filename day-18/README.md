# Day 18 — December 18, 2026

## The app

**pocket-fireworks** — `ssh sparks@ip`: fireworks over a night city, with your words in sparks. 🎆

Rockets launch by themselves, explode (spheres, rings, golden willows, crackles) and leave light trails over a skyline with lit windows. Everything is software-rendered in truecolor, two pixels per character with half blocks.

The twist: **type a message and press Enter**, and it is written in sparks **on the screen of everyone connected** at that moment. Sessions share an append-only file (`/var/tmp/pocket-fireworks/messages`), so strangers can say hello to each other in fireworks.

- `space`: a salvo. `Tab`: the finale.
- When the session ends (2 minutes over ssh), there's a last finale and a *Bonne nuit !*
- Only the cells that change are sent each frame, since a night sky is mostly static. That keeps it smooth over ssh.

The welcome message (*Joyeux Noël* by default) comes from `-m` or the `POCKET_FIREWORKS_MESSAGE` variable. It uses the 5×7 sparks font of [fireworks](https://github.com/arnaudmorin/fireworks) (`font.go`, Apache-2.0).

## Usage

```sh
go run .                       # open it in two terminals and talk to yourself
go run . -m "Merci Emma!"
FRAMES=100 SHOT=/tmp/fireworks.png go test -run TestRender .   # render a frame to a PNG
```

Keys: type then `Enter` to send, `space` salvo, `Tab` finale, `Esc` quit (or clear what you typed).

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-18/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-18`, waits until it is ready (a minute or two), and prints the `ssh` command(s) to use. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

Optionally, change the welcome message: `MESSAGE="Merci Emma!" ./day-18/boot.sh`.

[`userdata.sh`](userdata.sh) sets up the anonymous `sparks` account, fireworks style (empty password, `ForceCommand`, no forwarding, CPU/RAM slice, sessions of 2 minutes).
