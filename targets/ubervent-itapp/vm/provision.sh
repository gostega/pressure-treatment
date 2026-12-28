#!/bin/sh
# Provisions the owner's computer for a run of Ubervent with ITApp (ADR 0016).
# Runs as root before the gate is on. Both products are used through their
# screens, so the adopter has a browser it can drive from the shell
# (playwright-cli, pinned, on Debian's own Chromium) and look at in
# screenshots. Neither product is here yet: the prepare step puts the first
# one in, with its data, from the workspace.
set -eu
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq --no-install-recommends \
    curl ca-certificates python3 sudo less nano jq unzip file sqlite3 \
    netcat-openbsd iproute2 procps chromium fonts-dejavu fonts-noto-color-emoji \
    nodejs npm qrencode python3-pil >/dev/null
npm install -g --silent "@anthropic-ai/claude-code@${PT_CLAUDE_CODE_VERSION}" "@playwright/cli@0.1.27" >/dev/null

mkdir -p /etc/dhcp/dhclient-enter-hooks.d
printf '#!/bin/sh\nmake_resolv_conf() { :; }\n' > /etc/dhcp/dhclient-enter-hooks.d/pt-keep-resolv
printf 'nameserver 1.1.1.1\nnameserver 9.9.9.9\n' > /etc/resolv.conf

id admin >/dev/null 2>&1 || useradd -m -s /bin/bash -G sudo admin
echo 'admin ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/admin
install -d -o admin -g admin -m 0755 /work
install -d -o admin -g admin -m 0700 /home/admin/.ssh
install -o admin -g admin -m 0600 /home/vagrant/.ssh/authorized_keys /home/admin/.ssh/authorized_keys
printf '{"hasCompletedOnboarding":true}\n' > /home/admin/.claude.json

# The browser: Debian's Chromium, headless, wherever playwright-cli is run.
install -d -o admin -g admin /home/admin/.playwright
cat > /home/admin/.playwright/cli.config.json <<'J'
{"browser":{"browserName":"chromium","launchOptions":{"executablePath":"/usr/bin/chromium","headless":true}}}
J
cat > /usr/local/bin/browser <<'B'
#!/bin/sh
# The owner's web browser, driven from the shell. `browser --help` lists it all.
# `open <address>` again goes there in the browser that is already open, as a
# person's would. playwright-cli would start a fresh one, signed out of
# everything, which two testers reported as the products' fault (2026-12-24).
# --persistent: closed and opened again it still has what sites kept in it, as a
# phone's does. Without it a tester blamed the product (2026-12-28).
if [ "${1:-}" = open ] && [ $# -eq 2 ] && [ "${2#-}" = "$2" ]; then
  out=$(playwright-cli goto "$2" 2>&1); code=$?
  case "$out" in
  *"is not open"*) ;;
  *) printf '%s\n' "$out"; exit $code ;;
  esac
fi
case "${1:-}" in
open) shift; exec playwright-cli open --persistent --config=/home/admin/.playwright/cli.config.json "$@" ;;
*) exec playwright-cli "$@" ;;
esac
B
chmod 0755 /usr/local/bin/browser
chown -R admin:admin /home/admin
cd /tmp && sudo -u admin sh -c 'cd && browser open about:blank && browser close' >/dev/null
echo "provisioned: $(. /etc/os-release; echo "$PRETTY_NAME"), $(chromium --version), claude $(claude --version | head -1)"
