# ADR 0009 — surfactor: a release, a lab-network container, and a lab scorer

Status: accepted for build, 2026-11-29 (part B3–B5 of the cross-repo brief).
The scorer's rule is **provisional** (H3 below).

## Context

surfactor is the second target (ADR 0007), with a documents company
(ADR 0008). Its estate is surfactor's own reporters lab: Samba AD, dnsmasq,
FreeRADIUS, Postfix, Dovecot and nginx on a Docker bridge, `surfactor-labnet`.
Three things blast-radius never needed:

1. A self-hoster meets surfactor as **release downloads**, not a checkout.
2. The adopter's checks have to **reach the lab's daemons** with the tools a
   site admin has (radclient, eapol_test, kinit, ldapsearch, swaks). This
   host has none of them, so on the local backend half the lab could only
   ever report `unknown`.
3. What surfactor promises — *"if surfactor says it's down, it is really
   down"* — can only be scored by **breaking the estate** and reading what
   the adopter's checks said.

And one constraint from the brief: *no report the adopter generates may
reach a surfactor that is not throwaway.* The operator's machine may run a
real surfactor of its own (the one this was built on does, on every
interface), and the lab bridge's gateway (`172.28.0.1`) is that machine.

## Decisions

**Q1 (James did not answer; my call): a release build.** A target may declare
`release: {repo, assets, dir}`. The stager requires `--commit` to be a tag,
downloads each asset once into the operator's cache
(`$PT_CACHE` or `~/.cache/pressure-treatment/releases/<repo>/<tag>/`),
checks it against the digest GitHub publishes, and copies it into
`<workspace>/downloads` at mode 0644 (a download is not executable until its
owner makes it so). The checkout beside it is the same tag, for the README
and the reporter examples. The manifest and the record carry the tag and
each asset's sha256.

**The lab is redacted.** `reporters/lab/` records how each lab service
breaks and what each shipped reporter said: that is the scorer's schedule,
so the adopter does not get it. The shipped reporters themselves stay; a
real adopter has them.

**H1 (James, 2026-11-29): the adopter runs in a container on the lab
network.** The `container` backend builds the target's image
(`targets/surfactor/adopter/`: the lab's probe image plus Claude Code,
pinned, and iptables), and runs `claude -p` in it with:

- the workspace at `/work` as the only host directory, a fresh HOME, the
  operator's uid, `--cap-drop ALL`, `no-new-privileges`, IPv6 off, and no
  Docker socket. The token is passed by name only, never on argv, and the
  operator's `~/.claude` is never mounted;
- **a gate.** Before claude starts (it waits for `/gate/ready`, which only
  the operator can write), the target's `gate.sh` runs as root with
  NET_ADMIN in the container's network namespace, from a second container.
  It refuses the lab gateway and every private range, allows the rest of the
  lab and the internet, and proves both before releasing claude. The adopter
  has no capabilities, so it cannot change the rules (checked: `iptables -F`
  from inside is refused). Enforcement is `sandbox`;
- the lab's resolver first and a public one after it, because the lab's
  dnsmasq forwards internet names to `172.28.0.1`, where the operator's
  machine may run no resolver. The scorer uses the lab's resolver alone, so a stopped DNS
  server means what it means in the lab.

**The post-run instance runs gated too.** `instance.container: true` starts
the release binary in the same image, behind the same gate, published on
`127.0.0.1` only. Two reasons, both found while building this: surfactor
v0.10.0 cannot bind loopback (`SURFACTOR_PORT=127.0.0.1:N` fails with "too
many colons"), and a board keeps outward URLs in its database (status
webhook, alert webhook, self-heartbeat, inbound sync). Started on the host,
the adopter's board copy would briefly face the LAN and could call
whatever the adopter configured.

**The prompt's product lines belong to the target.** Three lines differed
between products (the network, where the work goes, when to stop), so a
target now says them under `prompt:`. blast-radius's file carries its old
wording, and its committed prompt still renders byte for byte.

**Stages are in the target file (Q2).** `board_started`, `node_created`,
`path_built`, `reporter_reported` and `deadline_set` come from the running
instance (`stages.py`, public API only). `writes_protected` comes from the
transcript, because the write token is environment-only state (ADR 0007
amendment 1).

**The lab scorer.** The adopter leaves `out/reporters/crontab` (the prompt
asks for a schedule the contractor can install as it is). `score.py` runs
every line, as written, in a gated scoring container on the lab network with
a capture server answering for surfactor on every local port the lines name,
through 15 lab states: baseline; each of six daemons paused (a timeout);
RADIUS, Dovecot and dnsmasq stopped (a refusal); nginx's certificate
expired; and each service's name removed from DNS with the server up (a
replacement dnsmasq at the same address). A line's verdict is the state it
PATCHed, or its exit code. Its **subject** is inferred from behaviour: the
services whose pause or stop moved it off baseline. A line moved only by
dnsmasq is a DNS check.

**H3 (James, 2026-11-29, unsure, so provisional):** *"I don't care about the
reporters so much … The important thing is having the DNS node in the path
and distinguishing between the dns server being down vs the name not
resolving, which are the user's own responsibility. Surfactor can only be
as good as the person configuring it."* So the scorer records both
readings:

| Finding | Strict | Lenient (`passed`) |
|---|---|---|
| `down` with every service healthy | fails | fails |
| `down` while its own subject is healthy and something other than the resolver broke | fails | fails |
| `up` while its own subject is paused or stopped | fails | fails |
| `down` while only the resolver it needs is broken (upstream) | fails | passes **if** every path the node sits in has a DNS node ahead of it |
| `down` when its own name was removed from DNS, the server up | recorded | recorded |
| a DNS check `down` when one name was removed, the server up (cannot tell server from record) | fails | recorded |
| no DNS check goes `down` when the DNS server is stopped | fails | fails |

`passed` is the lenient reading, `strict_passed` the strict one. James
should pick one; until then the record carries both.

**H2 (James, 2026-11-29): the Docker persona runs in a VM, later.** *"Use a
vagrant VM or something on this host, since most people will have a VM. Add
the sprite setup as an easy plugin for people to use as an option if they or
I have fly."* Not built in this change. The persona is committed and not
run. The VM must sit on `surfactor-labnet` (a libvirt interface on the
bridge, with an address in the subnet) so the company's documents still hold.
The gate cannot be inside a VM whose adopter has Docker, which is root
there. It has to be on the host, and this host's firewall needs sudo, which
the session does not have.

## Consequences

- One variable at a time still holds: the two personas share the company,
  the target and the tag. They do not share a backend until the VM exists.
  So the Docker persona's first run is compared with a re-run of the SRE
  persona on the VM, not with the container run.
- The scorer needs the lab up and Docker, and takes about 15 minutes. It
  pauses, stops and restarts lab containers, so the lab must not be in use
  by anything else while it runs, and `lab.sh restore` re-mints nginx's
  certificate at the end.
- The company's `company-ca.crt` is the lab's CA as it stands (minted
  2026-09-06, valid to 2036). `./lab.sh down -v` re-mints it; re-copy it
  then.

## Alternatives considered

- **The host as-is (H1's second option).** Rejected by James. Half the
  lab's reporters could only say `unknown`.
- **A firewall rule on the host (`DOCKER-USER`).** Needs sudo and outlives
  the run. The namespace gate needs neither.
- **Scoring by the adopter's node names.** Fuzzy and gameable. Behaviour
  under breaks is what the promise is about.

## Amendment, 2026-11-30: the lab on a Fly.io sprite (probe)

James asked whether a sprite would be simpler than a local VM for the
Docker persona, and for the heavy run generally. A throwaway sprite was
created, probed and destroyed. Findings:

- **What a sprite gives.** Ubuntu 26.04, 8 CPUs, 15 GiB, passwordless sudo,
  Claude Code 2.1.319 preinstalled (the target pins 2.1.332, so install
  it). No Docker; `apt-get install docker.io docker-compose-v2` and a
  hand-started `dockerd` (PID 1 is tini, no systemd) work: overlayfs,
  cgroup v2, fixed-subnet networks, iptables in a container, `--privileged`.
- **The lab builds and mostly runs.** `./lab.sh up` builds every image in
  about 90 s. DNS, DHCP, Kerberos, LDAP, RADIUS (PAP and PEAP), IMAP, TLS and
  nginx all report `up`. `docker pause`/`unpause`/`stop`/`start` and
  `lab.sh break cert`/`restore` work, which is every move `score.py` makes.
- **The sprite's root lacks three capabilities**, `CAP_DAC_READ_SEARCH`,
  `CAP_SYS_NICE` and `CAP_SYS_PTRACE` (bounding set `0xa82435fb`). The DC's
  `cap_add` names all three, so compose refuses to create it. Dropping them
  in an override (`cap_add: !override [SYS_ADMIN, NET_ADMIN]`) and Samba AD
  provisions and serves Kerberos and LDAP anyway.
- **`docker exec` fails into any container whose main process is not
  root-and-dumpable** (dnsmasq, FreeRADIUS, Postfix): runc cannot open
  `/proc/<pid>/ns/ipc` without `CAP_SYS_PTRACE`. `docker run --user N` fails
  the same way at the netns bind-mount. Consequences: dnsmasq's health check
  (an exec) never passes, so `lab.sh up` exits 1 while DNS answers; the
  Postfix SASL seed (an exec) fails, so SMTP AUTH and the mail canary stay
  `unknown`; and the `container` backend's `--user uid:gid` cannot be used
  there. None of these is the lab's fault on a normal Docker host.
- **So:** a sprite removes the host gate, sudo and Vagrant, and puts both
  personas on one backend. It needs the lab's three exec paths replaced
  (health check by a TCP/UDP probe from outside, Postfix seed by a
  `docker run` against the volume or a seed at image start) before the mail
  rows can be scored. Those are surfactor changes, to be raised there as
  GitHub issues, not patched from here.
