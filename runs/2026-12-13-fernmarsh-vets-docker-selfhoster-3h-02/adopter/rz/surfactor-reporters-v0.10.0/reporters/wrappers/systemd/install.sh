#!/usr/bin/env bash
# install.sh — install the systemd USER units for a set of surfactor reporters.
#
#   ./install.sh                 install the units and the example checks
#   ./install.sh --list          what is installed, and when each last ran
#   ./install.sh --uninstall     stop, disable and remove all of it
#
# It installs:
#   ~/.config/systemd/user/surfactor-report@.service          the template
#   ~/.config/systemd/user/surfactor-report@.timer            the template
#   ~/.config/surfactor-reporters/checks/<name>.env           one per reporter
#   ~/.local/share/surfactor-reporters/                       the scripts
#
# It does NOT write the token. That lives in
# ~/.config/surfactor-reporters/env, mode 600, created by you:
#
#     mkdir -p ~/.config/surfactor-reporters
#     umask 077
#     cat > ~/.config/surfactor-reporters/env <<'EOF'
#     SURFACTOR_URL=http://surfactor.internal:9090
#     SURFACTOR_WRITE_TOKEN=…
#     SURFACTOR_REPORTED_BY=$(hostname -s)
#     EOF
#     chmod 600 ~/.config/surfactor-reporters/env
#
# This script refuses to run without that file rather than inventing one,
# because a reporter set that silently reports nowhere is worse than no reporter
# set at all: the board shows the nodes going stale and nobody knows why.
#
# ── Editing the check list ──────────────────────────────────────────────────
#
# The CHECKS array below is the whole configuration. Each entry is
#
#     <instance-name>|<node id>|<reporter path>|<VAR=value VAR=value …>
#
# and gives you one timer. The node ids here are the ones on THIS dev instance
# and are the first thing to change on any other board — `curl -s
# $SURFACTOR_URL/api/nodes | jq '.[] | {id, name}'` lists them.

set -uo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")" || exit 3
HERE="$PWD"
REPO_REPORTERS="$(cd "$HERE/../.." && pwd)"

UNIT_DIR="$HOME/.config/systemd/user"
CONF_DIR="$HOME/.config/surfactor-reporters"
CHECK_DIR="$CONF_DIR/checks"
LIB_DIR="$HOME/.local/share/surfactor-reporters"

# Lowercased on purpose: `hostname -s` returns whatever the machine was named,
# and a board full of JDEBIAN-internal-dns beside jdebian-timer reads as two
# different reporters.
SHORTHOST=$( { hostname -s 2>/dev/null || hostname; } | tr '[:upper:]' '[:lower:]')

say()  { printf 'install: %s\n' "$*"; }
warn() { printf 'install: %s\n' "$*" >&2; }
die()  { printf 'install: %s\n' "$*" >&2; exit "${2:-3}"; }

# ── the check list ─────────────────────────────────────────────────────────
#
# name | node | reporter | environment
#
# Every one of these is a real check against something real on this host. None
# of them simulates anything — except `flapping-demo`, which says so in its own
# file and in its node's description.
CHECKS=(
  # The resolver this box actually uses for the .tlocal names, asked a question
  # it must be able to answer, with the answer named. DNS_SUBJECT=resolver: the
  # node is about this server, so its silence is that node's failure.
  "internal-dns|125|$LIB_DIR/bash/dns-answer.sh|DNS_SERVER=100.85.27.106 DNS_NAME=dev.surfactor.tlocal DNS_TYPE=A DNS_EXPECT=100.85.27.106 DNS_SUBJECT=resolver"

  # This host's real default gateway. No GATEWAY is set on purpose here — it is
  # a workstation, so the routing table is the right source; on a server, name
  # the router, or the node stops meaning one machine after a DHCP change.
  "core-router|131|$LIB_DIR/bash/gateway-reachable.sh|GATEWAY_PORT=443"

  # A real TLS endpoint on this box: traefik, serving the tailnet certificate,
  # verified against the system CA store.
  "tls-handshake|137|$LIB_DIR/bash/tls-handshake.sh|TLS_HOST=jdebian.tail9f1d0b.ts.net TLS_PORT=443"

  # Real egress on 25/tcp to a target that is always listening — the whole
  # correctness of an egress check is the choice of target (see the reporter's
  # header). EGRESS_ON_REFUSED is left at its conservative default.
  "egress-smtp|132|$LIB_DIR/bash/egress-port.sh|EGRESS_HOST=aspmx.l.google.com EGRESS_PORT=25"

  # The backup-freshness canary: the dev instance's own SQLite write-ahead log,
  # which is written every time anything reports. A harmless real file with a
  # real mtime — and see the note in the vault about what it does and does not
  # prove.
  "backup-canary|167|$LIB_DIR/bash/file-fresh.sh|FRESH_PATH=$HOME/.local/share/dev-publish/surfactor/data/surfactor.db-wal FRESH_MAX_AGE=600 FRESH_STALE_AGE=3600 FRESH_MISSING=unknown"

  # The one that is not a check. Two minutes, and its own timer drop-in below.
  "flapping-demo|178|$LIB_DIR/systemd/flapping-demo.sh|"
)

# Instances whose timer is not the default one minute: name|interval|expect_every
SLOW=(
  "flapping-demo|2min|360"
)

# ── verbs ──────────────────────────────────────────────────────────────────

cmd_install() {
    [ -r "$CONF_DIR/env" ] ||
        die "no $CONF_DIR/env — create it first (see the header); refusing to install reporters that report nowhere"

    local mode
    mode=$(stat -c %a "$CONF_DIR/env" 2>/dev/null || echo '?')
    [ "$mode" = "600" ] ||
        warn "$CONF_DIR/env is mode $mode, not 600 — it holds the write token"

    mkdir -p "$UNIT_DIR" "$CHECK_DIR" "$LIB_DIR" || die "cannot create the target directories" 1

    # Copy the reporters rather than pointing the units at a git worktree: a
    # checkout gets rebased, moved and deleted, and a timer whose ExecStart has
    # vanished fails silently every minute for ever.
    say "copying reporters to $LIB_DIR"
    rm -rf "$LIB_DIR/bash" "$LIB_DIR/python" "$LIB_DIR/systemd"
    cp -a "$REPO_REPORTERS/bash" "$LIB_DIR/bash"
    cp -a "$REPO_REPORTERS/python" "$LIB_DIR/python"
    mkdir -p "$LIB_DIR/systemd"
    cp -a "$HERE/flapping-demo.sh" "$LIB_DIR/systemd/flapping-demo.sh"
    chmod +x "$LIB_DIR"/bash/*.sh "$LIB_DIR"/python/*.py "$LIB_DIR"/systemd/*.sh 2>/dev/null || true

    say "installing the unit templates"
    cp -a "$HERE/surfactor-report@.service" "$UNIT_DIR/surfactor-report@.service"
    cp -a "$HERE/surfactor-report@.timer" "$UNIT_DIR/surfactor-report@.timer"

    local entry name node reporter env
    for entry in "${CHECKS[@]}"; do
        IFS='|' read -r name node reporter env <<<"$entry"
        say "check $name -> node $node"
        # umask so the instance file is not world-readable either: it holds no
        # token, but it does name internal hosts.
        ( umask 077
          {
            printf '# surfactor reporter instance: %s\n' "$name"
            printf '# Written by reporters/wrappers/systemd/install.sh. Edit the CHECKS\n'
            printf '# array there rather than this file, or the next install overwrites it.\n'
            printf 'SURFACTOR_NODE=%s\n' "$node"
            printf 'SURFACTOR_REPORTER=%s\n' "$reporter"
            # Overrides the shared SURFACTOR_REPORTED_BY, because this file is
            # the SECOND EnvironmentFile the unit reads. One name per timer, not
            # one per host: X-Reported-By is what makes a contested node
            # diagnosable (CONTRACT.md §One node, one reporter), and six timers
            # all calling themselves "jdebian" would make two of them fighting
            # over a node completely invisible.
            printf 'SURFACTOR_REPORTED_BY=%s-%s\n' "$SHORTHOST" "$name"
            local kv
            for kv in $env; do printf '%s\n' "$kv"; done
          } > "$CHECK_DIR/$name.env" )
    done

    # Per-instance intervals, as drop-ins on the template timer.
    local sname interval expect
    for entry in "${SLOW[@]}"; do
        IFS='|' read -r sname interval expect <<<"$entry"
        mkdir -p "$UNIT_DIR/surfactor-report@$sname.timer.d"
        printf '# Written by install.sh: this instance ticks slower than the template.\n[Timer]\nOnUnitActiveSec=%s\n' \
            "$interval" > "$UNIT_DIR/surfactor-report@$sname.timer.d/interval.conf"
        say "check $sname ticks every $interval"
    done

    systemctl --user daemon-reload || die "systemctl --user daemon-reload failed" 1

    for entry in "${CHECKS[@]}"; do
        IFS='|' read -r name node reporter env <<<"$entry"
        systemctl --user enable --now "surfactor-report@$name.timer" >/dev/null 2>&1 ||
            warn "could not enable surfactor-report@$name.timer"
    done

    say "setting expect_every on each node — the half a timer cannot do for you"
    set_expect_every

    if ! loginctl show-user "$USER" -p Linger 2>/dev/null | grep -q 'Linger=yes'; then
        warn "linger is OFF: these timers stop when your session ends."
        warn "  loginctl enable-linger $USER   (needs sudo on some systems)"
    fi

    say "installed. ./install.sh --list"
}

# expect_every is the other half of a schedule and lives on the NODE. Without
# it a dead timer leaves a green lamp lit by nothing — the failure monitoring
# exists to prevent, arriving through the monitoring.
set_expect_every() {
    # The token comes from the env file, into this shell, and goes out in a
    # header. It is never an argument: `ps` shows arguments.
    set -a
    # shellcheck source=/dev/null
    . "$CONF_DIR/env"
    set +a
    [ -n "${SURFACTOR_URL:-}" ] || { warn "no SURFACTOR_URL in $CONF_DIR/env"; return 1; }

    local -a auth=()
    [ -n "${SURFACTOR_WRITE_TOKEN:-}" ] &&
        auth=(-H "Authorization: Bearer $SURFACTOR_WRITE_TOKEN")

    local entry name node reporter env every code
    for entry in "${CHECKS[@]}"; do
        IFS='|' read -r name node reporter env <<<"$entry"
        every=180
        local s sname interval expect
        for s in "${SLOW[@]}"; do
            IFS='|' read -r sname interval expect <<<"$s"
            [ "$sname" = "$name" ] && every="$expect"
        done
        code=$(curl -sS -o /dev/null -w '%{http_code}' -X PATCH \
                 -H 'Content-Type: application/json' "${auth[@]}" \
                 -d "{\"expect_every\": $every}" \
                 "${SURFACTOR_URL%/}/api/nodes/$node" 2>/dev/null)
        if [ "$code" = "200" ]; then
            say "  node $node expect_every=$every"
        else
            warn "  node $node expect_every=$every refused with HTTP ${code:-no answer}"
        fi
    done
}

cmd_list() {
    printf '%-24s  %-6s  %s\n' "INSTANCE" "NODE" "LAST RESULT"
    printf '%-24s  %-6s  %s\n' "------------------------" "------" "-----------"
    local entry name node reporter env res
    for entry in "${CHECKS[@]}"; do
        IFS='|' read -r name node reporter env <<<"$entry"
        res=$(systemctl --user show -p Result -p ExecMainStatus -p ActiveState \
                "surfactor-report@$name.service" 2>/dev/null | tr '\n' ' ')
        printf '%-24s  %-6s  %s\n' "$name" "$node" "${res:-not installed}"
    done
    echo
    systemctl --user list-timers 'surfactor-report@*' --no-pager 2>/dev/null
}

cmd_uninstall() {
    local entry name node reporter env
    for entry in "${CHECKS[@]}"; do
        IFS='|' read -r name node reporter env <<<"$entry"
        systemctl --user disable --now "surfactor-report@$name.timer" >/dev/null 2>&1
        rm -f "$CHECK_DIR/$name.env"
        rm -rf "$UNIT_DIR/surfactor-report@$name.timer.d"
    done
    rm -f "$UNIT_DIR/surfactor-report@.service" "$UNIT_DIR/surfactor-report@.timer"
    systemctl --user daemon-reload
    say "removed. $CONF_DIR/env and $LIB_DIR are left alone — delete them by hand."
    say "the nodes keep their expect_every, so they will go stale and then grey."
    say "that is correct: the reporters really have stopped."
}

case "${1:-}" in
    ""|--install) cmd_install ;;
    --list)       cmd_list ;;
    --uninstall)  cmd_uninstall ;;
    -h|--help)    sed -n '2,40p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//' ;;
    *)            die "unknown option '$1' — try --help" ;;
esac
