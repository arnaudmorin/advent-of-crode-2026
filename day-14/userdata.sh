#!/bin/bash
# cloud-init user-data: day 14, medor. A real shell, with Médor walking below it.
# Made for Debian 13. With your openrc sourced, from the root of the repository:
#   ./day-14/boot.sh
#   ssh santa@<its ip>   (password: santacrode)
set -euxo pipefail

URL=https://www.arnaudmorin.fr/d
export DEBIAN_FRONTEND=noninteractive
fetch() { # fetch day-XX /usr/local/bin/name: the prebuilt binary (linux/amd64)
  curl -fsSL --retry 10 --retry-all-errors -o "$2.new" "$URL/$1" && chmod 0755 "$2.new" && mv -f "$2.new" "$2"
}
command -v curl >/dev/null || { apt-get update -q && apt-get install -y -q curl; }
fetch day-14 /usr/local/bin/medor

# a real account, no ssh key needed: ssh santa@ip, password santacrode
id santa >/dev/null 2>&1 || useradd --create-home --shell /bin/bash --comment "Santa Crode" santa
echo 'santa:santacrode' | chpasswd

# the way in: your shell, with Médor walking below it (medor --overlay).
# Without a terminal (ssh host cmd, scp, sftp, ansible), plain bash, no dog.
cat > /usr/local/bin/medor-login <<'EOS'
#!/bin/bash
if [ ! -t 0 ]; then
  exec /bin/bash -c "${SSH_ORIGINAL_COMMAND:-exec /bin/bash -l}"
fi
if [ -n "${SSH_ORIGINAL_COMMAND:-}" ]; then
  exec /usr/local/bin/medor --overlay -- /bin/bash -c "$SSH_ORIGINAL_COMMAND"
fi
exec /usr/local/bin/medor --overlay -- /bin/bash -l
EOS
chmod 0755 /usr/local/bin/medor-login

cat > /etc/ssh/sshd_config.d/00-advent.conf <<'EOC'
PrintLastLog no

Match User santa
    PasswordAuthentication yes
    PubkeyAuthentication yes
    ForceCommand /usr/local/bin/medor-login
EOC
mkdir -p /run/sshd
if ! { sshd -t && sshd -T -C "user=santa,host=localhost,addr=127.0.0.1" | grep -i "^passwordauthentication yes" >/dev/null; }; then
  rm -f /etc/ssh/sshd_config.d/00-advent.conf
  echo "sshd rejected the santa config" >&2
  exit 1
fi
systemctl try-reload-or-restart ssh

# a clean motd: no Debian legalese, no kernel version, no last login.
# The overlay takes the whole screen, so the motd is shown from inside it, at login.
chmod -x /etc/update-motd.d/* 2>/dev/null || true
: > /etc/motd
echo '[ -t 1 ] && [ -n "${MEDOR:-}" ] && cat /etc/advent-motd' > /etc/profile.d/zz-advent-motd.sh
cat > /etc/advent-motd <<'EOM'

  🐕  Advent of Crode · day 14 · medor
  ─────────────────────────────────────────────────────────

  Médor walks with you, down there, while you work up here.
  He sniffs, sits, wags his tail… and poops on the sidewalk
  from time to time. Be a responsible owner:

    Ctrl-]        pick up after him
    exit          Médor goes home

  Work as usual: ls -l /, htop, vim… he doesn't mind.

EOM
