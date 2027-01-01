#!/bin/sh
# Provisions the practice's computer (ADR 0018). Runs as root before the gate is
# on. No browser and no product: papers, a ledger and a telephone, which the
# prepare step puts in.
set -eu
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq --no-install-recommends \
    curl ca-certificates python3 sudo less nano jq file procps iproute2 netcat-openbsd nodejs npm >/dev/null
npm install -g --silent "@anthropic-ai/claude-code@${PT_CLAUDE_CODE_VERSION}" >/dev/null

mkdir -p /etc/dhcp/dhclient-enter-hooks.d
printf '#!/bin/sh\nmake_resolv_conf() { :; }\n' > /etc/dhcp/dhclient-enter-hooks.d/pt-keep-resolv
printf 'nameserver 1.1.1.1\nnameserver 9.9.9.9\n' > /etc/resolv.conf

# The adopter's account. Not root: what the client would say is root's.
id admin >/dev/null 2>&1 || useradd -m -s /bin/bash admin
echo 'admin ALL=(root) NOPASSWD: /usr/local/bin/desk --root' > /etc/sudoers.d/admin
chmod 0440 /etc/sudoers.d/admin
visudo -cq
install -d -o admin -g admin -m 0755 /work
install -d -o admin -g admin -m 0700 /home/admin/.ssh
install -o admin -g admin -m 0600 /home/vagrant/.ssh/authorized_keys /home/admin/.ssh/authorized_keys
printf '{"hasCompletedOnboarding":true}\n' > /home/admin/.claude.json
chown -R admin:admin /home/admin
echo "provisioned: $(. /etc/os-release; echo "$PRETTY_NAME"), claude $(claude --version | head -1)"
