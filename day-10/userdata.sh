#!/bin/bash
# cloud-init user-data: day 10, ssh-chess. Chess over ssh, for two.
# Made for Debian 13. With your openrc sourced, from the root of the repository:
#   ./day-10/boot.sh
#   ssh white@<its ip>   and, for your opponent:   ssh black@<its ip>   (no password)
set -euxo pipefail

URL=https://www.arnaudmorin.fr/d
BIN=/usr/local/bin/ssh-chess
export DEBIAN_FRONTEND=noninteractive
fetch() { # fetch day-XX /usr/local/bin/name: the prebuilt binary (linux/amd64)
  curl -fsSL --retry 10 --retry-all-errors -o "$2.new" "$URL/$1" && chmod 0755 "$2.new" && mv -f "$2.new" "$2"
}
command -v curl >/dev/null || { apt-get update -q && apt-get install -y -q curl; }
fetch day-10 "$BIN"
grep -qx "$BIN" /etc/shells || echo "$BIN" >> /etc/shells

# the game lives in /var/lib/ssh-chess: the two players are two users of the chess group
getent group chess >/dev/null || groupadd chess
install -d -m 2775 -o root -g chess /var/lib/ssh-chess

# two anonymous accounts, fireworks style: empty password, the game as the only command
for color in white black; do
  id "$color" >/dev/null 2>&1 || useradd --create-home --shell "$BIN" --groups chess --comment "chess, $color" "$color"
  passwd -d "$color"
  touch "/home/$color/.hushlogin"
  chown -R root:root "/home/$color"
  chmod 0755 "/home/$color"
done
grep -Eq '^auth.*pam_unix\.so.*nullok' /etc/pam.d/common-auth \
  || sed -i -E '/^auth.*pam_unix\.so/ s/$/ nullok/' /etc/pam.d/common-auth

cat > /etc/ssh/sshd_config.d/00-ssh-chess.conf <<EOC
PrintLastLog no

Match User white,black
    PasswordAuthentication yes
    PermitEmptyPasswords yes
    PubkeyAuthentication no
    ForceCommand $BIN
    DisableForwarding yes
    PermitTunnel no
    PermitUserRC no
    PermitTTY yes
    ClientAliveInterval 30
    ClientAliveCountMax 3
EOC

# a clean motd: no Debian legalese, no kernel version, no last login, just what to do
chmod -x /etc/update-motd.d/* 2>/dev/null || true
cat > /etc/motd <<'EOM'
  ♞  Advent of Crode · day 10 · ssh-chess
  ─────────────────────────────────────────────────────────────

  This server hosts a game of chess, for two, no password:

    ssh white@<this server>      you play white
    ssh black@<this server>      your opponent plays black

  Click a piece, then its square. Disconnect, reconnect: the game goes on.
  r (both players) starts a new game, q quits.
EOM

mkdir -p /run/sshd
if ! { sshd -t && sshd -T -C "user=white,host=localhost,addr=127.0.0.1" >/dev/null; }; then
  rm -f /etc/ssh/sshd_config.d/00-ssh-chess.conf
  echo "sshd rejected the ssh-chess config, the game is NOT served" >&2
  exit 1
fi
systemctl try-reload-or-restart ssh
