# 🎄 Advent of Crode 2026 — Terminal Apps Advent Calendar

An advent calendar of terminal applications: one app per day, from **December 1st to December 24th, 2026**.

## Why "Advent of Crode"?

It's a wink to [Advent of Code](https://adventofcode.com/) — but *crode*, because it's **crade**: French for *dirty*, *grubby*, *quick and filthy*. 🧽

No elegant puzzle solutions here: just small, fun apps hacked together in a day. Clean code is optional; having fun is mandatory.

## The challenge

- Every day, build a **terminal-based application** (CLI, TUI, script… anything that runs in a terminal).
- It can be **useful** or completely **useless** — fun counts as much as utility.
- Keep it small: one day, one app.

## Layout

Each day lives in its own folder:

```
day-00/   → the calendar itself, to open the doors
day-01/   → December 1st
day-02/   → December 2nd
...
day-24/   → December 24th 🎅
```

Each folder contains its app's source code and a `README.md` describing what it does and how to run it if it's not so crade.

## Running the apps

Each day is its own Go module, mostly pure standard library and Linux only.

```sh
cd day-01 && go run .
```

`./build.sh` builds every day as a static linux/amd64 binary into `dist/day-XX`. That's what the `userdata.sh` scripts download from `https://www.arnaudmorin.fr/d/day-XX`.

Every `boot.sh` also gives [`root.pub`](root.pub) to root, as the very first thing the server does: `ssh root@<ip>` always works, to debug.

## Calendar

| Day | App | Description |
|----:|-----|-------------|
| [0](day-00/) | ssh-advent | The advent calendar: click a gift, its card tells the day and how to try it. And one machine serving every day, `ssh <app>@advent.opensteak.fr`. `ssh advent@ip` |
| [1](day-01/) | uptime-tree | ASCII Christmas tree: one bauble per minute of uptime, lights blink with the load average. `ssh santa@ip` |
| [2](day-02/) | dmesg-karaoke | Sing along with your kernel: `dmesg`/`journalctl` lines karaoke-style with a bouncing ball. `ssh santa@ip` |
| [3](day-03/) | sl-but-pods | Typo `kubectl` and a train of pods crosses your screen. `ssh santa@ip` |
| [4](day-04/) | fortune-ops | French on-call fortunes told by a grumpy SRE penguin. `ssh santa@ip` |
| [5](day-05/) | rm-rf-roulette | Russian roulette with `rm -rf` in a throwaway fake prod. `ssh santa@ip` |
| [6](day-06/) | ping-pong | Pong where the ball speed is the real ICMP RTT to a host. `ssh santa@ip` |
| [7](day-07/) | nova-aquarium | Your OpenStack servers from every region swim as fish. |
| [8](day-08/) | snowfall | `ssh snow@ip`: snow piling up, shared by every connected session. |
| [9](day-09/) | llehs | A mirrored shell: everything reads right to left. `ssh santa@ip` |
| [10](day-10/) | ssh-chess | Chess over ssh, for two, with the mouse. `ssh white@ip` and `ssh black@ip` |
| [11](day-11/) | costard | OpenStack in a suit, served by a very formal maître d'hôtel. |
| [12](day-12/) | boot-au-pif | Boots a random server: random region, flavor, image and name. |
| [13](day-13/) | merry-keys | Every key you type plays the next note of *We Wish You a Merry Christmas*. |
| [14](day-14/) | medor | A small dog walks through your terminal and poops from time to time. `ssh santa@ip` |
| [15](day-15/) | log-snake | Snake that eats ERROR lines tailed live from your logs. `ssh santa@ip` |
| [16](day-16/) | hohoho | Every "o" of your terminal becomes une boule de Noël, for everybody on the server. `ssh santa@ip` |
| [17](day-17/) | cadeau | Every folder hides a gift: `ls` shows it, `cat` opens it. `ssh santa@ip` |
| [18](day-18/) | pocket-fireworks | `ssh sparks@ip`: fireworks, and your message in sparks for everyone connected. |
| [19](day-19/) | ssh-guestbook | `ssh guestbook@ip`: leave a message, watch them all in sparks. |
| [20](day-20/) | matrix-logs | Matrix digital-rain log viewer. `ssh santa@ip` |
| [21](day-21/) | roue-de-secours | An incident? Spin the bicycle wheel, it picks the solution. `ssh roue@ip` |
| [22](day-22/) | traineau-route | traceroute, by sleigh: hop by hop over the roofs of the routers, an ocean for a big jump in latency, a snowstorm for a router that doesn't answer. `ssh traineau@ip` |
| [23](day-23/) | sobriety-gate | SSH gate: solve a puzzle before reaching production. `ssh santa@ip` |
| [24](day-24/) | chaos-santa | A very mad Santa reboots a random server in a random region. |
