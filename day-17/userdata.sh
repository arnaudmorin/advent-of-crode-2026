#!/bin/bash
# cloud-init user-data: cadeau for EVERYBODY who connects to this server: a gift in every folder.
# Made for Debian 13 (Ubuntu should work too). From the root of the repository:
#   openstack server create --image "Debian 13" --flavor d2-2 --network Ext-Net --user-data day-17/userdata.sh --wait cadeau
#   ssh cadeau@<its ip>   (an anonymous demo account)
#   ssh santa@<its ip>    (a real account, password santacrode: ls, then cat the gift)
# The ways out: touch ~/.nocadeau (one user), touch /etc/cadeau.off (everybody).
# scp, sftp, rsync and ansible (no terminal) never get gifts.
set -euxo pipefail

BIN=/usr/local/bin/cadeau

URL=https://www.arnaudmorin.fr/d

# the prebuilt binary (linux/amd64), no compiler needed on the server
export DEBIAN_FRONTEND=noninteractive
fetch() { # fetch day-XX /usr/local/bin/name
  curl -fsSL --retry 10 --retry-all-errors -o "$2.new" "$URL/$1" && chmod 0755 "$2.new" && mv -f "$2.new" "$2"
}
command -v curl >/dev/null || { apt-get update -q && apt-get install -y -q curl; }
fetch day-17 "$BIN"
"$BIN" -h 2>/dev/null || true # it runs; if the download had failed, set -e stopped us before touching sshd
grep -qx "$BIN" /etc/shells || echo "$BIN" >> /etc/shells

# the anonymous demo account, fireworks style: it only replays a fixed script
id cadeau >/dev/null 2>&1 || useradd --create-home --shell "$BIN" --comment "un cadeau" cadeau
passwd -d cadeau
touch /home/cadeau/.hushlogin
chown -R root:root /home/cadeau
chmod 0755 /home/cadeau
grep -Eq '^auth.*pam_unix\.so.*nullok' /etc/pam.d/common-auth \
  || sed -i -E '/^auth.*pam_unix\.so/ s/$/ nullok/' /etc/pam.d/common-auth
uid=$(id -u cadeau)
mkdir -p "/etc/systemd/system/user-$uid.slice.d"
printf '[Slice]\nCPUQuota=100%%\nMemoryMax=512M\nTasksMax=512\n' > "/etc/systemd/system/user-$uid.slice.d/cadeau.conf"
systemctl daemon-reload

# a real account to try it, no ssh key needed: ssh santa@ip, password santacrode
id santa >/dev/null 2>&1 || useradd --create-home --shell /bin/bash --comment "Santa Crode" santa
echo 'santa:santacrode' | chpasswd

# first match wins: the demo account first, then everybody else (but root, to debug)
cat > /etc/ssh/sshd_config.d/00-cadeau.conf <<EOC
PrintLastLog no

Match User santa
    PasswordAuthentication yes
    PubkeyAuthentication yes

Match User cadeau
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
  🎁  Advent of Crode · day 17 · cadeau
  ─────────────────────────────────────────────────────────────

  On this server, every folder hides a gift. Go and find them:

    cd /etc && ls          a 🎁 cadeau.txt appears
    cat cadeau.txt         open it (less, more, vim work too)
    cat cad<Tab>           completion knows about the gifts

  A different sentence in every folder. No more gifts: touch ~/.nocadeau
EOM

mkdir -p /run/sshd
if ! { sshd -t && sshd -T -C "user=cadeau,host=localhost,addr=127.0.0.1" >/dev/null && sshd -T -C "user=santa,host=localhost,addr=127.0.0.1" | grep -i "^passwordauthentication yes" >/dev/null; }; then
  rm -f /etc/ssh/sshd_config.d/00-cadeau.conf
  echo "sshd rejected the cadeau config, no gifts" >&2
  exit 1
fi
systemctl try-reload-or-restart ssh
