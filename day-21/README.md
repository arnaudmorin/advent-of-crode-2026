# Day 21 — December 21, 2026

## The app

**roue-de-secours** — the spare wheel: an incident? Spin the wheel, and let it choose the solution. 🚲

A bicycle wheel, in truecolor pixel art: the tire and its tread, the aluminium rim with its braking track, 36 crossed spokes like a real wheel, the hub and the valve. Between the spokes, six solutions, each with its color and a colored bead on its spokes, like on kids' bikes:

- **scale-out**
- **add more cpu**
- **download more ram**
- **call guillaume**
- **shutdown the whole rack**
- **close eyes and pray**

`space` throws the wheel. It freewheels (*tic tic tic*: the pointer jumps at every solution going by), slows down on its good bearings, and the pointer at the top picks the solution, with a comment, in French:

```
➜  CALL GUILLAUME
📞 Guillaume décroche : « C'est RabbitMQ. » Résolu.
```

## Usage

```sh
go run .
```

Keys: `space` spin, `q` quit. Best in a terminal of about 100×34.

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-21/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-21`, waits until it is ready (a minute or two), and prints the `ssh` command. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

[`userdata.sh`](userdata.sh) sets up the anonymous `roue` account, fireworks style: empty password, the wheel as its only command, no forwarding, a CPU/RAM slice, and sessions of 5 minutes.
