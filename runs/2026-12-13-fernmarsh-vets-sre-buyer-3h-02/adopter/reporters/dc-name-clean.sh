#!/usr/bin/env bash
# dc-name-clean.sh — "does the DC's name resolve to the DC and nothing else?"
#
#   Node: "DC name resolves only to the DC"   Schedule: every 5 min   expect_every: 900
#
# dnsmasq (172.28.0.11) answers dc.lab.surfactor.test with 172.28.0.10 AND a
# stale 10.10.30.10 that nothing listens on. Clients that try the dead address
# first get slow or failed domain logins. This asks the resolver and compares.
#
#   up        every A record is in DC_ALLOWED (default 172.28.0.10)
#   degraded  the real address is there but so are others (leading indicator)
#   down      the resolver answered and the real address is absent
#   unknown   resolver silent / dig missing / config missing: we never got an answer
#             (the "Internal DNS answers" node is the one that goes red for a dead resolver)
set -u
LIB="${SURFACTOR_REPORT_LIB:-}"
for c in "$LIB" /opt/surfactor/reporters/bash/report.sh "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"; do
  [ -n "$c" ] && [ -r "$c" ] && { . "$c"; found=1; break; }
done
[ -n "${found:-}" ] || { echo "dc-name-clean: cannot find report.sh (set SURFACTOR_REPORT_LIB)" >&2; exit 3; }
DNS_SERVER="${DNS_SERVER:-172.28.0.11}"; DC_NAME="${DC_NAME:-dc.lab.surfactor.test}"
DC_ALLOWED="${DC_ALLOWED:-172.28.0.10}"; DIG_BIN="${DIG_BIN:-dig}"
check_dc_name() {
  command -v "$DIG_BIN" >/dev/null 2>&1 || { echo "dc-name-clean: no dig" >&2; return 3; }
  local out code=0
  out=$("$DIG_BIN" +short +time=3 +tries=2 "@$DNS_SERVER" "$DC_NAME" A 2>&1) || code=$?
  # dig exits 9 for no reply; any non-zero is a check that did not reach a verdict
  [ "$code" = 0 ] || { echo "dc-name-clean: resolver $DNS_SERVER gave no answer (dig exit $code)" >&2; return 3; }
  local a ok=0 extra=""
  for a in $(printf '%s\n' "$out" | grep -E '^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$'); do
    case " $DC_ALLOWED " in *" $a "*) ok=1 ;; *) extra="$extra $a" ;; esac
  done
  if [ "$ok" = 0 ] && [ -z "$extra" ]; then echo "dc-name-clean: $DNS_SERVER has no A record for $DC_NAME (NXDOMAIN/empty)" >&2; return 1; fi
  [ "$ok" = 0 ] && { echo "dc-name-clean: $DC_NAME resolves to$extra, not $DC_ALLOWED" >&2; return 1; }
  [ -n "$extra" ] && { echo "dc-name-clean: $DC_NAME also resolves to unexpected$extra" >&2; return 2; }
  echo "dc-name-clean: $DC_NAME -> $DC_ALLOWED only"; return 0
}
surfactor_check check_dc_name
