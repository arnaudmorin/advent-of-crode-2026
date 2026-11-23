# Day 15 — December 15, 2026

## The app

**log-snake** — Snake, where the food is your production errors. 🐍

Logs are followed live. Every `ERROR`/`CRITICAL`/`FATAL`/`panic`/`Exception` line drops a red `✖` on the field (+3 length), and every `WARN`/`timeout`/`retry` line drops a yellow `⚠` (+1). Eat them before they rot: an alert left unanswered for 30 seconds becomes an *ignored alert*.

The longer the snake, the worse your day: *Belle journée ☀* → *Journée chargée* → *Journée pourrie 💀* → *Démission imminente 🔥*.

The bottom panel shows the last lines you ate and the live logs. Hit a wall and it's an *INCIDENT NON RÉSOLU*.

## Usage

```sh
go run .                                   # fake logs (demo)
go run . -f /var/log/nginx/error.log       # follow a file, like tail -F (handles rotation)
go run . -cmd "journalctl -f"              # follow a command
go run . -cmd "kubectl logs -f deploy/api"
```

Keys: arrows (or `zqsd`/`wasd`) move, `r` restart, `q` quit.

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-15/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-15`, waits until it is ready, and prints the `ssh` command. Log in as `santa`, password **`santacrode`** (no ssh key needed): a clean motd tells you what to type. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

It boots a bigger server (`b3-32`): besides the app, it installs [k3s](https://k3s.io) and the OpenStack control plane of [bootstrap-openstack-k8s](https://github.com/arnaudmorin/bootstrap-openstack-k8s) (keystone, glance, placement, neutron, nova, skyline, with mysql, rabbit, redis and garage), on that single node: no compute or network node. That takes 15 to 20 minutes. `santa` gets a read-only access to the cluster (the `view` role), so `kubectl get pods` and `kubectl logs` work, but nothing can be broken… more than it already is. And then, RabbitMQ is "accidentally" scaled to zero, and a little robot calls the APIs every few seconds: nova and neutron keep logging errors for the snake to eat (`log-snake -cmd "stern . --since 1m -o raw"`).
