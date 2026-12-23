#!/bin/sh
# Provisions the contractor's laptop for a light-route run (ADR 0010
# amendment 3). Runs as root before the gate is on and before anything of the
# adopter's is in the VM. The tool list is the persona's `tooling` line: no
# Docker. Claude Code is pinned, because the adopter's client is part of what
# a run records.
set -eu
export DEBIAN_FRONTEND=noninteractive

apt-get update -qq
apt-get install -y -qq --no-install-recommends \
    git curl ca-certificates python3 sudo less nano tmux unzip \
    openssh-client netcat-openbsd iproute2 procps >/dev/null
if command -v docker >/dev/null; then echo "provision: docker is here" >&2; exit 1; fi

tmp=$(mktemp -d)
curl -fsSL -o "$tmp/install.sh" https://claude.ai/install.sh
HOME="$tmp" CLAUDE_INSTALL_ALLOW_SUDO=1 bash "$tmp/install.sh" "$PT_CLAUDE_CODE_VERSION" >/dev/null
install -m 0755 "$(readlink -f "$tmp/.local/bin/claude")" /usr/local/bin/claude
rm -rf "$tmp"

# Public resolvers, pinned: the gate refuses every private address, and the
# management network's resolver is this host.
mkdir -p /etc/dhcp/dhclient-enter-hooks.d
printf '#!/bin/sh\nmake_resolv_conf() { :; }\n' > /etc/dhcp/dhclient-enter-hooks.d/pt-keep-resolv
printf 'nameserver 1.1.1.1\nnameserver 9.9.9.9\n' > /etc/resolv.conf

id admin >/dev/null 2>&1 || useradd -m -s /bin/bash -G sudo admin
echo 'admin ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/admin
install -d -o admin -g admin -m 0755 /work
if [ -f /home/vagrant/.ssh/authorized_keys ]; then
    install -d -o admin -g admin -m 0700 /home/admin/.ssh
    install -o admin -g admin -m 0600 /home/vagrant/.ssh/authorized_keys /home/admin/.ssh/authorized_keys
fi
printf '{"hasCompletedOnboarding":true}\n' > /home/admin/.claude.json
chown admin:admin /home/admin/.claude.json
echo "provisioned: $(. /etc/os-release; echo "$PRETTY_NAME"), no Docker, claude $(claude --version 2>/dev/null | head -1)"
