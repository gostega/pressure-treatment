# The adopter's machine for the surfactor target (ADR 0009): the reporters
# lab's probe image, which already carries what a site's admin box has for
# checking RADIUS, Kerberos, LDAP, SMTP, IMAP, DNS and TLS, plus Claude Code
# for the adopter and iptables for the gate. The adopter runs as the
# operator's uid with every capability dropped, so iptables is inert for it;
# only the gate, run from a second container with NET_ADMIN, can use it.
#
# Build the lab first (surfactor: reporters/lab/lab.sh up), which builds
# surfactor-lab/probe.
FROM surfactor-lab/probe

ENV DEBIAN_FRONTEND=noninteractive
RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends nodejs npm iptables git unzip jq less sqlite3 cron; \
    rm -rf /var/lib/apt/lists/*

# Pinned: the adopter's client is part of what a run records.
ARG CLAUDE_CODE_VERSION=2.1.332
RUN npm install -g "@anthropic-ai/claude-code@${CLAUDE_CODE_VERSION}" && npm cache clean --force

WORKDIR /work
