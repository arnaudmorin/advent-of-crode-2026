# Day 24 — December 24, 2026 🎅

## The app

**chaos-santa** — a chaos monkey, with a beard. And he is **very** mad. 🎅💢

1. Like [`ola`](https://github.com/arnaudmorin/openstack-list-all-regions), Santa discovers every compute region from the catalog and checks his list (the servers of all regions) in parallel. Twice.
2. He picks a **random region**, then a **random naughty server** in it (only ACTIVE ones).
3. He reboots it: soft by default, or `--hard` for the angry version.

While he works, a big truecolor Santa fills the screen: frowning eyebrows, a throbbing vein, a face going from pink to furious red, steam out of his ears, a shaking fist and a beard trembling with rage. He yells in French (*« TU N'AS PAS ÉTÉ SAGE, WEB-1 ! #@!% »*, *« PAS DE CADEAU POUR DB-2 ! »*), and the whole screen shakes and flashes red when the reboot hits.

Safety net:

- **Dry run by default**: Santa only yells. `--go` to reboot for real, and he still asks `[y/N]` (`-y` to skip).
- `--only-tag naughty`: only servers with that metadata key (`openstack server set --property naughty=true web-1`).
- `--exclude-region` and `--exclude-name`: regexes of regions and servers to spare.
- `r` picks another victim.

## Usage

```sh
source openrc.sh
go run .                                       # who would be rebooted?
go run . --go --only-tag naughty               # reboot one naughty server
go run . --go --hard --exclude-name '^prod-'   # spare the prod, hard reboot the rest
go run . --mock                                # fake cloud
```
