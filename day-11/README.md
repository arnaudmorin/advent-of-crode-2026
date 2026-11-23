# Day 11 — December 11, 2026

## The app

**costard** — OpenStack in a suit. 🎩

An *elegant* OpenStack TUI ([bubbletea](https://github.com/charmbracelet/bubbletea) + [lipgloss](https://github.com/charmbracelet/lipgloss)), served like a fine restaurant by a maître d'hôtel who only speaks very formal French.

- **La Carte**: the flavors, as a menu with dotted leaders and indicative prices. They're grouped into *Les Entrées*, *Les Plats*, *Les Pièces du Boucher* and *Le Festin du Chef*, each *servi avec son disque de 50 Go*.
- **La Cave**: the Glance images, as a wine list. *Debian 12, millésime 2023 — robe stable, notes de .deb, longue garde.* Old images are *à boire rapidement… ou pas du tout*.
- **La Salle**: your servers from every region (one *salle* per region, discovered like [`ola`](https://github.com/arnaudmorin/openstack-list-all-regions)), each with its status said politely: *« La table web-1 est souffrante, Monsieur. »*
- **Commander**: choose a flavor, then an image, then a name, and get **l'addition** (vCPU, RAM, indicative price, *service non compris*). Paying the bill creates the server.

The look is a sober palette (ivory, charcoal, gold), centered layout, small-caps headers (`Lᴀ Cᴀʀᴛᴇ`) and slow fades between screens.

The house takes orders by default (always after showing you the bill). `--service=false` makes it look-only: the maître d' then apologises, the house takes no orders tonight.

## Usage

```sh
source openrc.sh
go run .                                   # take orders (--key to inject a keypair)
go run . --network my-private-net
go run . --mock                            # the restaurant is a mock-up
go run . --service=false                   # look, don't touch
```

Keys: `1`/`2`/`3` or `←`/`→` sections, `↑`/`↓` choose, `Enter` order, `r` next house (region), or refresh in *La Salle*. `Esc` goes back, `q` leaves (*« Au revoir, Monsieur. »*).
