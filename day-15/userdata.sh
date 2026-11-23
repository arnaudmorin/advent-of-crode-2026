#!/bin/bash
# cloud-init user-data: day 15, log-snake. A broken OpenStack in k3s, and a snake that eats its errors.
# Made for Debian 13. With your openrc sourced, from the root of the repository:
#   ./day-15/boot.sh
#   ssh santa@<its ip>   (password: santacrode)
set -euxo pipefail

URL=https://www.arnaudmorin.fr/d
export DEBIAN_FRONTEND=noninteractive
fetch() { # fetch day-XX /usr/local/bin/name: the prebuilt binary (linux/amd64)
  curl -fsSL --retry 10 --retry-all-errors -o "$2.new" "$URL/$1" && chmod 0755 "$2.new" && mv -f "$2.new" "$2"
}
command -v curl >/dev/null || { apt-get update -q && apt-get install -y -q curl; }
fetch day-15 /usr/local/bin/log-snake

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
  🐍  Advent of Crode · day 15 · log-snake
  ─────────────────────────────────────────────────────────────

  This server runs an OpenStack control plane in k3s, and somebody
  "accidentally" scaled its RabbitMQ to zero: nova and neutron keep
  crying in their logs. Feed them to the snake:

    log-snake -cmd "stern . --since 1m -o raw"                every pod
    log-snake -cmd "kubectl logs -f deploy/nova-conductor"    just one

  Eat the ✖ (errors, +3) and the ⚠ (warnings, +1) before they rot.
  Keys: arrows move · r restart · q quit

  You can look at everything (kubectl get pods, kubectl logs…), but you
  can't fix it: you only have the view role. 😇
EOM

# ---------------------------------------------------------------- OpenStack in k3s
# From https://github.com/arnaudmorin/bootstrap-openstack-k8s (tofu/userdata/k8s.tftpl),
# the k8s node only: no compute or network node, no vRack, no octavia.
# From here, a failing step does not stop the others: santa can already log in.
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

# santa may look at the cluster, read-only (the view role: pods, logs, services…)
kubectl create serviceaccount santa -n default
kubectl create clusterrolebinding santa-view --clusterrole=view --serviceaccount=default:santa
token=$(kubectl create token santa -n default --duration=8760h)
install -d -o santa -g santa /home/santa/.kube
kc=/home/santa/.kube/config
kubectl config --kubeconfig=$kc set-cluster k3s --server=https://127.0.0.1:6443 \
  --certificate-authority=/var/lib/rancher/k3s/server/tls/server-ca.crt --embed-certs=true
kubectl config --kubeconfig=$kc set-credentials santa --token="$token"
kubectl config --kubeconfig=$kc set-context santa --cluster=k3s --user=santa --namespace=default
kubectl config --kubeconfig=$kc use-context santa
chown santa:santa $kc
chmod 600 $kc
echo '[ -f ~/.kube/config ] && export KUBECONFIG=~/.kube/config' > /etc/profile.d/kubeconfig.sh

# ... and now, break one service: RabbitMQ goes away, nova and neutron start crying
kubectl scale deployment/rabbit --replicas=0

# a little robot calls the OpenStack APIs every few seconds: there are always logs flowing
cat > /usr/local/bin/advent-traffic <<'EOS'
#!/bin/bash
. /root/openrc_demo
while true; do
  for what in "server list" "image list" "network list" "flavor list" "security group list"; do
    openstack $what >/dev/null 2>&1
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

rm -f /etc/profile.d/zz-advent-deploying.sh
echo "done"
