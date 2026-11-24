#!/bin/bash
# boot.sh — boot the advent server (day 0: every day on one machine, and OpenStack in k3s)
# on OpenStack, wait until it is ready, and print how to connect. Source your openrc first.
#
# Override with environment variables if needed:
#   NAME=advent  IMAGE="Debian 13"  FLAVOR=b3-32  NETWORK=Ext-Net
set -euo pipefail
cd "$(dirname "$0")"

NAME=${NAME:-advent}
IMAGE=${IMAGE:-Debian 13}
FLAVOR=${FLAVOR:-b3-32}
NETWORK=${NETWORK:-Ext-Net}
PROPERTY=()

[ -n "${OS_AUTH_URL:-}${OS_CLOUD:-}" ] || { echo "boot.sh: source your openrc first" >&2; exit 1; }

ip() { openstack server show "$NAME" -f value -c addresses | grep -oE '[0-9]+(\.[0-9]+){3}' | head -1; }

# root gets the admin's key (root.pub, at the root of this repo), as the very first
# thing the server does: whatever happens next, ssh root@<ip> works, to debug
ud=$(mktemp)
trap 'rm -f "$ud"' EXIT
{
  head -n 1 userdata.sh
  echo 'install -d -m 700 /root/.ssh'
  echo "cat > /root/.ssh/authorized_keys <<'EOK'"
  grep -v '^#' ../root.pub
  echo 'EOK'
  echo 'chmod 600 /root/.ssh/authorized_keys'
  tail -n +2 userdata.sh
} >"$ud"

if openstack server show "$NAME" >/dev/null 2>&1; then
  echo "🎄 $NAME already exists, not booting another one."
else
  echo "🎄 Booting $NAME ($IMAGE, $FLAVOR, $NETWORK)…"
  openstack server create --image "$IMAGE" --flavor "$FLAVOR" --network "$NETWORK" \
    --user-data "$ud" "${PROPERTY[@]}" --wait "$NAME" >/dev/null
  echo "🎁 $NAME is up at $(ip). Now it installs every day, and OpenStack: 15 to 20 minutes…"
  # cloud-init prints "Cloud-init v. … finished" on the console when the userdata is done
  ready=
  for _ in $(seq 1 270); do
    log=$(openstack console log show "$NAME" 2>/dev/null || true)
    if grep -q "Cloud-init v\..* finished" <<<"$log"; then
      grep -qiE "Failed to run module scripts.user|scripts-user.*fail" <<<"$log" \
        && echo "⚠ the userdata failed: openstack console log show $NAME" >&2
      ready=1
      break
    fi
    printf '.'
    sleep "${POLL:-10}"
  done
  echo
  [ -n "$ready" ] || echo "⏳ still not ready after 45 minutes, have a look: openstack console log show $NAME" >&2
fi

ip=$(ip)
echo "✨ Ready. Point advent.opensteak.fr to $ip, then:"
printf '  %-48s %s\n' "ssh advent@$ip" "the advent calendar"
printf '  %-48s %s\n' "ssh <app>@$ip" "a day, by its app (real shells: password santacrode)"
printf '  %-48s %s\n' "ssh white@$ip, ssh black@$ip" "chess for two"
printf '  %-48s %s\n' "ssh noc@$ip" "the NOC wall, on December 25"
printf '  %-48s %s\n' "scp hotte@$ip:costard ." "the hotte: the apps to take home, as they open"
printf '  %-48s %s\n' "ssh root@$ip" "root, with your key (root.pub), to debug"
echo "When you are done: openstack server delete $NAME"
