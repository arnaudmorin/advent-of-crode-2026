#!/bin/bash
# boot.sh — boot the ssh-guestbook server (day 19) on OpenStack, wait until it is ready,
# and print how to connect. Source your openrc first.
#
# Override with environment variables if needed:
#   NAME=guestbook  IMAGE="Debian 13"  FLAVOR=d2-2  NETWORK=Ext-Net
#   BANNED="..."  banned words, comma separated (instance property guestbook_banned)
set -euo pipefail
cd "$(dirname "$0")"

NAME=${NAME:-guestbook}
IMAGE=${IMAGE:-Debian 13}
FLAVOR=${FLAVOR:-d2-2}
NETWORK=${NETWORK:-Ext-Net}
PROPERTY=()
[ -n "${BANNED:-}" ] && PROPERTY=(--property "guestbook_banned=$BANNED")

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
  echo "🎁 $NAME is up at $(ip). Now it installs the app; this takes a minute or two…"
  # cloud-init prints "Cloud-init v. … finished" on the console when the userdata is done
  ready=
  for _ in $(seq 1 90); do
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
  [ -n "$ready" ] || echo "⏳ still not ready after 15 minutes, have a look: openstack console log show $NAME" >&2
fi

ip=$(ip)
echo "✨ Ready. Connect with:"
printf '  %-48s %s\n' "ssh guestbook@$ip" "the guestbook"
printf '  %-48s %s\n' "ssh root@$ip" "root, with your key (root.pub), to debug"
echo "When you are done: openstack server delete $NAME"
