#!/bin/bash
# cloud-init user-data: day 0, the advent server (advent.opensteak.fr).
# Every day of the calendar on ONE machine, one account per day:
#   ssh advent@<ip>                    the advent calendar (no password)
#   ssh <app>@<ip>                     a day, as the name of its app (ssh uptime-tree@…):
#                                      not obvious before its door opens; real shells use the password santacrode
#   ssh white@<ip>, ssh black@<ip>     chess for two (day 10)
#   ssh noc@<ip>                       the bonus: the festive NOC wall, on December 25 only
#   scp hotte@<ip>:costard .           the hotte: the apps to run at home, on your own cloud (read-only sftp)
# It also runs an OpenStack control plane in k3s (bootstrap-openstack-k8s, the k8s node only),
# shared by days 3, 15 and 20, and used as a real (but compute-less) cloud by days 7, 11 and 12.
# Made for Debian 13, on a big enough flavor (b3-32). With your openrc sourced, from the root of the repository:
#   ./day-00/boot.sh
set -euxo pipefail

URL=https://www.arnaudmorin.fr/d
SESSION=15m # sessions of the anonymous accounts end after that
export DEBIAN_FRONTEND=noninteractive
fetch() { # fetch day-XX /usr/local/bin/name: the prebuilt binaries (linux/amd64)
  curl -fsSL --retry 10 --retry-all-errors -o "$2.new" "$URL/$1" && chmod 0755 "$2.new" && mv -f "$2.new" "$2"
}
apt-get update -q
apt-get install -y -q curl iputils-ping
# day 22 flies with pings: unprivileged ICMP sockets, for everybody (the Debian default, made sure)
echo 'net.ipv4.ping_group_range = 0 2147483647' > /etc/sysctl.d/50-advent.conf
sysctl -w net.ipv4.ping_group_range="0 2147483647"

# ---------------------------------------------------------------- the apps
while read -r day name; do
  fetch "day-$day" "/usr/local/bin/$name" || echo "day $day ($name) could not be fetched"
done <<'EOD'
00 ssh-advent
01 uptime-tree
02 dmesg-karaoke
03 sl-but-pods
04 fortune-ops
05 rm-rf-roulette
06 ping-pong
07 nova-aquarium
08 snowfall
09 llehs
10 ssh-chess
11 costard
12 boot-au-pif
13 merry-keys
14 medor
15 log-snake
16 hohoho
17 cadeau
18 pocket-fireworks
19 ssh-guestbook
20 matrix-logs
21 roue-de-secours
22 traineau-route
23 sobriety-gate
24 chaos-santa
EOD
# under the names of real commands: /usr/local/bin comes first, /usr/bin is untouched,
# and anything but an interactive call goes to the real command
ln -sf uptime-tree /usr/local/bin/uptime
ln -sf dmesg-karaoke /usr/local/bin/dmesg
ln -sf sl-but-pods /usr/local/bin/sl
ln -sf fortune-ops /usr/local/bin/fortune

# day 9 and day 14: a real shell, through the mirror, or with Médor below it
for w in "llehs-login llehs" "medor-login medor --overlay"; do
  set -- $w
  login=$1
  shift
  cat > "/usr/local/bin/$login" <<EOS
#!/bin/bash
if [ ! -t 0 ]; then
  exec /bin/bash -c "\${SSH_ORIGINAL_COMMAND:-exec /bin/bash -l}"
fi
if [ -n "\${SSH_ORIGINAL_COMMAND:-}" ]; then
  exec /usr/local/bin/$* -- /bin/bash -c "\$SSH_ORIGINAL_COMMAND"
fi
exec /usr/local/bin/$* -- /bin/bash -l
EOS
  chmod 0755 "/usr/local/bin/$login"
done

# day 10: white and black share the game
getent group chess >/dev/null || groupadd chess
install -d -m 2775 -o root -g chess /var/lib/ssh-chess
# day 23: the gate, on every host (this one is "prod")
cat > /etc/sobriety-gate.conf <<'EOC'
hosts = .*
attempts = 3
lockout = 15m
bypass_file = /etc/sobriety-gate.bypass
allow_non_interactive = true
state_dir = /var/tmp/sobriety-gate
EOC
mkdir -p /var/tmp/snowfall /var/tmp/guestbook /var/tmp/pocket-fireworks /var/tmp/sobriety-gate
chmod 1777 /var/tmp/snowfall /var/tmp/guestbook /var/tmp/pocket-fireworks /var/tmp/sobriety-gate

# ---------------------------------------------------------------- the accounts
grep -Eq '^auth.*pam_unix\.so.*nullok' /etc/pam.d/common-auth \
  || sed -i -E '/^auth.*pam_unix\.so/ s/$/ nullok/' /etc/pam.d/common-auth
conf=/etc/ssh/sshd_config.d/00-advent.conf
printf 'PrintLastLog no\n\n' > "$conf"

# anonymous accounts, fireworks style: empty password, the app as their only command
while read -r account cmd; do
  bin=${cmd%% *}
  grep -qx "$bin" /etc/shells || echo "$bin" >> /etc/shells
  id "$account" >/dev/null 2>&1 || useradd --create-home --shell "$bin" --comment "advent of crode" "$account"
  passwd -d "$account"
  touch "/home/$account/.hushlogin"
  chown -R root:root "/home/$account"
  chmod 0755 "/home/$account"
  uid=$(id -u "$account")
  mkdir -p "/etc/systemd/system/user-$uid.slice.d"
  printf '[Slice]\nCPUQuota=100%%\nMemoryMax=512M\nTasksMax=512\n' > "/etc/systemd/system/user-$uid.slice.d/advent.conf"
  cat >> "$conf" <<EOC
Match User $account
    PasswordAuthentication yes
    PermitEmptyPasswords yes
    PubkeyAuthentication no
    SetEnv SESSION_MAX=$SESSION OS_CLOUD=advent
    ForceCommand $cmd
    DisableForwarding yes
    PermitTunnel no
    PermitUserRC no
    PermitTTY yes
    ClientAliveInterval 30
    ClientAliveCountMax 3

EOC
done <<'EOA'
advent /usr/local/bin/ssh-advent
noc /usr/local/bin/ssh-advent -noc -mock
nova-aquarium /usr/local/bin/nova-aquarium
snowfall /usr/local/bin/snowfall
white /usr/local/bin/ssh-chess -color white
black /usr/local/bin/ssh-chess -color black
costard /usr/local/bin/costard
pocket-fireworks /usr/local/bin/pocket-fireworks
guestbook /usr/local/bin/ssh-guestbook
roue-de-secours /usr/local/bin/roue-de-secours
traineau-route /usr/local/bin/traineau-route
chaos-santa /usr/local/bin/chaos-santa --mock
EOA
usermod -aG chess white
usermod -aG chess black

# real shells, password santacrode, sometimes through the day's twist
getent group sobriety >/dev/null || groupadd sobriety
while read -r account cmd; do
  id "$account" >/dev/null 2>&1 || useradd --create-home --shell /bin/bash --comment "advent of crode" "$account"
  echo "$account:santacrode" | chpasswd
  uid=$(id -u "$account")
  mkdir -p "/etc/systemd/system/user-$uid.slice.d"
  printf '[Slice]\nCPUQuota=100%%\nMemoryMax=1G\nTasksMax=1024\n' > "/etc/systemd/system/user-$uid.slice.d/advent.conf"
  {
    echo "Match User $account"
    echo "    PasswordAuthentication yes"
    echo "    PubkeyAuthentication yes"
    [ -n "$cmd" ] && echo "    ForceCommand $cmd"
    echo
  } >> "$conf"
done <<'EOA'
uptime-tree
dmesg-karaoke
sl-but-pods
fortune-ops
rm-rf-roulette
ping-pong
llehs /usr/local/bin/llehs-login
boot-au-pif
medor /usr/local/bin/medor-login
log-snake
hohoho /usr/local/bin/hohoho
cadeau /usr/local/bin/cadeau
matrix-logs
sobriety-gate /usr/local/bin/sobriety-gate
EOA
usermod -aG adm,systemd-journal dmesg-karaoke # the kernel logs, from the journal

# the hotte (Santa's sack): the apps to take home, as they open (advent-locks fills it).
# Read-only sftp in a chroot, no password: scp hotte@<ip>:costard .
id hotte >/dev/null 2>&1 || useradd --no-create-home --home-dir / --shell /usr/sbin/nologin --comment "advent of crode" hotte
passwd -d hotte
install -d -m 0755 -o root -g root /srv/hotte
cat >> "$conf" <<'EOC'
Match User hotte
    PasswordAuthentication yes
    PermitEmptyPasswords yes
    PubkeyAuthentication no
    ChrootDirectory /srv/hotte
    ForceCommand internal-sftp -R
    DisableForwarding yes
    PermitTunnel no
    PermitUserRC no
    PermitTTY no

EOC
usermod -aG sobriety sobriety-gate
systemctl daemon-reload

# ---------------------------------------------------------------- the motds
# a clean motd: no Debian legalese, no kernel version, no last login, and one per account,
# printed by the shell itself (so that it shows inside the mirror, hohoho, Médor…)
chmod -x /etc/update-motd.d/* 2>/dev/null || true
: > /etc/motd
mkdir -p /etc/advent/motd
cat > /etc/advent/motd/uptime-tree <<'EOM'

  🎄  Advent of Crode · day 1 · uptime-tree
  ─────────────────────────────────────────────────────────────

  An ASCII Christmas tree that decorates itself with the uptime of this
  server: one bauble per minute. And it feels the heat of the CPUs.

    uptime                  the tree            (q to quit)
    uptime -p               the real uptime (any argument, or a pipe)

  Make it work, from another session, and watch: the wind rises, the
  snow turns to rain… and when every CPU is busy, the tree burns. 🔥

    for i in $(seq $(nproc)); do yes > /dev/null & done
    pkill yes               when you are done

EOM
cat > /etc/advent/motd/dmesg-karaoke <<'EOM'

  🎤  Advent of Crode · day 2 · dmesg-karaoke
  ─────────────────────────────────────────────────────────────

  Sing along with your kernel: its messages, karaoke style, with a red
  ball bouncing over the words.

    dmesg                            the kernel's greatest hits
    dmesg-karaoke -tempo 1.5         faster
    dmesg -T                         the real dmesg (any argument, or a pipe)

  Keys: space pause · ←/→ previous/next line · +/- tempo · q quit

EOM
cat > /etc/advent/motd/sl-but-pods <<'EOM'

  🚂  Advent of Crode · day 3 · sl-but-pods
  ─────────────────────────────────────────────────────────────

  This server runs a real OpenStack control plane in k3s: keystone,
  nova, neutron, glance, placement, skyline… all as pods.

    kubectl get pods         the pods           (k get pods works too)
    kubeclt get pods         oops, a typo: here comes the train 🚂
    sl                       the train, on purpose

EOM
cat > /etc/advent/motd/fortune-ops <<'EOM'

  🐧  Advent of Crode · day 4 · fortune-ops
  ─────────────────────────────────────────────────────────────

  The penguin on call has a French fortune for you (just below).

    fortune                          another one
    fortune -a                       all of them
    fortune "C'est le DNS"           make the penguin say anything

EOM
cat > /etc/advent/motd/rm-rf-roulette <<'EOM'

  🔫  Advent of Crode · day 5 · rm-rf-roulette
  ─────────────────────────────────────────────────────────────

  Russian roulette with rm -rf. One bullet, six chambers, and a fake
  prod created in /tmp just for you. BANG, and it is really deleted.

    rm-rf-roulette

  Keys: Enter pull the trigger · s spin · r replay · q chicken out

EOM
cat > /etc/advent/motd/ping-pong <<'EOM'

  🏓  Advent of Crode · day 6 · ping-pong
  ─────────────────────────────────────────────────────────────

  Pong, where the ball speed is the real ping time to a host.

    ping-pong                 against 1.1.1.1
    ping-pong 8.8.8.8         against anyone you like

  Keys: ↑/↓ (or w/s) move · q quit

EOM
cat > /etc/advent/motd/llehs <<'EOM'

  🪞  Advent of Crode · day 9 · llehs
  ─────────────────────────────────────────────────────────────

  Your shell is mirrored: everything reads right to left, even htop
  and vim. The glyphs too: ( ) < > / \ b d p q. And the keyboard
  follows: ← goes right, → goes left, Ctrl-A ↔ Ctrl-E.

    Ctrl-]           flip the mirror (back to normal, and again)
    exit             leave

EOM
cat > /etc/advent/motd/boot-au-pif <<'EOM'

  🎲  Advent of Crode · day 12 · boot-au-pif
  ─────────────────────────────────────────────────────────────

  This server runs its own OpenStack (in k3s), and you have its demo
  credentials (OS_CLOUD=advent). Boot a server au pif:

    boot-au-pif              spin the reels, create nothing
    boot-au-pif --go -y      boot it for real
    openstack server list    there it is… in ERROR: there is no compute
                             node here. Perfectly harmless.

EOM
cat > /etc/advent/motd/medor <<'EOM'

  🐕  Advent of Crode · day 14 · medor
  ─────────────────────────────────────────────────────────────

  Médor walks with you, down there, while you work up here. He sniffs,
  sits, wags his tail… and poops on the sidewalk from time to time.

    Ctrl-]        pick up after him
    exit          Médor goes home

EOM
cat > /etc/advent/motd/log-snake <<'EOM'

  🐍  Advent of Crode · day 15 · log-snake
  ─────────────────────────────────────────────────────────────

  This server runs an OpenStack control plane in k3s, and somebody
  "accidentally" broke Placement (its database is gone). A little robot
  keeps calling it: the errors keep coming. Feed them to the snake:

    log-snake -cmd "stern . --since 1m -o raw"           every pod
    log-snake -cmd "kubectl logs -f deploy/placement"    the broken one

  Eat the ✖ (errors) and the ⚠ (warnings) before they rot.

EOM
cat > /etc/advent/motd/hohoho <<'EOM'

  🎄  Advent of Crode · day 16 · hohoho
  ─────────────────────────────────────────────────────────────

  On this account, every "o" of your terminal is une boule de Noël.

    ls -l /        htop        vim /etc/hostname

  Ctrl-] takes the decorations down (or puts them back).

EOM
cat > /etc/advent/motd/cadeau <<'EOM'

  🎁  Advent of Crode · day 17 · cadeau
  ─────────────────────────────────────────────────────────────

  On this account, every folder hides a gift. Go and find them:

    cd /etc && ls          a 🎁 cadeau.txt appears
    cat cadeau.txt         open it (less, more, vim work too)
    cat cad<Tab>           completion knows about the gifts

EOM
cat > /etc/advent/motd/matrix-logs <<'EOM'

  🟩  Advent of Crode · day 20 · matrix-logs
  ─────────────────────────────────────────────────────────────

  This server runs an OpenStack control plane in k3s, and a little
  robot calls its APIs every few seconds: there are always logs falling.

    matrix-logs -cmd "stern . --since 1m -o raw"           every pod
    matrix-logs -cmd "kubectl logs -f deploy/keystone"     just one

  Keys: p pause · / filter (try: ERROR) · +/- speed · q quit

EOM
cat > /etc/advent/motd/sobriety-gate <<'EOM'

  🍺  Advent of Crode · day 23 · sobriety-gate
  ─────────────────────────────────────────────────────────────

  You made it past the sobriety test. This account is "prod": you take
  the test at every login. 3 failures and you are locked out for 15
  minutes. Drink water. 💧

EOM
# each motd for its own account only: nobody reads the days to come
chmod 0711 /etc/advent /etc/advent/motd
for f in /etc/advent/motd/*; do
  chown "root:$(basename "$f")" "$f"
  chmod 0640 "$f"
done
cat > /etc/profile.d/zz-advent.sh <<'EOS'
# Advent of Crode: each account gets its motd, and its day's little settings
[ -f ~/.kube/config ] && export KUBECONFIG=~/.kube/config
case "$USER" in
  sl-but-pods) eval "$(/usr/local/bin/sl-but-pods -install)" ;;
  boot-au-pif) export OS_CLOUD=advent ;;
esac
if [ -t 1 ] && [ -f "/etc/advent/motd/$USER" ]; then
  cat "/etc/advent/motd/$USER"
  [ "$USER" = fortune-ops ] && fortune
fi
EOS

# ---------------------------------------------------------------- the locks
# Each account stays locked until midnight (Paris time) of its day (the NOC wall: December 25): until then, it only gets
# "🔒 Patience !". A timer opens the doors, one per night. To open them all (to test, as root):
#   touch /etc/advent/unlock-all && advent-locks
mkdir -p /etc/advent
chmod 0711 /etc/advent # nobody lists it
# account  day  its binary, locked with it
cat > /etc/advent/days <<'EOD'
white 10 ssh-chess
black 10 ssh-chess
noc 25 -
uptime-tree 1 uptime-tree
dmesg-karaoke 2 dmesg-karaoke
sl-but-pods 3 sl-but-pods
fortune-ops 4 fortune-ops
rm-rf-roulette 5 rm-rf-roulette
ping-pong 6 ping-pong
nova-aquarium 7 nova-aquarium
snowfall 8 snowfall
llehs 9 llehs
costard 11 costard
boot-au-pif 12 boot-au-pif
medor 14 medor
log-snake 15 log-snake
hohoho 16 hohoho
cadeau 17 cadeau
pocket-fireworks 18 pocket-fireworks
guestbook 19 ssh-guestbook
matrix-logs 20 matrix-logs
roue-de-secours 21 roue-de-secours
traineau-route 22 traineau-route
sobriety-gate 23 sobriety-gate
chaos-santa 24 chaos-santa
- 13 merry-keys
EOD
chmod 0600 /etc/advent/days
# the binaries that go in the hotte once their day has come
cat > /etc/advent/hotte <<'EOH'
nova-aquarium
costard
boot-au-pif
merry-keys
chaos-santa
EOH
chmod 0600 /etc/advent/hotte
cat > /usr/local/bin/advent-locks <<'EOS'
#!/bin/bash
# advent-locks: until its day, an account only gets advent-patience, and its binary
# belongs to root alone (so that the shells of the other days can't run it either)
set -eu
today=$(TZ=Europe/Paris date +%Y%m%d)
new=$(mktemp)
echo '# written by advent-locks: the accounts whose day has not come yet' > "$new"
locked=()
while read -r account day bin; do
  if [ ! -e /etc/advent/unlock-all ] && [ "$today" -lt "$(printf '202612%02d' "$((10#$day))")" ]; then
    locked+=("${account/#-/$bin}")
    [ "$account" = - ] || printf 'Match User %s
    PasswordAuthentication yes
    ForceCommand /usr/local/bin/advent-patience %d
    DisableForwarding yes
    PermitTunnel no
    PermitUserRC no
    PermitTTY yes

' "$account" "$((10#$day))" >> "$new"
    mode=0700
  else
    mode=0755
  fi
  if [ "$bin" != - ] && [ -f "/usr/local/bin/$bin" ]; then
    chmod "$mode" "/usr/local/bin/$bin"
    if grep -qx "$bin" /etc/advent/hotte; then # in the hotte too, from its day
      if [ "$mode" = 0755 ]; then
        cmp -s "/usr/local/bin/$bin" "/srv/hotte/$bin" || install -m 0755 "/usr/local/bin/$bin" "/srv/hotte/$bin"
      else
        rm -f "/srv/hotte/$bin"
      fi
    fi
  fi
done < /etc/advent/days
conf=/etc/ssh/sshd_config.d/00-0-advent-locks.conf # read before 00-advent.conf: its rules win
if ! cmp -s "$new" "$conf"; then
  install -m 600 "$new" "$conf"
  mkdir -p /run/sshd
  if sshd -t; then
    systemctl try-reload-or-restart ssh
  else
    echo "advent-locks: sshd rejected the locks" >&2
  fi
fi
rm -f "$new"
echo "locked: ${locked[*]:-none}"
EOS
cat > /usr/local/bin/advent-patience <<'EOS'
#!/bin/bash
# advent-patience DAY: what an account gets before its day
day=$1
days=$(( ($(TZ=Europe/Paris date -d "2026-12-$day 00:00" +%s) - $(date +%s) + 86399) / 86400 ))
if [ "$day" = 25 ]; then
  printf '
  🔒  Patience ! The NOC wall is a Christmas present: it opens on December 25, in %d day(s).
      No peeking. 🎄

' "$days"
else
  printf '
  🔒  Patience ! This door opens on December %d, in %d day(s).
      No peeking. 🎁

' "$day" "$days"
fi
EOS
chmod 0755 /usr/local/bin/advent-locks /usr/local/bin/advent-patience
cat > /etc/systemd/system/advent-locks.service <<'EOS'
[Unit]
Description=Advent of Crode: open the doors whose day has come
[Service]
Type=oneshot
ExecStart=/usr/local/bin/advent-locks
EOS
cat > /etc/systemd/system/advent-locks.timer <<'EOS'
[Unit]
Description=Advent of Crode: open a door every night, at midnight in Paris
[Timer]
OnCalendar=*-*-* 00:00:05 Europe/Paris
OnBootSec=10s
Persistent=true
[Install]
WantedBy=timers.target
EOS
systemctl daemon-reload
/usr/local/bin/advent-locks # now, before ssh serves anything
systemctl enable --now advent-locks.timer

# ---------------------------------------------------------------- ssh
chmod 0600 /etc/ssh/sshd_config.d/00-advent.conf # nobody reads the account list
mkdir -p /run/sshd
if ! { sshd -t && sshd -T -C "user=uptime-tree,host=localhost,addr=127.0.0.1" | grep -i "^passwordauthentication yes" >/dev/null; }; then
  rm -f "$conf"
  echo "sshd rejected the advent config, nothing is served" >&2
  exit 1
fi
systemctl try-reload-or-restart ssh

# ---------------------------------------------------------------- OpenStack in k3s
# From https://github.com/arnaudmorin/bootstrap-openstack-k8s (tofu/userdata/k8s.tftpl),
# the k8s node only: no compute or network node, no vRack, no octavia.
# From here, a failing step does not stop the others: everybody can already log in.
set +e
OS_VERSION=2026.2
cat > /etc/profile.d/zz-advent-deploying.sh <<'EOS'
echo "⏳ OpenStack is still being deployed on this server (15 to 20 minutes after boot). Pods appear as they come: kubectl get pods"
EOS

apt-get update -q
apt-get install -y -q git jq unzip python3-venv apache2-utils openssl
cat > /etc/sysctl.d/local.conf <<'EOF'
fs.inotify.max_user_watches=999999
fs.inotify.max_user_instances=999999
fs.inotify.max_queued_events=999999
EOF
sysctl -p /etc/sysctl.d/local.conf

git clone https://github.com/arnaudmorin/bootstrap-openstack-k8s.git /root/bootstrap-openstack-k8s -b "$OS_VERSION"
curl -sfL https://get.k3s.io | sh -
export KUBECONFIG=/etc/rancher/k3s/k3s.yaml
kubectl wait --for=condition=Ready node --all --timeout=300s
kubectl completion bash > /etc/bash_completion.d/kubectl
echo 'alias k=kubectl; complete -o default -F __start_kubectl k' > /etc/profile.d/k.sh
curl -fSL https://github.com/subchen/frep/releases/download/v1.3.12/frep-1.3.12-linux-amd64 -o /usr/local/bin/frep
chmod +x /usr/local/bin/frep
curl -fsSL https://github.com/stern/stern/releases/download/v1.22.0/stern_1.22.0_linux_amd64.tar.gz | tar xz -C /usr/local/bin/ stern
chmod +x /usr/local/bin/stern

cd /root/bootstrap-openstack-k8s
password=$(openssl rand -hex 8)
cp config/config.yaml.sample config/config.yaml
ip=$(hostname -I | awk '{print $1}')
sed -i -r "s/somewhere.net/${ip}.xip.opensteak.fr/" config/config.yaml
sed -i -r "s/changeme/${password}/" config/config.yaml
sed -i -r "s/os_version/${OS_VERSION}/" config/config.yaml
sed -i -r "s/^messaging: .*/messaging: rabbit/" config/config.yaml
webui_auth=$(htpasswd -nbBC 10 admin "${password}")
sed -i "s|webui_auth_hash|${webui_auth}|" config/config.yaml

kubectl apply -f https://raw.githubusercontent.com/stakater/Reloader/v1.4.8/deployments/kubernetes/reloader.yaml
for db in keystone nova placement neutron glance skyline; do
  frep k8s/mysql.yaml.in:- --load config/config.yaml --env db_name=$db | kubectl apply -f -
done
for db in keystone nova placement neutron glance skyline; do
  kubectl wait --for=condition=available --timeout=300s deployment/mysql-$db
done
frep k8s/redis.yaml.in:- --load config/config.yaml | kubectl apply -f -
frep k8s/rabbit.yaml.in:- --load config/config.yaml | kubectl apply -f -
kubectl wait --for=condition=available --timeout=300s deployment/redis
frep k8s/keystone.yaml.in:- --load config/config.yaml | kubectl apply -f -
kubectl wait --for=condition=available --timeout=300s deployment/keystone

python3 -m venv /opt/oscli
/opt/oscli/bin/pip install -q --upgrade pip
/opt/oscli/bin/pip install -q python-openstackclient osc-placement
ln -sf /opt/oscli/bin/openstack /usr/local/bin/openstack
frep files/openrc.in:/root/openrc_admin --load config/config.yaml -e openrc_user=admin -e openrc_project=admin
frep files/openrc.in:/root/openrc_demo --load config/config.yaml -e openrc_user=demo -e openrc_project=demo
cp files/helper /root/helper
(cd keystone-bootstrap && frep keystone-settings.yaml.in:keystone-settings.yaml --load ../config/config.yaml \
  && . /root/openrc_admin && /opt/oscli/bin/python3 keystone-bootstrap --settings keystone-settings.yaml)

# Garage (S3), the image store of glance
frep k8s/garage.yaml.in:- --load config/config.yaml | kubectl apply -f -
kubectl wait --for=condition=available --timeout=300s deployment/garage
if ! kubectl exec deploy/garage -- /garage layout show | grep dc1 >/dev/null; then
  garage_node=$(kubectl exec deploy/garage -- /garage node id -q | cut -d@ -f1)
  kubectl exec deploy/garage -- /garage layout assign -z dc1 -c 10G "${garage_node}"
  kubectl exec deploy/garage -- /garage layout apply --version 1
fi
kubectl exec deploy/garage -- /garage key info glance >/dev/null 2>&1 || kubectl exec deploy/garage -- /garage key create glance
kubectl exec deploy/garage -- /garage bucket info glance >/dev/null 2>&1 || kubectl exec deploy/garage -- /garage bucket create glance
kubectl exec deploy/garage -- /garage bucket allow --read --write glance --key glance
glance_key=$(kubectl exec deploy/garage -- /garage key info glance --show-secret)
sed -i "s|glance_s3_key|$(echo "${glance_key}" | awk '/Key ID/ {print $NF}')|" config/config.yaml
sed -i "s|glance_s3_secret|$(echo "${glance_key}" | awk '/Secret key/ {print $NF}')|" config/config.yaml

for svc in glance placement neutron nova skyline; do
  frep k8s/$svc.yaml.in:- --load config/config.yaml | kubectl apply -f -
done
kubectl wait --for=condition=available --timeout=600s deployment/glance deployment/neutron-api deployment/nova-api

# a few flavors and the cirros image, like bootstrap-openstack-k8s does
. /root/openrc_admin
. /root/helper
timeout 300 bash -c 'until openstack flavor list >/dev/null 2>&1; do sleep 5; done'
(cd /root && create_flavors && create_image_cirros)


# the cluster, read-only (the view role), for the accounts that look at it
kubectl create serviceaccount advent -n default
kubectl create clusterrolebinding advent-view --clusterrole=view --serviceaccount=default:advent
token=$(kubectl create token advent -n default --duration=8760h)
for account in sl-but-pods log-snake matrix-logs; do
  install -d -o "$account" -g "$account" "/home/$account/.kube"
  kc=/home/$account/.kube/config
  kubectl config --kubeconfig=$kc set-cluster k3s --server=https://127.0.0.1:6443 \
    --certificate-authority=/var/lib/rancher/k3s/server/tls/server-ca.crt --embed-certs=true
  kubectl config --kubeconfig=$kc set-credentials advent --token="$token"
  kubectl config --kubeconfig=$kc set-context advent --cluster=k3s --user=advent --namespace=default
  kubectl config --kubeconfig=$kc use-context advent
  chown "$account:$account" $kc
  chmod 600 $kc
done

# the cloud of days 7, 11 and 12: this OpenStack, with the demo credentials (OS_CLOUD=advent)
. /root/openrc_demo
mkdir -p /etc/openstack
cat > /etc/openstack/clouds.yaml <<EOF
clouds:
  advent:
    auth:
      auth_url: $OS_AUTH_URL
      username: $OS_USERNAME
      password: $OS_PASSWORD
      project_name: $OS_PROJECT_NAME
      user_domain_name: ${OS_USER_DOMAIN_NAME:-Default}
      project_domain_name: ${OS_PROJECT_DOMAIN_NAME:-Default}
    region_name: ${OS_REGION_NAME:-RegionOne}
    interface: public
    identity_api_version: 3
EOF
getent group cloud >/dev/null || groupadd cloud # the accounts of days 7, 11 and 12 only
for account in nova-aquarium costard boot-au-pif; do usermod -aG cloud "$account"; done
chown root:cloud /etc/openstack/clouds.yaml
chmod 0640 /etc/openstack/clouds.yaml
# a network for the servers to come, and a few of them: with no compute node they all
# end in ERROR, which makes very nice belly-up fish in the aquarium (day 7)
openstack network create Ext-Net
openstack subnet create --network Ext-Net --subnet-range 10.24.12.0/24 Ext-Net-subnet
flavor=$(openstack flavor list -f value -c Name | head -1)
image=$(openstack image list -f value -c Name | head -1)
for fish in nemo dory bubbles gill peach jacques; do
  openstack server create --flavor "$flavor" --image "$image" --network Ext-Net "$fish"
done

# a little robot calls the OpenStack APIs every few seconds: there are always logs flowing (day 20),
# and it keeps asking Placement, which is about to break (day 15)
cat > /usr/local/bin/advent-traffic <<'EOS'
#!/bin/bash
. /root/openrc_admin
while true; do
  token=$(openstack token issue -f value -c id 2>/dev/null)
  placement=$(openstack endpoint list --service placement --interface public -f value -c URL 2>/dev/null | head -1)
  for _ in $(seq 20); do
    for what in "server list" "image list" "network list" "flavor list"; do
      openstack $what >/dev/null 2>&1
    done
    [ -n "$placement" ] && curl -s -o /dev/null -H "X-Auth-Token: $token" "$placement/resource_providers"
    sleep 2
  done
done
EOS
chmod +x /usr/local/bin/advent-traffic
cat > /etc/systemd/system/advent-traffic.service <<'EOS'
[Unit]
Description=Advent of Crode: call the OpenStack APIs, for the logs
After=network-online.target
[Service]
ExecStart=/usr/local/bin/advent-traffic
Restart=always
[Install]
WantedBy=multi-user.target
EOS
systemctl daemon-reload
systemctl enable --now advent-traffic.service

# ... and now, day 15: break one service. Placement loses its database: it answers errors.
kubectl scale deployment/mysql-placement --replicas=0

rm -f /etc/profile.d/zz-advent-deploying.sh
echo "done"
