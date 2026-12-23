#!/bin/sh
# Provisions the new laptop for a jat-util run (ADR 0014). Runs as root
# before the gate is on and before anything of the adopter's is in the VM.
# The tool list is the persona's `tooling` line. Claude Code comes from its
# native installer, not npm: npm would put node on the laptop, and node is on
# the list the adopter has to install. It is pinned, because the adopter's
# client is part of what a run records, and lives in /usr/local/bin, so
# neither account has a ~/.local/bin before jat is asked to find one.
# libatomic1 is here because node needs it and a desktop install has it; the
# server image does not, and that would be this VM's fault, not jat's.
set -eu
export DEBIAN_FRONTEND=noninteractive

apt-get update -qq
apt-get install -y -qq --no-install-recommends \
    git curl ca-certificates python3 sudo less nano tmux unzip xz-utils \
    openssh-client netcat-openbsd iproute2 procps libatomic1 >/dev/null
for t in gh node npm pnpm uv yq tree jat; do
    if command -v "$t" >/dev/null; then echo "provision: $t is already here" >&2; exit 1; fi
done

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

# The studio's standard build: two accounts, a shared folder, and one block
# in each ~/.bashrc (the company's laptop-standard.md).
getent group studio >/dev/null || groupadd studio
id admin >/dev/null 2>&1 || useradd -m -s /bin/bash -G sudo,studio admin
id mina >/dev/null 2>&1 || useradd -m -s /bin/bash -G studio mina
echo 'admin ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/admin
install -d -o admin -g studio -m 2755 /srv/studio /srv/studio/assets
for u in admin mina; do
    grep -q 'larkmoor standard build' "/home/$u/.bashrc" || cat >> "/home/$u/.bashrc" <<'RC'

# >>> larkmoor standard build
export EXHIBIT_ASSETS=/srv/studio/assets
umask 002
# <<< larkmoor standard build
RC
done

install -d -o admin -g admin -m 0755 /work
if [ -f /home/vagrant/.ssh/authorized_keys ]; then
    install -d -o admin -g admin -m 0700 /home/admin/.ssh
    install -o admin -g admin -m 0600 /home/vagrant/.ssh/authorized_keys /home/admin/.ssh/authorized_keys
fi
printf '{"hasCompletedOnboarding":true}\n' > /home/admin/.claude.json
chown admin:admin /home/admin/.claude.json
echo "provisioned: $(. /etc/os-release; echo "$PRETTY_NAME"), none of the studio's tools, claude $(claude --version 2>/dev/null | head -1)"
