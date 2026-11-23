# Day 17 — December 17, 2026

## The app

**cadeau** — every folder hides a gift. 🎁

Every folder hides a gift, always called `cadeau.txt`, and `ls` shows it:

```
santa@prod-1:/etc$ ls
adduser.conf  hostname  hosts  passwd  ssh  …
🎁  cadeau.txt ✦
santa@prod-1:/etc$ cat cadeau.txt
« Noël, c'est l'art de transformer les petits riens en grands bonheurs. »

                                        — le Père Noël 🎅
```

The file doesn't exist. But `cat`, `less`, `more`, `vim`, `view`, `nano`, `head`, `tail` and `bat` all open it anyway, and inside there's one of 30 French Christmas sentences ([`phrases.txt`](phrases.txt)), a different one in each folder. `cat /etc/cadeau.txt` opens the gift of another folder, and `cat 🎁` works too.

How it works:

- Your bash runs in a PTY ([creack/pty](https://github.com/creack/pty)) with a few wrappers sourced on top of your usual `/etc/profile` and `~/.bashrc` ([`gifts.bash`](gifts.bash)).
- `Tab` completes the gifts too: `cat cad<Tab>` gives `cadeau.txt`, and `less /etc/cad<Tab>` gives `/etc/cadeau.txt`. Real files still complete as usual.
- `ls` adds the gift line, but only when it writes to a terminal: `ls | wc -l` is never fooled. `ls -l` gets a fake long line, owned by `père-noël:pôle-nord`.
- The viewers get the sentence through a temporary file, removed when you leave. A real file named `cadeau.txt` always wins.
- The screen goes through a virtual terminal ([vt10x](https://github.com/hinshun/vt10x)) that wraps every gift in a slowly turning red and gold ribbon, with a twinkling ✦.

## Usage

```sh
go run .                     # your bash, with gifts
go run . -demo               # a lutin visits a few folders and opens the gifts (safe for ssh)
```

`exit` to come back.

## Deploy on OpenStack: gifts for everybody

[`userdata.sh`](userdata.sh) installs cadeau as an sshd `ForceCommand` for **everybody** who connects to the server:

- Interactive sessions get gifts, and `ssh -t host 'cat cadeau.txt'` works too.
- Anything without a terminal is passed through untouched: `scp`, `sftp`, `rsync`, ansible.
- The ways out: `touch ~/.nocadeau` for one user, `touch /etc/cadeau.off` for everybody.
- It also creates an anonymous `cadeau` account that only plays the demo, fireworks style.

With your `openrc` sourced, from the root of this repository:

```sh
./day-17/boot.sh
```

[`boot.sh`](boot.sh) boots a Debian 13 server with [`userdata.sh`](userdata.sh), which downloads the prebuilt app from `https://www.arnaudmorin.fr/d/day-17`, waits until it is ready (a minute or two), and prints the `ssh` command(s) to use. `NAME`, `IMAGE`, `FLAVOR` and `NETWORK` can be overridden from the environment. When you're done: `openstack server delete <name>`.

To try it with a real shell, no ssh key needed, log in as `santa` with the password **`santacrode`** (`boot.sh` prints the command).

Then `cd` around, `ls`, and open your gifts.
