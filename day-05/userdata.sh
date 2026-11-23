#!/bin/bash
# cloud-init user-data: day 5, rm-rf-roulette. Russian roulette with rm -rf, on a fake prod.
# Made for Debian 13. With your openrc sourced, from the root of the repository:
#   ./day-05/boot.sh
#   ssh santa@<its ip>   (password: santacrode)
set -euxo pipefail

URL=https://www.arnaudmorin.fr/d
export DEBIAN_FRONTEND=noninteractive
fetch() { # fetch day-XX /usr/local/bin/name: the prebuilt binary (linux/amd64)
  curl -fsSL --retry 10 --retry-all-errors -o "$2.new" "$URL/$1" && chmod 0755 "$2.new" && mv -f "$2.new" "$2"
}
command -v curl >/dev/null || { apt-get update -q && apt-get install -y -q curl; }
fetch day-05 /usr/local/bin/rm-rf-roulette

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
  🔫  Advent of Crode · day 5 · rm-rf-roulette
  ─────────────────────────────────────────────────────────────

  Russian roulette with rm -rf. One bullet, six chambers, and a fake
  prod created in /tmp just for you. BANG, and it is really deleted.

    rm-rf-roulette

  Keys: Enter pull the trigger · s spin · r replay · q chicken out
  Safe: it only ever deletes the fake prod it created itself.
EOM
