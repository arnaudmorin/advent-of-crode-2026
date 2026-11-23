#!/bin/bash
# cloud-init user-data: day 1, uptime-tree. A Christmas tree decorated with the uptime.
# Made for Debian 13. With your openrc sourced, from the root of the repository:
#   ./day-01/boot.sh
#   ssh santa@<its ip>   (password: santacrode)
set -euxo pipefail

URL=https://www.arnaudmorin.fr/d
export DEBIAN_FRONTEND=noninteractive
fetch() { # fetch day-XX /usr/local/bin/name: the prebuilt binary (linux/amd64)
  curl -fsSL --retry 10 --retry-all-errors -o "$2.new" "$URL/$1" && chmod 0755 "$2.new" && mv -f "$2.new" "$2"
}
command -v curl >/dev/null || { apt-get update -q && apt-get install -y -q curl; }
fetch day-01 /usr/local/bin/uptime-tree
# also as "uptime": /usr/local/bin comes first in the PATH, the real /usr/bin/uptime is untouched.
# Typed in a terminal without arguments, it's the show; anything else goes to the real uptime.
ln -sf uptime-tree /usr/local/bin/uptime

# a real account, no ssh key needed: ssh santa@ip, password santacrode
id santa >/dev/null 2>&1 || useradd --create-home --shell /bin/bash --comment "Santa Crode" santa
echo 'santa:santacrode' | chpasswd
cat > /etc/ssh/sshd_config.d/00-advent.conf <<'EOC'
PrintLastLog no

Match User santa
    PasswordAuthentication yes
    PubkeyAuthentication yes
EOC
mkdir -p /run/sshd
if ! { sshd -t && sshd -T -C "user=santa,host=localhost,addr=127.0.0.1" | grep -i "^passwordauthentication yes" >/dev/null; }; then
  rm -f /etc/ssh/sshd_config.d/00-advent.conf
  echo "sshd rejected the santa config" >&2
  exit 1
fi
systemctl try-reload-or-restart ssh

# a clean motd: no Debian legalese, no kernel version, no last login, just what to do
chmod -x /etc/update-motd.d/* 2>/dev/null || true
cat > /etc/motd <<'EOM'
  🎄  Advent of Crode · day 1 · uptime-tree
  ─────────────────────────────────────────────────────────────

  An ASCII Christmas tree that decorates itself with the uptime of this
  server: one bauble per minute. And it feels the heat of the CPUs.

    uptime                  the tree            (q to quit)
    uptime -p               the real uptime (any argument, or a pipe)

  This server has just booted: watch the tree fill, one bauble a minute.
  Then make it work, from another session, and watch: the wind rises,
  the snow turns to rain… and when every CPU is busy, the tree burns. 🔥

    for i in $(seq $(nproc)); do yes > /dev/null & done
    pkill yes               when you are done
EOM
