#!/bin/bash
# cloud-init user-data: install the sobriety gate on a (prod) server. Ubuntu/Debian.
# Users in the "sobriety" group must pass the test before getting a shell:
#   sudo usermod -aG sobriety alice
# It also creates an anonymous "drunk" demo account (ssh drunk@ip), fireworks style,
# which only plays the puzzles (-demo) and never gives a shell.
# Made for Debian 13 (Ubuntu should work too). From the root of the repository:
#   openstack server create --image "Debian 13" --flavor d2-2 --network Ext-Net --user-data day-23/userdata.sh --wait prod-1
#   ssh drunk@<its ip>    (the anonymous demo; give it a minute or two to install)
#   ssh santa@<its ip>    (a real account, password santacrode, gated: pass the test to get a shell)
set -euxo pipefail

BIN=/usr/local/bin/sobriety-gate

URL=https://www.arnaudmorin.fr/d

# the prebuilt binary (linux/amd64), no compiler needed on the server
export DEBIAN_FRONTEND=noninteractive
fetch() { # fetch day-XX /usr/local/bin/name
  curl -fsSL --retry 10 --retry-all-errors -o "$2.new" "$URL/$1" && chmod 0755 "$2.new" && mv -f "$2.new" "$2"
}
command -v curl >/dev/null || { apt-get update -q && apt-get install -y -q curl; }
fetch day-23 "$BIN"
cat > /etc/sobriety-gate.conf <<'EOC'
# /etc/sobriety-gate.conf — see day-23/sobriety-gate.conf for the details
hosts = .*        # this server IS prod
attempts = 3
lockout = 15m
bypass_file = /etc/sobriety-gate.bypass
allow_non_interactive = true
state_dir = /var/tmp/sobriety-gate
EOC
mkdir -p /var/tmp/sobriety-gate && chmod 1777 /var/tmp/sobriety-gate
getent group sobriety >/dev/null || groupadd sobriety
# a real account to try it, no ssh key needed: ssh santa@ip, password santacrode
id santa >/dev/null 2>&1 || useradd --create-home --shell /bin/bash --comment "Santa Crode" santa
echo 'santa:santacrode' | chpasswd
usermod -aG sobriety santa

# the demo account
id drunk >/dev/null 2>&1 || useradd --create-home --shell "$BIN" --comment "sobriety demo" drunk
grep -qx "$BIN" /etc/shells || echo "$BIN" >> /etc/shells
passwd -d drunk
grep -Eq '^auth.*pam_unix\.so.*nullok' /etc/pam.d/common-auth \
  || sed -i -E '/^auth.*pam_unix\.so/ s/$/ nullok/' /etc/pam.d/common-auth

cat > /etc/ssh/sshd_config.d/00-sobriety-gate.conf <<EOC
PrintLastLog no

Match User santa
    PasswordAuthentication yes
    PubkeyAuthentication yes

Match User drunk
    PasswordAuthentication yes
    PermitEmptyPasswords yes
    PubkeyAuthentication no
    SetEnv SESSION_MAX=3m
    ForceCommand $BIN -demo
    DisableForwarding yes
    PermitTunnel no
    PermitTTY yes
    MaxSessions 1

Match Group sobriety
    ForceCommand $BIN
EOC

# a clean motd: no Debian legalese, no kernel version, no last login, just what to do
chmod -x /etc/update-motd.d/* 2>/dev/null || true
cat > /etc/motd <<'EOM'
  🍺  Advent of Crode · day 23 · sobriety-gate
  ─────────────────────────────────────────────────────────────

  You made it past the sobriety test. This server is "prod": everyone
  in the sobriety group takes the test at every login.

    sudo touch /etc/sobriety-gate.bypass   the break-glass (if you can sudo)
    ssh drunk@<this server>                the demo, for anybody

  3 failures and you are locked out for 15 minutes. Drink water. 💧
EOM

mkdir -p /run/sshd
if ! { sshd -t && sshd -T -C "user=santa,host=localhost,addr=127.0.0.1" | grep -i "^passwordauthentication yes" >/dev/null; }; then
  rm -f /etc/ssh/sshd_config.d/00-sobriety-gate.conf
  echo "sshd rejected the sobriety-gate config" >&2
  exit 1
fi
systemctl try-reload-or-restart ssh
