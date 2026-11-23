# Day 23 — December 23, 2026

## The app

**sobriety-gate** — an SSH gate that keeps drunk people off production. 🍺🔐

Hooked as an sshd `ForceCommand`, it stands between you and your shell on prod servers. Before your shell (or your `ssh prod-1 'command'`) starts, you must solve a quick puzzle against the clock:

- **Mental arithmetic**: `17 × 4 − 9 = ?` in 12 seconds.
- **Backwards**: type *« je ne suis pas ivre »* backwards in 25 seconds.
- **Reflexes**: press space when the light turns green, not before, in under 700 ms.
- **Memory**: memorize 6 digits shown for 3 seconds, then type them.

Pass, and it `exec`s your login shell (or `$SSH_ORIGINAL_COMMAND`). Fail 3 times, and it **locks you out for 15 minutes** and reports to syslog (`auth.warning`): *"too many 🍺: alice failed the sobriety test 3 times on prod-1"*.

It's configured in [`/etc/sobriety-gate.conf`](sobriety-gate.conf):

- `hosts`: a hostname regex. The gate only applies to prod hosts; elsewhere it execs your shell right away.
- `bypass_file`: the **break-glass**. If `/etc/sobriety-gate.bypass` exists, everybody gets through (and it's logged).
- `allow_non_interactive`: `scp`, `rsync` and ansible have no TTY. Let them through, or refuse them.
- `attempts`, `lockout`, `state_dir`.

Crade disclaimers: the lockout lives in a file the user could delete if they already had a shell somewhere else. And root on the console is never gated. It's a joke that happens to work.

## Usage

```sh
go run . -demo                    # play the puzzles, never exec a shell
go run . -config ./sobriety-gate.conf
```

In sshd:

```
Match Group sobriety
    ForceCommand /usr/local/bin/sobriety-gate
```

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-23/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-23`, waits until it is ready (a minute or two), and prints the `ssh` command(s) to use. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

To try it with a real shell, no ssh key needed, log in as `santa` with the password **`santacrode`** (`boot.sh` prints the command).

You are in the `sobriety` group: pass the test to get your shell (3 failures and you are locked out for 15 minutes).

[`userdata.sh`](userdata.sh) downloads and installs the gate (prebuilt, from `https://www.arnaudmorin.fr/d/day-23`), gates every member of the `sobriety` group (`usermod -aG sobriety alice`), and creates an anonymous `drunk` account for a safe demo, fireworks style.
