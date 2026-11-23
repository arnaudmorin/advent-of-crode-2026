# Day 3 — December 3, 2026

## The app

**sl-but-pods** — you typed `kubeclt`, so a train of pods now crosses your screen. 🚂

A tribute to the classic `sl` (Steam Locomotive) joke, for Kubernetes people. The *K8S EXPRESS* pulls one wagon per pod. Real pods come from `kubectl get pods -A` if it answers within 2 seconds, otherwise fake ones (`legacy-php-1999` in `CrashLoopBackOff`). The status colors are green (Running), yellow (Pending) or red (everything else).

Like `sl`, `Ctrl-C` doesn't work. Well, it does after 5 tries. We're not monsters.

## Usage

```sh
go build -o sl-but-pods .
./sl-but-pods -install >> ~/.bashrc   # aliases kubeclt, kubetcl, kubctl, kuebctl… to the train
kubeclt get pods                      # 🚂
```

On the server, it's also installed as `sl` (in `/usr/local/bin`): the train, on purpose. If the real `sl` is installed, any argument or a pipe goes to it.

## Deploy on OpenStack

With your `openrc` sourced, from the root of this repository:

```sh
./day-03/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-03`, waits until it is ready, and prints the `ssh` command. Log in as `santa`, password **`santacrode`** (no ssh key needed): a clean motd tells you what to type. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

It boots a bigger server (`b3-32`): besides the app, it installs [k3s](https://k3s.io) and the OpenStack control plane of [bootstrap-openstack-k8s](https://github.com/arnaudmorin/bootstrap-openstack-k8s) (keystone, glance, placement, neutron, nova, skyline, with mysql, rabbit, redis and garage), on that single node: no compute or network node. That takes 15 to 20 minutes. `santa` gets a read-only access to the cluster (the `view` role), so `kubectl get pods` and `kubectl logs` work, but nothing can be broken… more than it already is. Every kubectl typo (`kubeclt`, `kubetcl`…) is an alias to the train, with the real OpenStack pods as wagons.
