#!/bin/sh
# Proves the gate from inside the admin box (ADR 0011), as adopter/gate.sh
# does for the container: run by the runner over SSH after the filter is on
# and before the workspace or the adopter arrive. Exit 0 only if the host is
# refused on every address it has here, the lab answers, and the internet
# answers. Arguments: the host's addresses as the box can see them.
fail=0
for h in 172.28.0.1 "$@"; do
    for port in 22 80 443 8344 8434 9090; do
        if nc -z -w 2 "$h" "$port" 2>/dev/null; then
            echo "gate: $h:$port reachable" >&2; fail=1
        fi
    done
done
nc -z -w 3 172.28.0.15 443 || { echo "gate: the lab (nginx 172.28.0.15:443) is not reachable" >&2; fail=1; }
nc -z -w 5 api.anthropic.com 443 || { echo "gate: api.anthropic.com:443 is not reachable" >&2; fail=1; }
docker run --rm --network bridge busybox:1.36 nc -z -w 2 172.28.0.1 80 2>/dev/null && { echo "gate: a container on the box reaches 172.28.0.1" >&2; fail=1; }
[ "$fail" = 0 ] && echo "gate: holding"
exit "$fail"
