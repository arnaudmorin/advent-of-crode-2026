# Day 4 — December 4, 2026

## The app

**fortune-ops** — `fortune`, but for on-call people, and in French. 🇫🇷

A grumpy SRE penguin (*le manchot d'astreinte*) with his coffee tells you one of the 55 embedded postmortem truths:

```
 ________________________
< C'est le DNS.          >
 ------------------------
        \
         \    .--.
             |o_o |   ☕
             |:_/ |  /
            //   \ \
           (|     | )
          /'\_   _/'\
          \___)=(___/  le manchot d'astreinte
```

The fortunes live in [`fortunes.txt`](fortunes.txt), one per line, embedded at build time with `go:embed`. Add your own, and keep the non-breaking spaces before `?`, `:`, `%` and inside `« »`, French style.

## Usage

```sh
go run .                         # a random fortune and the penguin
go run . -q                      # just the fortune
go run . -a                      # all of them
go run . -f my-excuses.txt       # your own file
go run . "C'est encore le DNS"   # make the penguin say anything
```

Greet yourself at every login:

```sh
go build -o ~/bin/fortune-ops . && echo 'fortune-ops' >> ~/.bashrc
```

On the server, it's also installed as `fortune` (in `/usr/local/bin`): the penguin answers. If the real `fortune` is installed, it still answers when you pass it arguments or pipe it.

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-04/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-04`, waits until it is ready, and prints the `ssh` command. Log in as `santa`, password **`santacrode`** (no ssh key needed): a clean motd tells you what to type. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

The penguin greets `santa` with a fortune at every login.
