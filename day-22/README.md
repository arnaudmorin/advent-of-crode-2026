# Day 22 — December 22, 2026

## The app

**traineau-route** — `traceroute`, by sleigh: Santa flies hop by hop over the roofs of the routers, all the way to your destination's chimney. 🛷

A winter night in truecolor pixel art: the moon, the stars, the mountains, the falling snow, and a village with one house per router on the way. Santa's sleigh and Rudolph (his nose blinks) fly from roof to roof, with a trail of gold sparkles:

- **the longer the latency, the longer the flight**: a big jump in the round-trip time spreads the houses apart, and when it's a really big one (30 ms more, or 250 ms to Australia), there's **an ocean** between them;
- **a router that doesn't answer is a snowstorm**: a dark house, nobody home, a cloud of swirling snow, and the sleigh flies through it half-hidden (`* * *`);
- each roof gets its number, its name (reverse DNS) or IP, and its time; the windows light up once Santa has been there;
- **the destination** is a bigger house, with a Christmas tree in the garden: the gift drops down the chimney, the sparkles fly out, *🎁 Livré ! 15 toits · 276.3 ms · 4 tempête(s)*;
- a destination that never answers (a firewall, a grumpy elf): the sleigh flies into the blizzard, *🌨 Perdu dans le blizzard.*

At the bottom, the same thing as text, like the real `traceroute`.

It's a real traceroute, without root and without the `traceroute` command ([`trace.go`](trace.go)): probes with a growing TTL, and the routers' ICMP answers read from the socket's error queue (`IP_RECVERR`, like `tracepath`). The probes are pings, through unprivileged ICMP sockets (allowed by `net.ipv4.ping_group_range`, the Debian default), because firewalls let them through more often than UDP, which is the fallback. Three probes per roof, sent in waves so that no router gets them all at once. IPv4 only.

`pole-nord` takes the sleigh to the North Pole: `box.maison`, `rudolph.reindeer.np`, `traineau-core.lapland.fi`… down to `cheminee.pere-noel.np`. It's also what `-mock` flies, whatever the address, offline.

## Usage

```sh
go run .                       # where to? (an address, or Tab through the ideas)
go run . wikipedia.org         # straight to it
go run . pole-nord             # the North Pole
go run . anu.edu.au            # Australia: an ocean
go run . 1.1.1.1 | cat         # piped: plain traceroute output
```

Options: `-m 30` the most roofs, `-q 3` probes per roof, `-mock` the North Pole route offline.

Keys: `n` another address, `r` again, `+`/`-` speed, `q` quit. Best in a terminal of about 120×36.

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-22/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-22`, waits until it is ready (a minute or two), and prints the `ssh` command. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

[`userdata.sh`](userdata.sh) sets up the anonymous `traineau` account, fireworks style: empty password, the sleigh as its only command, no forwarding, a CPU/RAM slice, and sessions of 5 minutes. It also makes sure unprivileged pings are allowed.
