#!/bin/sh
# Provisions the adopter's admin box (ADR 0011). Runs as root before the gate
# is on and before anything of the adopter's is in the VM. The tool list is
# the Docker persona's `tooling` line; Claude Code is pinned, as in the
# container image, because the adopter's client is part of what a run records.
set -eu
export DEBIAN_FRONTEND=noninteractive

apt-get update -qq
apt-get install -y -qq --no-install-recommends \
    docker.io docker-compose docker-cli python3 git curl ca-certificates dnsutils openssl \
    netcat-openbsd ldap-utils krb5-user freeradius-utils eapoltest swaks \
    nodejs npm jq unzip sqlite3 cron less rsync sudo >/dev/null
npm install -g --silent "@anthropic-ai/claude-code@${PT_CLAUDE_CODE_VERSION}" >/dev/null

# The clinic NIC: the one that is not carrying the default route.
mgmt=$(ip route show default | awk '{print $5; exit}')
lab=$(ls /sys/class/net | grep -v -e lo -e docker -e "^$mgmt\$" | head -1)
[ -n "$lab" ] || { echo "provision: no second NIC" >&2; exit 1; }
cat > "/etc/network/interfaces.d/$lab" <<IF
auto $lab
iface $lab inet static
    address $PT_VM_ADDRESS
IF
ip link set "$lab" up
ip addr replace "$PT_VM_ADDRESS" dev "$lab"

# The clinic's resolver first, as on every machine there; the DHCP client on
# the management NIC must not replace it.
if [ -n "$PT_VM_DNS" ]; then
    printf '#!/bin/sh\nmake_resolv_conf() { :; }\n' > /etc/dhcp/dhclient-enter-hooks.d/pt-keep-resolv
    { [ -n "$PT_VM_SEARCH" ] && echo "search $PT_VM_SEARCH"; for d in $PT_VM_DNS; do echo "nameserver $d"; done; } > /etc/resolv.conf
fi

# The adopter: the clinic's IT person, with sudo and Docker on their own box.
id admin >/dev/null 2>&1 || useradd -m -s /bin/bash -G sudo,docker admin
echo 'admin ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/admin
install -d -o admin -g admin -m 0755 /work
install -d -o admin -g admin -m 0700 /home/admin/.ssh
install -o admin -g admin -m 0600 /home/vagrant/.ssh/authorized_keys /home/admin/.ssh/authorized_keys
printf '{"hasCompletedOnboarding":true}\n' > /home/admin/.claude.json
chown admin:admin /home/admin/.claude.json
systemctl enable --now docker >/dev/null 2>&1
echo "provisioned: $(. /etc/os-release; echo "$PRETTY_NAME"), $lab=$PT_VM_ADDRESS, claude $(claude --version 2>/dev/null | head -1)"
