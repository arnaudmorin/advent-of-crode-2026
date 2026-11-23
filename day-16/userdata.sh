#!/bin/bash
# cloud-init user-data: hohoho for EVERYBODY who connects to this server.
# Made for Debian 13 (Ubuntu should work too). From the root of the repository:
#   openstack server create --image "Debian 13" --flavor d2-2 --network Ext-Net --user-data day-16/userdata.sh --wait hohoho
#   ssh hohoho@<its ip>   (an anonymous demo account)
#   ssh santa@<its ip>    (a real account, password santacrode: decorated, like everybody)
# The ways out: Ctrl-] (this session), touch ~/.nohohoho (one user), touch /etc/hohoho.off (everybody).
# scp, sftp, rsync and ansible (no terminal) are never decorated.
set -euxo pipefail

BIN=/usr/local/bin/hohoho

URL=https://www.arnaudmorin.fr/d

# the prebuilt binary (linux/amd64), no compiler needed on the server
export DEBIAN_FRONTEND=noninteractive
fetch() { # fetch day-XX /usr/local/bin/name
  curl -fsSL --retry 10 --retry-all-errors -o "$2.new" "$URL/$1" && chmod 0755 "$2.new" && mv -f "$2.new" "$2"
}
command -v curl >/dev/null || { apt-get update -q && apt-get install -y -q curl; }
fetch day-16 "$BIN"
"$BIN" -h 2>/dev/null || true # it runs; if the download had failed, set -e stopped us before touching sshd
grep -qx "$BIN" /etc/shells || echo "$BIN" >> /etc/shells

# the anonymous demo account, fireworks style: it only replays a fixed script
id hohoho >/dev/null 2>&1 || useradd --create-home --shell "$BIN" --comment "ho ho ho" hohoho
passwd -d hohoho
touch /home/hohoho/.hushlogin
chown -R root:root /home/hohoho
chmod 0755 /home/hohoho
grep -Eq '^auth.*pam_unix\.so.*nullok' /etc/pam.d/common-auth \
  || sed -i -E '/^auth.*pam_unix\.so/ s/$/ nullok/' /etc/pam.d/common-auth
uid=$(id -u hohoho)
mkdir -p "/etc/systemd/system/user-$uid.slice.d"
printf '[Slice]\nCPUQuota=100%%\nMemoryMax=512M\nTasksMax=512\n' > "/etc/systemd/system/user-$uid.slice.d/hohoho.conf"
systemctl daemon-reload

# a real account to try it, no ssh key needed: ssh santa@ip, password santacrode
id santa >/dev/null 2>&1 || useradd --create-home --shell /bin/bash --comment "Santa Crode" santa
echo 'santa:santacrode' | chpasswd

# first match wins: the demo account first, then everybody else (but root, to debug)
cat > /etc/ssh/sshd_config.d/00-hohoho.conf <<EOC
PrintLastLog no

Match User santa
    PasswordAuthentication yes
    PubkeyAuthentication yes

Match User hohoho
    PasswordAuthentication yes
    PermitEmptyPasswords yes
    PubkeyAuthentication no
    SetEnv SESSION_MAX=3m
    ForceCommand $BIN -demo
    DisableForwarding yes
    PermitTunnel no
    PermitUserRC no
    PermitTTY yes
    MaxSessions 1
    ClientAliveInterval 30
    ClientAliveCountMax 3

Match User *,!root
    ForceCommand $BIN
EOC

# a clean motd: no Debian legalese, no kernel version, no last login, just what to do.
# The decorated shell runs full screen, so the motd is shown from inside it, at login.
chmod -x /etc/update-motd.d/* 2>/dev/null || true
: > /etc/motd
echo '[ -t 1 ] && [ -n "${HOHOHO_ACTIVE:-}${CADEAU_ACTIVE:-}" ] && cat /etc/advent-motd' > /etc/profile.d/zz-advent-motd.sh
cat > /etc/advent-motd <<'EOM'
  🎄  Advent of Crode · day 16 · hohoho
  ─────────────────────────────────────────────────────────────

  On this server, every "o" of your terminal is une boule de Noël.
  Try it everywhere:

    ls -l /        htop        vim /etc/hostname        cat /etc/os-release

  Ctrl-] takes the decorations down (or puts them back).
  For good: touch ~/.nohohoho, then log in again.
EOM

mkdir -p /run/sshd
if ! { sshd -t && sshd -T -C "user=hohoho,host=localhost,addr=127.0.0.1" >/dev/null && sshd -T -C "user=santa,host=localhost,addr=127.0.0.1" | grep -i "^passwordauthentication yes" >/dev/null; }; then
  rm -f /etc/ssh/sshd_config.d/00-hohoho.conf
  echo "sshd rejected the hohoho config, nothing decorated" >&2
  exit 1
fi
systemctl try-reload-or-restart ssh
