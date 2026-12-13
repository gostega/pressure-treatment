#!/usr/bin/env bash
# http-content.sh — "is this page actually serving the right thing?"
#
# Not "does it answer 200". A web application whose database connection has
# gone, whose session store is empty, or whose deployment half-finished will
# very often return a perfectly cheerful 200 containing an error page, a login
# form nobody asked for, or the default nginx welcome. Every status-code
# monitor on the market calls that healthy. This reporter checks the status
# code AND a string that only appears when the thing is really working.
#
#   Demo-seed node: "nginx serving" (Webmail UI, stop 4)
#   Schedule:       every 60 s          expect_every: 180
#
# Usage:
#   HTTP_EXPECT_STRING='Sign in to Webmail' \
#     ./http-content.sh https://webmail.corp.example/login
#
# ── Choose the string carefully; it is half the check ───────────────────────
#
# The string is the claim. Pick something that is only present when the
# application has actually done its work — a value rendered from the database,
# a build identifier, the title of a page that requires a working session store.
# A string from the static template will be there when everything behind it is
# on fire, and then this reporter is an expensive status-code check.
#
# The best answer, if you own the application: give it a /health endpoint that
# says something specific, and look for that. The lab's nginx does exactly
# this — `surfactor-lab: nginx serving` — and the reporter looks for the
# sentence, not for the 200.
#
# ── What it can conclude ────────────────────────────────────────────────────
#
#   up        the expected status, and the expected string in the body.
#   degraded  the expected status, and the string is NOT there. The server is
#             up, serving, and serving the wrong thing. That is the case this
#             file exists for, and amber is the honest colour: something is
#             going wrong that will take the path down, and it is not an
#             outage yet.
#   down      5xx, or a status other than the one expected (404 for a page
#             that must exist, a redirect to a login you did not ask for), or
#             an empty reply, or a TLS certificate that will not verify. All
#             of those are the server answering, and answering wrongly.
#   unknown   the name will not resolve, the connection was refused or never
#             established, the request timed out, or curl is missing. We never
#             got an answer, so we have none.
#
# ── The two boundaries worth stating ────────────────────────────────────────
#
# A REFUSED CONNECTION IS `unknown`, an EMPTY REPLY IS `down`. The difference:
# a refusal exercised nothing of the web server (and it is the TCP-port node's
# question — give that its own lamp and a dead host reads red there and grey
# here), while an empty reply means it accepted our request and then failed to
# answer it, which is the web server failing at its job.
#
# A CERTIFICATE THAT WILL NOT VERIFY IS `down`. A browser would show a wall
# instead of the page, so the service is unusable and saying so is not a false
# positive. It does mean this reporter goes red if YOUR trust store rots, so on
# an internal PKI set HTTP_CA to the bundle rather than letting it drift — and
# if you would rather the expiry be its own lamp, that is a separate node and a
# separate check.
#
# ── Environment ─────────────────────────────────────────────────────────────
#
#   HTTP_URL             required   the URL (or pass it as $1)
#   HTTP_EXPECT_STRING   required   the string that must be in the body
#   HTTP_EXPECT_STATUS   200        the status code that must come back
#   HTTP_TIMEOUT         10         seconds for the whole request
#   HTTP_CA              unset      CA bundle to verify against (internal PKI)
#   HTTP_INSECURE        unset      1 to skip verification — say why in the
#                                   node's description if you use it
#   HTTP_HOST_HEADER     unset      Host: to send, for hitting one member of a
#                                   pool by address
#   HTTP_BASIC_USER      unset      HTTP basic auth user
#   HTTP_BASIC_PASSWORD  unset      its password — environment only, never argv
#   HTTP_MAX_BYTES       262144     how much body to read before giving up
#   CURL_BIN             curl       path to curl, for a cron PATH that has none
#
#   plus the reporter's own SURFACTOR_* variables — see ../CONTRACT.md.
#
# The basic-auth credential goes to curl through a config file in a mode-700
# temp dir (`-K <file>`), not through `-u user:pass`, because argv is visible in
# `ps` to every user on the box (CONTRACT.md §Secrets). Same trick as
# ldap-bind.sh's `-y` and radius-auth.sh's `-S`. The body is written to a private temp
# file and never echoed in full: an error page can contain a session id, and a
# reporter's stdout ends up in cron mail and in journald.
#
# crontab:
#   * * * * * . /etc/surfactor.env && /opt/surfactor/reporters/bash/http-content.sh || true

set -u
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/report.sh"

HTTP_URL="${1:-${HTTP_URL:-}}"
HTTP_EXPECT_STRING="${HTTP_EXPECT_STRING:-}"
HTTP_EXPECT_STATUS="${HTTP_EXPECT_STATUS:-200}"
HTTP_TIMEOUT="${HTTP_TIMEOUT:-10}"
HTTP_CA="${HTTP_CA:-}"
HTTP_INSECURE="${HTTP_INSECURE:-}"
HTTP_HOST_HEADER="${HTTP_HOST_HEADER:-}"
HTTP_BASIC_USER="${HTTP_BASIC_USER:-}"
HTTP_BASIC_PASSWORD="${HTTP_BASIC_PASSWORD:-}"
HTTP_MAX_BYTES="${HTTP_MAX_BYTES:-262144}"
CURL_BIN="${CURL_BIN:-curl}"

# The check. Exit 0 up / 1 down / 2 degraded / 3 unknown — nothing else means
# anything, and anything else is treated as `unknown` by report.sh.
check_http_content() {
    if [ -z "$HTTP_URL" ] || [ -z "$HTTP_EXPECT_STRING" ]; then
        echo "http-content: usage: HTTP_EXPECT_STRING='…' $0 URL" >&2
        return 3    # could not check: we were not told what counts as working
    fi
    if ! command -v "$CURL_BIN" >/dev/null 2>&1; then
        echo "http-content: no curl; set CURL_BIN if it is off PATH" >&2
        return 3    # could not check: the probe itself is not installed
    fi

    local dir
    dir=$(umask 077 && mktemp -d) || {
        echo "http-content: cannot create a private temp dir for the response body" >&2
        return 3    # could not check: nowhere private to put the body
    }

    local code=0
    http_content_attempt "$dir" || code=$?
    rm -rf -- "$dir"
    return "$code"
}

# Split out only so the body file is removed on every path out.
http_content_attempt() {
    local dir="$1"
    local body="$dir/body"

    local -a args=(-sS --max-time "$HTTP_TIMEOUT" --max-filesize "$HTTP_MAX_BYTES"
                   -o "$body" -w '%{http_code}')
    [ -n "$HTTP_CA" ]          && args+=(--cacert "$HTTP_CA")
    [ -n "$HTTP_INSECURE" ]    && args+=(--insecure)
    [ -n "$HTTP_HOST_HEADER" ] && args+=(-H "Host: $HTTP_HOST_HEADER")

    # The credential goes in through a curl config file, never in argv.
    if [ -n "$HTTP_BASIC_USER" ]; then
        printf 'user = "%s:%s"\n' "$HTTP_BASIC_USER" "$HTTP_BASIC_PASSWORD" > "$dir/curlrc"
        args+=(-K "$dir/curlrc")
    fi

    local status rc=0
    status=$("$CURL_BIN" "${args[@]}" "$HTTP_URL" 2>"$dir/err" </dev/null) || rc=$?

    if [ "$rc" -ne 0 ]; then
        # curl's FIRST stderr line is `curl: (60) SSL certificate problem: …`;
        # the lines after it are a paragraph of advice, and `tail -1` of that
        # puts "how to fix it, please visit the webpage mentioned above." in the
        # note beside a red row, which explains nothing to anybody.
        http_content_curl_error "$rc" "$(head -1 "$dir/err" 2>/dev/null)"
        return $?
    fi

    if [ "$status" != "$HTTP_EXPECT_STATUS" ]; then
        case "$status" in
            5*) echo "http-content: $HTTP_URL answered $status" >&2 ;;
            *)  echo "http-content: $HTTP_URL answered $status, expected $HTTP_EXPECT_STATUS" >&2 ;;
        esac
        return 1    # down: it answered, and the answer was wrong
    fi

    # `grep -F`: the expected string is a literal, and a regex metacharacter in
    # somebody's page title should not quietly change what is being matched.
    if grep -qF -- "$HTTP_EXPECT_STRING" "$body"; then
        echo "http-content: $HTTP_URL answered $status and contains the expected content"
        return 0    # up
    fi

    # Answering, and serving the wrong thing. The body is NOT printed: an error
    # page routinely carries a session id or an internal host name, and this
    # output goes to cron mail and journald. Its size is enough to tell a
    # blank page from a wrong one.
    echo "http-content: $HTTP_URL answered $status but the body ($(wc -c <"$body") bytes) does not contain the expected content" >&2
    return 2        # degraded: up, serving, serving the wrong thing
}

# curl's exit codes, sorted into "the server answered wrongly" and "we never
# got an answer". Anything not listed is unknown, which is the safe half.
#
# Observed in reporters/lab on 2026-09-07, and worth knowing before you trust
# code 6 to catch it: with the resolver STOPPED rather than answering NXDOMAIN,
# curl does not return 6 ("could not resolve host") — getaddrinfo hangs and curl
# returns 28, the timeout. Both are `unknown` here, which is why this reporter
# needs no separate resolve step (check-tcp-port.sh does, because its own
# failure would otherwise be indistinguishable from a refused port).
http_content_curl_error() {
    local rc="$1" msg="$2"
    case "$rc" in
        6)  echo "http-content: cannot resolve the host in $HTTP_URL" >&2; return 3 ;;
        7)  echo "http-content: connection refused or unreachable — that is the TCP node's question, not this one" >&2; return 3 ;;
        28) echo "http-content: no complete answer within ${HTTP_TIMEOUT}s" >&2; return 3 ;;
        35|51|60|58|59|66|77|83)
            echo "http-content: TLS failed — $msg" >&2
            return 1 ;;    # down: it presented something a browser would refuse
        52) echo "http-content: empty reply — it accepted the request and answered nothing" >&2
            return 1 ;;    # down: the web server failed at its job
        63) echo "http-content: the body exceeded HTTP_MAX_BYTES=$HTTP_MAX_BYTES before we could match" >&2
            return 3 ;;    # could not check: raise the limit
        *)  echo "http-content: curl exit $rc — $msg" >&2; return 3 ;;
    esac
}

surfactor_check check_http_content
