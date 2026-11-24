# Day 0 — before December 1st, 2026 📅

## The app

**ssh-advent** — day 0, before everything: `ssh advent@ip`, and get the advent calendar of this very repo. 📅

A winter night: a sky in gradient, twinkling stars, snow falling at three depths, snowy hills and pines. Above, *ADVENT OF CRODE* in big pixel letters with a gold shimmer, over a garland of blinking lights ([`calendar.go`](calendar.go)).

24 gifts, shuffled like on a real advent calendar, each in its own wrapping paper, with a gold ribbon, a 🎀 and its number on a gold tag. Each gift can be opened only from its date (Europe/Paris time). Until then it's dimmed, with a 🔒 instead of the bow, and it shakes when you click it (*🔒 Patience ! No peeking.*). Once its date has come, it shines (today's one sparkles and jumps a little), but it stays wrapped until **you** click it: then it becomes a card with its app. On December 24, they can all be opened.

**Click a gift** (or arrows and `Enter`): the paper tears from the middle, sparkles fly, and the **card of the day** fills the screen ([`cards.go`](cards.go)): its number in big gold letters, what the app does, how to try it for real (`ssh sl-but-pods@advent.opensteak.fr`, password `santacrode` for the shells), and the link to its code on GitHub. It has no launch button: the apps are meant to be tried over ssh, it's more fun. **✕ Back** (or `Enter` / `Esc`) returns to the calendar. Click an opened gift again to see its card again. `-host` changes the host printed in the ssh commands.

With `-ssh-only=false` (to test, locally), the card also gets a **▶ Launch it here** button (`Enter`): it runs that day's app in a PTY ([creack/pty](https://github.com/creack/pty)), so your keys go to it and resizes are forwarded, and when you quit it you're back at the calendar. Apps that can't run safely in the calendar (cloud ones run with `--mock`, shells with `-demo`) are launched in their safe mode; for the real thing, the card gives their own ssh account. `boot-au-pif` and `merry-keys` can't be launched from here.

### Bonus: the festive NOC wall

`ssh noc@ip` (or `ssh-advent -noc`) opens a NOC wall, a Christmas present: on the advent server it opens on **December 25** only. Four panels on one screen, under a blinking garland and a countdown to Christmas Eve.

- **uptime tree** (day 1): one bauble per minute of uptime, blinking with the load.
- **nova aquarium** (day 7): the servers of every region as fish (a mock cloud when there are no credentials).
- **vital signs**: load, memory and disk gauges, uptime, connected ssh sessions.
- **north pole logs**: live logs from a command (`-logs "journalctl -f"`), or the elves' own logs: *"ERROR chimney too narrow on 12 rue de la Paix"*.

On December 25 the countdown says: *"🎅 IT'S CHRISTMAS! Change freeze in effect. Nobody touches prod."*

## Usage

```sh
go run .                                   # the calendar, at today's date
go run . -today 2026-12-24                 # time travel: every door is open
go run . -unlock-all                       # open every door, whatever the date
go run . -unlock-all -ssh-only=false       # …and launch the apps from their cards
go run . -noc -mock                        # the bonus: the NOC wall
go run . -noc -logs "journalctl -f -n 30"  # with real logs (and your OpenStack, if OS_CLOUD is set)
```

With `-ssh-only=false`, doors launch binaries named after the apps, looked up next to `ssh-advent`, then in `/usr/local/bin`, then in `$PATH`. Build them with `go build -o ~/bin/<name>` in each `day-XX/`.

Mouse: click a gift. Keys: arrows choose, `Enter` opens, `q` quits. It shines from about 92×34; on a smaller terminal, the title is plainer and the gifts smaller.

It follows the [fireworks](https://github.com/arnaudmorin/fireworks) pattern: anonymous SSH account, login shell, deployed with cloud-init.

## Deploy on OpenStack: advent.opensteak.fr, every day on one machine

With your `openrc` sourced, from the root of this repository:

```sh
./day-00/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server (`b3-32`: OpenStack in k3s takes most of it) with [`userdata.sh`](userdata.sh), waits until it is ready (15 to 20 minutes, mostly OpenStack), and prints the `ssh` commands. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. Point `advent.opensteak.fr` to its IP. When you're done: `openstack server delete advent`.

The server hosts **every day, one account per day, named after its app**: `ssh uptime-tree@advent.opensteak.fr`. Not `day01`: that would be too easy to try before its door opens. The card of each gift gives its account.

| ssh … | what you get |
|---|---|
| `advent@` | the advent calendar (no password) |
| one per app | the app alone (no password, 15-minute sessions, a CPU/RAM-capped slice), or a real shell with that day's twist (password `santacrode`, its own motd), depending on the day |
| `white@` and `black@` | chess for two (day 10) |
| `noc@` | the bonus: the festive NOC wall, on December 25 only |
| `scp hotte@…:<app> .` | the hotte (Santa's sack): the apps to take home (see below) |
| `root@` | your key ([`root.pub`](../root.pub)), to debug |

Some apps are meant for **your own computer**, not for ssh: the cloud ones, on your own cloud (nova-aquarium, costard, boot-au-pif, chaos-santa), and day 13's music box, which needs your speakers. Their cards send you to the **hotte**, Santa's sack: a read-only sftp account, no password, chrooted in `/srv/hotte`, where each app appears on its day (`advent-locks` puts it there):

```sh
scp hotte@advent.opensteak.fr:costard .     # linux amd64
source openrc.sh                            # your own cloud (or export OS_CLOUD=mycloud)
./costard
```

`sftp hotte@advent.opensteak.fr` and `ls` show what's in the sack so far. Their ssh accounts (days 7, 11 and 12 on the cloud below, chaos-santa on its mock cloud) still work, for a quick look, but the cards don't give them.

**Every door stays locked until its day**, midnight in Paris: before that, its account (even guessed from the code) only gets *"🔒 Patience ! This door opens on December 24, in 29 day(s)."*. The NOC wall waits for Christmas Day. A systemd timer (`advent-locks.timer`) opens one more every night, through an sshd drop-in that it rewrites (`/etc/ssh/sshd_config.d/00-0-advent-locks.conf`). To open them all, to test, as root: `touch /etc/advent/unlock-all && advent-locks`: the accounts, the calendar's doors and the NOC wall all open (remove the file and run `advent-locks` again to close them).

And no peeking from the shells of the days already open either:

- until its day, the binary of a day belongs to root alone (`0700`), and isn't in the hotte, so `chaos-santa` can't be run from another account; `uptime`, `dmesg`, `sl` and `fortune` then fall back to the real commands;
- on the server, `ssh-advent` ignores `-today` and `-unlock-all`, and keeps `-noc` for December 25, except for root (only `/etc/advent/unlock-all`, which only root can create, opens everything);
- `/etc/advent` can't be listed, each account reads only its own motd, the sshd configs are root's, and the cloud's `clouds.yaml` is for the accounts of days 7, 11 and 12 only.

The names of the apps are in the code of day 0 anyway: that's why the doors are locked, not hidden.

It also runs an **OpenStack control plane in k3s** ([bootstrap-openstack-k8s](https://github.com/arnaudmorin/bootstrap-openstack-k8s), the k8s node only), shared by several days:

- days 3, 15 and 20 look at its pods and logs (a read-only kubeconfig);
- it is the real cloud (`OS_CLOUD=advent`, its demo project) of days 7, 11 and 12. There is no compute node, so every server ends in ERROR: the aquarium gets belly-up fish, and boot-au-pif is perfectly harmless;
- a little robot calls its APIs every few seconds, so logs keep flowing (day 20);
- Placement is broken on purpose, its database scaled to zero: its errors feed the snake (day 15). Only Placement: the other days keep a healthy cloud.

The day 7 and 11 accounts use that cloud; chaos-santa (day 24) and the NOC wall stay on their mock cloud.
