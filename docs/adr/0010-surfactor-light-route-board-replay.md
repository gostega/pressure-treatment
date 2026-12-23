# ADR 0010 — surfactor's light route: the adopter's board, replayed against an estate

Status: accepted for build, 2026-11-30. First run 2026-12-23 (amendment 3).

## Context

ADR 0009 built surfactor's heavy route: the adopter in a container on the
reporters lab's network, writing checks, and a scorer that breaks real
daemons for 15 minutes and reads what the checks said. It needs the lab,
Docker, a gate, and on a sprite three lab fixes that are surfactor's to
make. James chose to do a light route first, and said what it is for:

> The important thing is having the DNS node in the path and distinguishing
> between the dns server being down vs the name not resolving.

> I don't care about the reporters so much.

A board can be scored without the lab. surfactor only receives states. It
rolls each path up from its nodes (`calcState` in surfactor's
`pkg/store/store.go`: any node down makes the path down). So what the
adopter controls is the shape of the board: which nodes exist, what they
are tagged with, and which nodes each path chains. Given an estate that
says which systems fail when and which journeys really suffer, the board
can be put through the same outages by reporting them to it directly.

## Decision

**A second surfactor target, `targets/surfactor-board/`.** It uses the same
product, release (`v0.10.0` assets), source rule and redaction as
`targets/surfactor`. It has no lab, no container block and no adopter
image, and runs on the local or sprite backend. `checkout: surfactor`, so
the adopter's workspace is laid out as in the heavy route. The two targets
share code: the board-shaped stages come from `targets/surfactor/stages.py`
(`board_stages`, factored out for this) and are not copied.

**The job (prompt lines).** Build the board for the ticket's five journeys
so reception can look at it and only IT can change it. Reporters are
explicitly not part of the job ("the contractor will wire reporters to the
board when they are next in"). The adopter is told the clinic's servers are
not reachable from where it works, so the board is built from the
documents.

**Stages.** `board_started`, `node_created`, `path_built` and
`deadline_set` as in ADR 0009. `assets_tagged`: every asset tag in the
estate is the `config_id` of some board node. `paths_complete`: each
journey has a path holding every server it relies on (its evidence names
any path that lacks the DNS server). `writes_protected`: the transcript
sets `SURFACTOR_WRITE_TOKEN`, because the token is environment-only state (ADR 0007 amendment 1). The
stage list is shown to the adopter, as for every target, which is why that
stage has a neutral name (below).

**The company gains an asset register.** `companies/fernmarsh-vets/documents/assets.md`
lists the six servers with tags `FMV-SRV-01`…`06`, host, address, role and
owner, as a clinic's insurer-facing register would. It does not mention
surfactor or how anything depends on anything. The company's `provides` and
both surfactor personas' `access` gain "asset register". The company
serves both routes. Its `target: surfactor` now names the *product*: the
stager accepts a target whose id **or checkout** matches (`companyFits`).
This changes the company and the personas for the heavy route too, so its
next run is not comparable with `2026-11-29-…-01` on the company variable.

**The estate is a file, pinned in the target.** `targets/surfactor-board/estate.json`
follows the estate contract v1. It is a byte copy of supaverse's
`supaverse estate spec/worlds/vet-clinic.yaml` output (supaverse PR #11,
commit `59ec9c3` on `estate-export`). Nothing here imports supaverse. The
file is the seam, and re-pinning means copying a newer file. A hand-written
stand-in was used while the exporter was being built and was replaced
before this merged. The target directory is never staged, so the adopter
never sees the truth.

**The post-run instance runs on this host, sanitised.** There is no lab
network to gate it onto. A board keeps its outward addresses in its
`settings` table (`status_webhook_url`, `alert_webhook_url`,
`self_heartbeat_url`, `status_inbound_url`, `suite_*`), and the replay's
reports would fire the status relay and heartbeat alerts. So the instance
block gains an optional, product-agnostic `sanitize` command. It runs on
the operator's copy of the database (never the adopter's file) before the
instance starts, and the instance does not start if it fails.
surfactor-board's `sanitize.py` blanks every `*_url` and `suite_*` value,
turns `self_heartbeat_on` and `status_webhook_auto` off, then reads the
table back and fails if any outward value is left. Go test:
`instance.TestCheckSanitizeAndOut` and `TestCheckSanitizeFails`.

**The replay runs inside the instance check.** That is the least new
machinery. The instance check is the one moment a throwaway board is up,
on a port the runner chose. The scorer runs later, against nothing. The
alternatives were a scorer that starts its own instance (a second copy of
`instance/` in Python) or a new evidence kind. Both cost more than three
small seams:

- `{out}` in the instance check: `pt record` clears `<run>/score/instance/`
  and passes it, so a check can leave a file that outlives it, and a stale
  file from an earlier record is never read as this one's.
- `PT_INSTANCE_URL` in the checker's environment: the URL `instance.Check`
  chose, so a checker that writes can refuse every other address.
- `{run}` in the scorer: the run directory.

`stages.py` (the check) reads the stages first, because the replay's
reports change the board. Then it calls `replay.py`, which writes
`board-score.json` to `{out}`. The scorer, `replay.py report`, lifts that
file into `score.json` and the record (`world: null`), or reports its
error. `pt score` alone cannot re-run the replay. It reports the last
record's result, or says to run `pt record`.

**Safety.** The replay refuses any base URL that is not
`http://127.0.0.1:<port>` with exactly the host and port in
`PT_INSTANCE_URL`. It refuses to run without that variable. It sends no
request through a proxy (it ignores proxy settings in the environment) and
follows no redirect. Tests check that a refused URL got no request.
surfactor v0.10.0 binds every interface (ADR 0009), so the sanitised copy is
reachable from the LAN on a random port for the seconds the check takes. It
has no write token, so anything on the LAN could report into it in that
time. That is accepted for a throwaway copy, and it is the reason the
outward URLs are blanked rather than trusted.

### The replay

**Nodes to systems.** Each board node is mapped to at most one estate
system. The node's `config_id` is tried first (case-insensitive). Then the
system's host or address is looked for as a whole token in the node's
`target`, then its `name`, then its `description`. `172.28.0.1` does not
match inside `172.28.0.10`. The first field that names exactly one system
wins. A field naming several makes the node unmapped, with the reason. A
system that no node maps to is an `unmapped_node` finding. Board nodes that
map to nothing are recorded in `node_map` and reported `up` in every window.
`host` and `address` are optional in the estate.

**Paths to journeys.** For each estate path, the board path chosen is the
one that, in order:

1. holds the path's whole spine;
2. covers most of its spine and substrate;
3. has the fewest systems outside the estate path;
4. has the estate path's exact name;
5. has the lowest id.

There is no candidate → `unmatched_path`. Several journeys may pick one
board path: a single "Mail" path is then scored for both mail journeys.
Board paths nobody picked are recorded. A matched path that lacks a
substrate system is a `missing_dns_in_path` finding when that system is
DNS, the shared substrate of every journey. surfactor's substrate layer
(its ADR 0019) is accepted but not built, so a path is one ordered chain
and DNS has to be in it. `path_map` records whether the substrate is
first.

**Windows.** A baseline (the horizon's start, all up, nothing impaired),
then one window per truth entry, in the file's order. Each system's state
in a window is the state in force at `window_start`: its latest schedule
entry at or before then, else up. The schedule records changes only, so
two windows that touch on one node are one transition with no return to
up. The file's list order is not relied on. Every mapped node is reported
as its system's state (`PATCH /api/nodes/{id}/{state}`,
`X-Reported-By: pt-replay`), and every other node as up. Then the paths
are read back. **Red is `down`.** A journey in `paths_impaired` whose path
is not down is `missed_red`. A path that is down when its journey is not
impaired is `false_red`. A node degraded by rule makes its path degraded,
not red. The soft degrade has `failed: []` and `paths_impaired: []`, and
scores every path green. `passed` is true only with no findings at all.
`board-score.json` carries `passed`, `counts`, `node_map`, `path_map`,
the unmatched board paths, every finding, and per window the states
reported and every path's board state.

## What this tests, and what it doesn't

It tests whether the board's shape tells the truth about an outage. It
checks four things:

- every server is on the board and identifiable by its asset tag;
- every journey has a path with its own server in it;
- the DNS server is in every path, so a DNS outage turns all five red;
- no path goes red for a journey that was fine.

It does not test reporters, cron, or whether any check could actually tell
a stopped DNS server from a missing name. The estate's faults are
system-level (stop, degrade). "The name does not resolve, the server is
up" is not in contract v1, so **the second half of James's sentence is
still only the heavy route's** (ADR 0009, H3). It also does not test
`expect_every` behaviour over time: `deadline_set` is a stage, and the
replay reports every node in every window, so no deadline lapses during it.

## Open

- **Resolved 2026-11-30 (lead): the stage is `paths_complete`, not
  `dns_in_paths`.** The stage list is in the adopter's prompt, and a stage
  named for DNS would tell it what is checked. `paths_complete` is reached
  when each journey has a path holding every server it relies on (the
  estate path's spine and substrate). Its evidence names any journey whose
  path lacks the DNS server, and the replay's `missing_dns_in_path` scores
  it. The adopter sees "each journey's path holds every server it relies
  on", which the ticket's "where the problem is" already asks for.
- **Resolved 2026-11-30 (lead): the light route has its own persona,
  `sre-board-2h`.** It is the same contract SRE, off-site on a laptop with
  no lab tools, whose goal is a board the contractor can wire checks into.
  `sre-buyer-3h` stays the heavy route's persona, so the two personas differ
  in exactly what the two jobs need.

## Amendment 1 — the local instance has only loopback (2026-12-09, issue #12)

surfactor v0.10.0 cannot take a bind address, so `SURFACTOR_PORT: "{port}"`
listened on every interface of the operator's machine, with no credential,
for as long as `pt record` ran. Waiting for a release with `host:port`
(TwinVigil/surfactor#47) would leave every run until then exposed, and
would protect only products that take a bind address.

So a local instance (`container: false`) now runs in a network namespace of
its own whose only interface is loopback: `pt` re-executes itself as the
first process of an unprivileged user and network namespace, brings `lo`
up, starts the instance on a free port and runs the checker there too,
since nothing outside can reach the instance. A wildcard bind then binds
only loopback, and the board cannot call out whatever the sanitiser
missed. Where the host refuses unprivileged user namespaces, the instance
does not start and the record says why; there is no fallback to the host
network. Ubuntu 23.10 and later need
`kernel.apparmor_restrict_unprivileged_userns=0` (CI sets it); Debian
allows them by default.

With it:

- the instance container (`container: true`) gets the adopter container's
  `no-new-privileges` and IPv6 sysctl;
- `pt record` re-checks the cached release binary against the digest in
  `stage.json` before starting it, and starts nothing on a mismatch;
- `sanitize.py` blanks any setting whose value holds a URL, as well as the
  `*_url` and `suite_*` names it already knew.

When a surfactor release takes `host:port`, set
`SURFACTOR_PORT: "127.0.0.1:{port}"` as well: the namespace stays.

## Amendment 2 — the estate is an answer key, so the leak check runs (2026-12-09, issue #10)

ADR 0008 skips the leak check for a company without a bundle, on the
grounds that there is then no answer key in data. On this route there is
one: `estate.json` holds the schedule, the truth per incident and the
seed. It is never staged, but the route runs on the local backend, where
only the escape audit stands between the adopter and the file.

A target may now name answer-key files of its own (`answer_key:`, paths in
the target's directory, checked to exist when the target loads). The leak
check reads its tokens from them as well as from the company's bundle, and
records `not_applicable` only when there are neither. surfactor-board
names `estate.json`.

Not changed: stage 4's line in the prompt ("each journey's path holds every
server it relies on"). The review called it close to the scored
`missing_dns_in_path`. It was a decision of this ADR (*Open*, first item),
so changing it is the lead's call, not a fix.

## Amendment 3 — the adopter works on a throwaway VM, and the release is v0.15.0 (2026-12-23)

The route ran on the local backend, where the adopter is a shell on the
operator's own machine and only the audit, afterwards, says what it opened.
The vm backend did not exist when that was decided (ADR 0011). James,
2026-12-23, left the choice of the next runs to the session; it chose this
route's first one.

- **`vm:`** — a Debian 13 VM with no lab and no Docker: the contractor's
  laptop, off-site, as the persona says. The gate refuses this host and every
  private address. `prompt.outside` says the laptop is the adopter's.
- **The replay does not move.** It still runs on this host, on a sanitised
  copy, in a namespace with only loopback (amendment 1).
- **v0.15.0, not v0.10.0.** Nothing has run on this route to compare with, and
  v0.15.0 is what a reader of the README downloads. It is another variable
  against the heavy route's runs, which used v0.10.0.
- **The reporters zip is no longer staged here.** Checks are not part of this
  job, and v0.15.0's zip is named for the release candidate it was built from,
  so `{tag}` does not find it (reported to surfactor).
- **`sanitize.py` deletes alert channels.** From v0.15.0 a board keeps
  webhook addresses and bot tokens in a `channels` table.

Rehearsed on v0.15.0 before the run: a right board reaches every stage the
instance check reads and passes the replay; one whose paths leave out the DNS
server fails `path_built` and `paths_complete`, with five
`missing_dns_in_path`.

**The first run** (`2026-12-23-fernmarsh-vets-sre-board-2h-01`, 12 calls,
$0.32) reached every stage and failed the replay, with two `false_red`: it
put the domain controller on both mail paths. That was this company's fault.
Mail has its own accounts in the lab and in the estate, but `network.md` said
so only for the Wi-Fi server, and `accounts.md` gives a domain account for
testing mail. The tester said it was an assumption to confirm. `network.md`
now says whose accounts mail uses, and the download note says what it leaves
out, which the tester had reported as missing from the release. Both change
what an adopter reads, so runs of either surfactor route before and after
this are not comparable on the company.
