#!/bin/sh
# The network gate (ADR 0009). Runs as root with NET_ADMIN in the adopter's
# (or the scorer's) network namespace, from a container of its own, before
# anything of the adopter's starts. The adopter has no capabilities, so it
# cannot change these rules.
#
# Allowed: the lab network (except its gateway, which is this host) and the
# internet. Refused: this host on every address the lab could reach it by,
# and every private range, so nothing the adopter writes can report to a
# surfactor (or anything else) that is not the throwaway one it started
# itself. Nothing here names a port: the whole host is refused.
set -eu
LAB=172.28.0.0/24
GATEWAY=172.28.0.1

iptables -F OUTPUT
iptables -A OUTPUT -o lo -j ACCEPT
# Replies on connections something else opened to this namespace. The
# post-run instance is published on the host's loopback, and Docker's proxy
# connects to it from the gateway: without this its answers were refused and
# the instance never looked ready (first vm run 02, 2026-12-13). Nothing the
# adopter opens is ESTABLISHED before this chain has accepted it.
iptables -A OUTPUT -m conntrack --ctstate ESTABLISHED,RELATED -j ACCEPT
iptables -A OUTPUT -d "$GATEWAY" -j REJECT
iptables -A OUTPUT -d "$LAB" -j ACCEPT
for net in 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 100.64.0.0/10 169.254.0.0/16; do
    iptables -A OUTPUT -d "$net" -j REJECT
done
iptables -S OUTPUT

# Prove it before anyone relies on it: the gateway refuses, the lab answers.
fail=0
for port in 80 8344 8434 9090; do
    if nc -z -w 2 "$GATEWAY" "$port" 2>/dev/null; then
        echo "gate: $GATEWAY:$port still reachable" >&2
        fail=1
    fi
done
if ! nc -z -w 3 172.28.0.15 443; then
    echo "gate: the lab (nginx 172.28.0.15:443) is not reachable" >&2
    fail=1
fi
[ "$fail" = 0 ] && echo "gate: holding"
exit "$fail"
