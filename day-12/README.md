# Day 12 — December 12, 2026

## The app

**boot-au-pif** — boots an OpenStack server *au pif* (at random). 🎲

Slot-machine reels spin and lock, one after the other:

```
╔═══════════════════════════════════════════════════╗
║● RÉGION     │ GRA11                              ○║
║○ FLAVOR     │ b3-16 (4 vCPU, 16 Go)              ●║
║● IMAGE      │ Ubuntu 24.04                       ○║
║○ NOM        │ croissant-mal-reveille-6           ●║
╚═══════════════════════════════════════════════════╝
```

- **Region**: a random one, discovered from the Keystone catalog like [`ola`](https://github.com/arnaudmorin/openstack-list-all-regions). A region that doesn't answer is skipped, au pif aussi.
- **Flavor**, **image**: random, in that region.
- **Name**: from a silly French generator (`raclette-enervee-42`, `serveur-du-dimanche-7`…).
- **Network**: `Ext-Net`/`public` if present, or `--network`.

Safety net:

- **Dry run by default.** Nothing is created without `--go`, and even then it asks for confirmation (`-y` to skip).
- `--max-vcpus 8` (the default) avoids drawing a 128-vCPU monster.
- Every server gets the `au-pif=true` metadata. With `--ttl 1h`, it also gets an expiry date, and `--reap` deletes the expired ones in every region.

## Usage

```sh
source openrc.sh
go run .                                      # spin the reels, create nothing
go run . --go --ttl 2h                        # boot for real (add --key-name to inject a keypair)
go run . --reap                               # list au-pif servers, show what would be deleted
go run . --reap --go                          # delete the expired ones
go run . --reap --all --go                    # delete them all
go run . --mock                               # fake cloud
```
