#!/bin/bash
# cloud-init user-data: serve pocket-fireworks as the login shell of an anonymous SSH account.
# Shamelessly adapted from arnaudmorin/fireworks.
# Made for Debian 13 (Ubuntu should work too). From the root of the repository:
#   openstack server create --image "Debian 13" --flavor d2-2 --network Ext-Net --user-data day-18/userdata.sh --wait pocket-fireworks
#   ssh sparks@<its ip>   (give it a minute or two to install)
set -euxo pipefail

DAY=day-18
APP=pocket-fireworks
USER_NAME=sparks
BIN=/usr/local/bin/$APP

URL=https://www.arnaudmorin.fr/d
SESSION=2m # sessions of the anonymous account end after that

# the prebuilt binary (linux/amd64), no compiler needed on the server
export DEBIAN_FRONTEND=noninteractive
if ! command -v curl >/dev/null || ! command -v python3 >/dev/null; then
  apt-get update -q
  apt-get install -y -q curl python3
fi
fetch() { # fetch day-XX /usr/local/bin/name
  curl -fsSL --retry 10 --retry-all-errors -o "$2.new" "$URL/$1" && chmod 0755 "$2.new" && mv -f "$2.new" "$2"
}
fetch "$DAY" "$BIN"
grep -qx "$BIN" /etc/shells || echo "$BIN" >> /etc/shells

id "$USER_NAME" >/dev/null 2>&1 || useradd --create-home --shell "$BIN" --comment "$APP" "$USER_NAME"
passwd -d "$USER_NAME"
touch "/home/$USER_NAME/.hushlogin"
chown -R root:root "/home/$USER_NAME"
chmod 0755 "/home/$USER_NAME"

# sshd's "none" auth with an empty password goes through PAM, which needs nullok
grep -Eq '^auth.*pam_unix\.so.*nullok' /etc/pam.d/common-auth \
  || sed -i -E '/^auth.*pam_unix\.so/ s/$/ nullok/' /etc/pam.d/common-auth

uid=$(id -u "$USER_NAME")
mkdir -p "/etc/systemd/system/user-$uid.slice.d"
printf '[Slice]\nCPUQuota=200%%\nMemoryMax=1G\nTasksMax=2048\n' > "/etc/systemd/system/user-$uid.slice.d/$APP.conf"
systemctl daemon-reload

VALUE=$(curl -fsS --retry 5 --retry-all-errors http://169.254.169.254/openstack/latest/meta_data.json \
  | python3 -c 'import json, sys; print(json.load(sys.stdin).get("meta", {}).get("pocket_fireworks_message", ""))' \
  || true)
setenv="    SetEnv SESSION_MAX=$SESSION"
if [ -n "$VALUE" ]; then
  esc=$(printf '%s' "$VALUE" | tr '\r\n' '  ')
  esc=${esc//\\/\\\\}
  esc=${esc//\"/\\\"}
  setenv="    SetEnv SESSION_MAX=$SESSION \"POCKET_FIREWORKS_MESSAGE=$esc\""
fi

cat > /etc/ssh/sshd_config.d/00-$APP.conf <<EOF
PrintLastLog no

Match User $USER_NAME
$setenv
    PasswordAuthentication yes
    PermitEmptyPasswords yes
    PubkeyAuthentication no
    ForceCommand $BIN
    DisableForwarding yes
    PermitTunnel no
    PermitUserRC no
    PermitTTY yes
    MaxSessions 1
    ClientAliveInterval 30
    ClientAliveCountMax 3
EOF

# a clean motd: no Debian legalese, no kernel version, no last login, just what to do
chmod -x /etc/update-motd.d/* 2>/dev/null || true
cat > /etc/motd <<'EOM'
  🎆  Advent of Crode · day 18 · pocket-fireworks
  ─────────────────────────────────────────────────────────────

  This server serves the fireworks, to anybody, no password:

    ssh sparks@<this server>

  Type a message and press Enter: everyone connected sees it in sparks.
EOM

mkdir -p /run/sshd
if ! { sshd -t && sshd -T -C "user=$USER_NAME,host=localhost,addr=127.0.0.1" >/dev/null; }; then
  rm -f /etc/ssh/sshd_config.d/00-$APP.conf
  echo "sshd rejected the $APP config, anonymous access NOT enabled" >&2
  exit 1
fi
systemctl try-reload-or-restart ssh
