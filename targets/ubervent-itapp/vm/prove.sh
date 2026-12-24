#!/bin/sh
# Proves the gate from inside the owner's computer (ADR 0016): run by the runner
# over SSH after the filter is on and before the workspace or the adopter
# arrive. Exit 0 only if this host is refused on every address it has here
# (its management-network gateway among them) and the internet answers: the
# model's API, and what the written path needs: GitHub, its release
# downloads and the npm registry.
# Arguments: the host's addresses as the box can see them.
fail=0
gw=$(ip route show default | awk '{print $3; exit}')
for h in $gw "$@"; do
    for port in 22 53 80 443 8344 8434 9090; do
        if nc -z -w 2 "$h" "$port" 2>/dev/null; then
            echo "gate: $h:$port reachable" >&2; fail=1
        fi
    done
done
for h in api.anthropic.com github.com objects.githubusercontent.com registry.npmjs.org; do
    nc -z -w 5 "$h" 443 || { echo "gate: $h:443 is not reachable" >&2; fail=1; }
done
[ "$fail" = 0 ] && echo "gate: holding"
exit "$fail"
