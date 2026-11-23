#!/bin/bash
# cloud-init user-data: day 2, dmesg-karaoke. Sing along with the kernel.
# Made for Debian 13. With your openrc sourced, from the root of the repository:
#   ./day-02/boot.sh
#   ssh santa@<its ip>   (password: santacrode)
set -euxo pipefail

URL=https://www.arnaudmorin.fr/d
export DEBIAN_FRONTEND=noninteractive
fetch() { # fetch day-XX /usr/local/bin/name: the prebuilt binary (linux/amd64)
  curl -fsSL --retry 10 --retry-all-errors -o "$2.new" "$URL/$1" && chmod 0755 "$2.new" && mv -f "$2.new" "$2"
}
command -v curl >/dev/null || { apt-get update -q && apt-get install -y -q curl; }
fetch day-02 /usr/local/bin/dmesg-karaoke
# also as "dmesg": /usr/local/bin comes first in the PATH, the real /usr/bin/dmesg is untouched.
# Typed in a terminal without arguments, it's the show; anything else goes to the real dmesg.
ln -sf dmesg-karaoke /usr/local/bin/dmesg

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
  🎤  Advent of Crode · day 2 · dmesg-karaoke
  ─────────────────────────────────────────────────────────────

  Sing along with your kernel: its messages, karaoke style, with a red
  ball bouncing over the words.

    dmesg                            the kernel's greatest hits
    dmesg-karaoke -tempo 1.5         faster
    dmesg-karaoke -f /var/log/dpkg.log    sing any file
    dmesg -T                         the real dmesg (any argument, or a pipe)

  Keys: space pause · ←/→ previous/next line · +/- tempo · q quit
EOM

# santa may read the kernel logs from the journal (dmesg itself is for root)
usermod -aG adm,systemd-journal santa
