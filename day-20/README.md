# Day 20 — December 20, 2026

## The app

**matrix-logs** — your logs, as the Matrix digital rain. 🟩

Every log line falls as a column of glyphs. Normal lines are green, `WARN`/`timeout`/`retry` lines are amber, and `ERROR`/`FATAL`/`panic` lines are red. Half-width katakana noise fills the gaps and flickers. When an alert lands at the bottom, it **freezes**, horizontal and readable at last, in the alerts panel.

- `p` / `space`: pause the rain so you can read.
- `/`: regex filter. Lines that don't match dissolve into random glyphs. `Esc` clears it.
- `+` / `-`: change the speed. `c` clears the frozen alerts.

## Usage

```sh
go run .                                        # demo logs (agent Smith included)
go run . -f /var/log/syslog -f /var/log/auth.log
go run . -cmd "journalctl -f"
kubectl logs -f deploy/api | go run .           # stdin works, keys are read from /dev/tty
```

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-20/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-20`, waits until it is ready, and prints the `ssh` command. Log in as `santa`, password **`santacrode`** (no ssh key needed): a clean motd tells you what to type. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

It boots a bigger server (`b3-32`): besides the app, it installs [k3s](https://k3s.io) and the OpenStack control plane of [bootstrap-openstack-k8s](https://github.com/arnaudmorin/bootstrap-openstack-k8s) (keystone, glance, placement, neutron, nova, skyline, with mysql, rabbit, redis and garage), on that single node: no compute or network node. That takes 15 to 20 minutes. `santa` gets a read-only access to the cluster (the `view` role), so `kubectl get pods` and `kubectl logs` work, but nothing can be broken… more than it already is. A little robot calls the APIs every few seconds, so there are always logs falling (`matrix-logs -cmd "stern . --since 1m -o raw"`).
