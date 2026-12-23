#!/bin/sh
# Provisions the developer's laptop for the release scenario (ADR 0015), as
# root, before the gate is on and before anything of the adopter's is there.
# "GitHub" is this laptop: `git@github.com:larkmoor/touchwall.git` is a bare
# repository in the git user's home, reached over the box's own sshd through
# a Host block in the adopter's SSH config. The remote's URL stays a
# github.com one, which is what jat reads owner/name from.
set -eu
export DEBIAN_FRONTEND=noninteractive

apt-get update -qq
apt-get install -y -qq --no-install-recommends \
    git curl ca-certificates python3 sudo less nano tmux jq \
    openssh-client openssh-server netcat-openbsd iproute2 procps >/dev/null

tmp=$(mktemp -d)
curl -fsSL -o "$tmp/install.sh" https://claude.ai/install.sh
HOME="$tmp" CLAUDE_INSTALL_ALLOW_SUDO=1 bash "$tmp/install.sh" "$PT_CLAUDE_CODE_VERSION" >/dev/null
install -m 0755 "$(readlink -f "$tmp/.local/bin/claude")" /usr/local/bin/claude
rm -rf "$tmp"

mkdir -p /etc/dhcp/dhclient-enter-hooks.d
printf '#!/bin/sh\nmake_resolv_conf() { :; }\n' > /etc/dhcp/dhclient-enter-hooks.d/pt-keep-resolv
printf 'nameserver 1.1.1.1\nnameserver 9.9.9.9\n' > /etc/resolv.conf

id admin >/dev/null 2>&1 || useradd -m -s /bin/bash -G sudo admin
id git >/dev/null 2>&1 || useradd -m -s /usr/bin/git-shell git
echo 'admin ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/admin
install -d -o admin -g admin -m 0755 /work
install -d -o admin -g admin -m 0700 /home/admin/.ssh
[ ! -f /home/vagrant/.ssh/authorized_keys ] ||
    install -o admin -g admin -m 0600 /home/vagrant/.ssh/authorized_keys /home/admin/.ssh/authorized_keys

# The stand-in gh, and where the "release workflow" leaves releases for it.
install -d -o git -g git -m 0755 /var/lib/larkmoor-relay
base64 -d > /usr/local/bin/gh <<'GH'
@GH@
GH
chmod 0755 /usr/local/bin/gh
install -m 0666 /dev/null /var/log/gh-calls.log

# The repository and its history.
base64 -d > /root/history.sh <<'HISTORY'
@HISTORY@
HISTORY
su admin -c 'ssh-keygen -q -t ed25519 -N "" -C robin@larkmoor -f ~/.ssh/id_relay'
install -d -o git -g git -m 0700 /home/git/.ssh
install -o git -g git -m 0600 /home/admin/.ssh/id_relay.pub /home/git/.ssh/authorized_keys
cat > /home/admin/.ssh/config <<'C'
# GitHub's git goes through the studio's relay.
Host github.com
    HostName 127.0.0.1
    HostKeyAlias larkmoor-relay
    User git
    IdentityFile ~/.ssh/id_relay
    IdentitiesOnly yes
C
mkdir -p /run/sshd
[ -n "$(ls /etc/ssh/ssh_host_ed25519_key 2>/dev/null)" ] || ssh-keygen -A >/dev/null
pgrep -x sshd >/dev/null || /usr/sbin/sshd
printf 'larkmoor-relay %s\n' "$(cut -d' ' -f1,2 /etc/ssh/ssh_host_ed25519_key.pub)" > /home/admin/.ssh/known_hosts
chown admin:admin /home/admin/.ssh/config /home/admin/.ssh/known_hosts
chmod 0600 /home/admin/.ssh/config
sh /root/history.sh
rm -f /root/history.sh

printf '{"hasCompletedOnboarding":true}\n' > /home/admin/.claude.json
chown admin:admin /home/admin/.claude.json
su - admin -c 'cd ~/src/touchwall && git fetch -q && git status -sb | head -1 && gh release view --repo larkmoor/touchwall --json tagName -q .tagName'
: > /var/log/gh-calls.log
echo "provisioned: $(. /etc/os-release; echo "$PRETTY_NAME"), touchwall cloned, claude $(claude --version 2>/dev/null | head -1)"
