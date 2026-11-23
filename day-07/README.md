# Day 7 — December 7, 2026

## The app

**nova-aquarium** — your OpenStack servers, from **every region**, swim in your terminal. 🐠

Region discovery comes from [`ola`](https://github.com/arnaudmorin/openstack-list-all-regions): every region with a public compute endpoint in the Keystone catalog is queried in parallel. More regions, more fish.

- Each region is a **depth layer** of the tank, and its fish share a color (their species).
- **Size = flavor**: `><>` for 1 vCPU, up to `><(((((((((((°>` for 32+ vCPU monsters.
- **ACTIVE** fish swim, **BUILD/REBOOT** fish are excited and flash, **SHUTOFF** fish sleep at the bottom (`z`), and **ERROR** fish float belly-up (`<x‿‿‿><`).
- A region that fails to answer becomes **murky waters**.
- New servers are born as baby fish (`°>`). Deleted servers get eaten by a **shark**. CHOMP!

The servers are refreshed every 30 seconds.

## Usage

```sh
source openrc.sh          # or export OS_CLOUD=mycloud
go run .
go run . -refresh 10s
go run . --mock           # no cloud? a fake one, where servers are born and die
```

Without `OS_CLOUD`/`OS_AUTH_URL`, it switches to the mock cloud automatically.

Keys: `n` toggle names, `r` refresh now, `q` quit.
