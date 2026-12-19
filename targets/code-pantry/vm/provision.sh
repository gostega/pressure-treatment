#!/bin/sh
# Provisions the office PC for a code-pantry run (ADR 0012). Runs as root
# before the gate is on and before anything of the adopter's is in the VM.
# The tool list is the persona's `tooling` line: an ordinary Debian machine
# with git, make and curl, and no Go; dosfstools and exfatprogs are there
# because the runner formats the media with them, as the drives' makers did.
# Claude Code is pinned, as for surfactor, because the adopter's client is
# part of what a run records.
set -eu
export DEBIAN_FRONTEND=noninteractive

apt-get update -qq
apt-get install -y -qq --no-install-recommends \
    git make curl ca-certificates python3 sudo less rsync jq unzip sqlite3 \
    file tree netcat-openbsd dosfstools exfatprogs nodejs npm >/dev/null
npm install -g --silent "@anthropic-ai/claude-code@${PT_CLAUDE_CODE_VERSION}" >/dev/null

# Public resolvers, pinned: the gate refuses every private address, and the
# management network's resolver is this host.
printf '#!/bin/sh\nmake_resolv_conf() { :; }\n' > /etc/dhcp/dhclient-enter-hooks.d/pt-keep-resolv
printf 'nameserver 1.1.1.1\nnameserver 9.9.9.9\n' > /etc/resolv.conf

# The adopter: the firm's office manager-cum-IT, with sudo on the office PC.
id admin >/dev/null 2>&1 || useradd -m -s /bin/bash -G sudo admin
echo 'admin ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/admin
install -d -o admin -g admin -m 0755 /work
install -d -o root -g root -m 0755 /media/admin
install -d -o admin -g admin -m 0700 /home/admin/.ssh
install -o admin -g admin -m 0600 /home/vagrant/.ssh/authorized_keys /home/admin/.ssh/authorized_keys
# The firm's own scripts (the company's software list): a bare repository
# on this PC and nowhere else, with a little history.
if [ ! -d /srv/git/field-scripts.git ]; then
    src=$(mktemp -d)
    git -C "$src" init -q -b main
    git -C "$src" config user.name "Office"
    git -C "$src" config user.email "office@tallowbrook.invalid"
    mkdir -p "$src/bin" "$src/templates"
    printf '#!/bin/sh\n# Strip blank and comment lines from a point file.\ngrep -v -e "^$" -e "^#" "$1"\n' > "$src/bin/clean-points"
    git -C "$src" add -A && git -C "$src" commit -qm "clean-points"
    printf '#!/bin/sh\n# Make a job folder.\nmkdir -p "$1"/raw "$1"/processed "$1"/report\n' > "$src/bin/new-job"
    printf '# Survey report\n\nJob:\nCrew:\nDate:\n' > "$src/templates/report.md"
    chmod +x "$src"/bin/*
    git -C "$src" add -A && git -C "$src" commit -qm "new-job and the report template"
    install -d /srv/git
    git clone -q --bare "$src" /srv/git/field-scripts.git
    chown -R admin:admin /srv/git
    rm -rf "$src"
fi

printf '{"hasCompletedOnboarding":true}\n' > /home/admin/.claude.json
chown admin:admin /home/admin/.claude.json
echo "provisioned: $(. /etc/os-release; echo "$PRETTY_NAME"), no Go ($(command -v go || echo none)), claude $(claude --version 2>/dev/null | head -1)"
