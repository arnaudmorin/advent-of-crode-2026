# Day 5 — December 5, 2026

## The app

**rm-rf-roulette** — Russian roulette, sysadmin edition. 🔫

A fake production server (nginx config, MySQL files, `wp-config.php`, `passwords.txt`, `backup-2019.tar.gz`…) is created in a throwaway temporary directory, and shown in a terminal window as `tree` prints it.

On the left, the revolver cylinder, seen from the front and drawn in truecolor half-block pixels: brushed steel, six chambers, flutes. It really spins, slows down and lands on a chamber. One bullet, six chambers:

- `Enter`: the hammer cocks, then falls. *CLICK*: you survive, the cylinder turns to the next chamber, and your heart beats faster (the bpm and the odds of the next pull are shown under the cylinder).
- *BANG!*: muzzle flash, smoke, the screen flashes red and shakes, the brass round shows up in its chamber, and `rm -rf --no-preserve-root /prod` gets typed in the terminal. The fake prod is **really** deleted, file by file: the tree entries get struck through while the `removed '…'` lines scroll by.
- Survive 5 clicks: *ALIVE*, confetti, and your Friday 17:00 deploy is approved.
- `s` spins the cylinder again (and the odds go back to 1 in 6).

It is completely safe: it only ever deletes the temporary directory it created itself, and removes it when you quit.

## Usage

```sh
go run .
```

Keys: `Enter`/`space` pull the trigger, `s` spin, `r` new game after a bang, `q` chicken out.

Best in a truecolor terminal of at least 100×30.

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-05/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-05`, waits until it is ready, and prints the `ssh` command. Log in as `santa`, password **`santacrode`** (no ssh key needed): a clean motd tells you what to type. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.
