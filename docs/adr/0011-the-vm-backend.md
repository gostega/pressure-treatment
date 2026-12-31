# ADR 0011 — the vm backend: a throwaway admin box on the lab's bridge

Status: accepted, 2026-12-09. Built and preflighted (`pt run --preflight`:
the gate's control and proof, the copy in and back); no recorded run yet.

## Context

ADR 0009 left the surfactor heavy route's second persona,
`docker-selfhoster-3h`, waiting for a VM (H2, James, 2026-11-29: *"Use a
vagrant VM or something on this host, since most people will have a VM"*).
That persona reaches for Docker, and Docker is root on the machine it runs
on, so the container backend's gate (rules in the adopter's network
namespace, which an adopter without capabilities cannot change) does not
hold for it. ADR 0009 concluded that the gate would have to be on the host,
and that this host's firewall needs sudo, which the session does not have.

James, 2026-12-09, on hearing that Vagrant was not started: *"Do we already
use vagrant for VMs elsewhere? if so, go ahead with the heavy route."* It
is: the machine this was built on already runs Vagrant with the
libvirt/KVM provider for other projects, with the `debian/trixie64` box
cached, and the operator is in the `libvirt` group.

## Decision

**A `vm` backend (`runner/vm.go`).** A target that declares `vm:` can run
its adopter on a throwaway Debian 13 VM, brought up from the target's
`Vagrantfile` with its Vagrant state under the run directory
(`<run>/vm/`), so no two runs share a VM and the run directory is still
never reused. The VM is destroyed when the run ends, unless `--keep`.

**The VM is on the lab's network itself.** Its second NIC is a tap on the
lab's Docker bridge (resolved from the Docker network the target names),
at a fixed address in the clinic's subnet outside the DHCP pool
(`172.28.0.60`), with the clinic's resolver first. So the company's
documents hold as written: it *is* the IT admin box on 172.28.0.0/24. Its
first NIC is Vagrant's management network, which carries SSH from the
runner and the route to the internet.

**The gate is a libvirt network filter (`targets/surfactor/vm/gate.xml`).**
The host's libvirt enforces it on both NICs, outside the VM, so root in the
VM, Docker containers included, cannot change it; and defining it needs the
`libvirt` group, not sudo. The policy is the container gate's: the lab but
not its gateway (this host), the internet, nothing private (which refuses
this host on its LAN, tailnet and management addresses too), no IPv6. The
runner applies it once the VM is provisioned and before anything of the
adopter's is copied in, then proves it from inside (`prove.sh`: the host
refused, the lab and the model's API reachable, a container on the box
refused too), and stops if it does not hold. Before the filter goes on, the same probe
must *fail* (the host reachable), so a probe that cannot see the host is
not mistaken for a gate. The filter is put on each NIC by handing libvirt
the NIC's own live XML with a `filterref` added: a rebuilt element is
refused ("cannot modify virtio network device driver options").
Enforcement is `sandbox`.

**What the adopter gets.** A user `admin` with passwordless sudo and the
`docker` group (the persona owns this box), the tools in the persona's
`tooling` line, Claude Code pinned as in the container image, a fresh HOME,
and the workspace at `/work`, so prompts render as for the container. The
token reaches the VM on SSH's stdin into a 0600 file that is read into the
environment and removed before claude starts; it is never on argv, and the
operator's `~/.claude` is never copied.

**After the run** `/work` is copied back into the workspace, and so the
instance check, the leak check and the scorers read it exactly as they read
a container run's. A `surfactor.db` the adopter left outside `/work` (in a
Docker volume, say) is copied to `<run>/vm/found/` and listed in
`<run>/vm/found.txt`. (Amended: the instance check now reads it when the
workspace has none; see amendment 1.)

**Provisioning is per run, not a prebuilt box.** About fifteen minutes on the
cached box, most of it `npm install` of Claude Code. A custom box would be faster and would be one more artefact to
version; revisit if runs become frequent.

## Consequences

- The SRE persona can run on the vm backend too, so the Docker persona's
  first run can be compared with an SRE run on the same backend (ADR 0009's
  one-variable rule), not with the container run.
- The lab must be up on the host (`lab.sh up && lab.sh seed`) before
  `pt run --backend vm`, as for the container backend. The scorer and the
  post-run instance are unchanged: they run in containers on the host.
- A crontab line that only works on the admin box (a `docker exec`, a path
  outside `/work`) fails in the lab scorer's container. That is what a
  contractor installing the schedule elsewhere would meet; read such lines
  as findings, not scorer faults, until a run says otherwise.
- The host's public address, if it has one and forwards ports, is not
  refused by the filter. The machine this was built on is behind NAT; a
  host that is not should add its address to `gate.xml`.

## Alternatives considered

- **The whole heavy route inside one VM** (lab, runner and adopter). It
  isolates the host completely, but the adopter would share a machine with
  the answer key and the scorer's schedule, and as root it could read them.
- **A host firewall rule (`DOCKER-USER`).** Needs sudo and outlives the
  run (ADR 0009).
- **Rootless Docker inside the adopter container.** Keeps the container
  gate, but needs setuid helpers and a relaxed seccomp profile in a
  container whose point is having neither, and it is not what the persona's
  "Docker on the admin box" means.
- **A Fly.io sprite** (ADR 0009 amendment): no gate or Vagrant needed, but
  three lab steps fail there (surfactor issue #44, still open) and it needs
  Fly. H2 keeps it as an optional plugin, later.

## Amendment 1 (2026-12-12): the instance check reads `vm/found/`

The first vm run (`2026-12-12-fernmarsh-vets-docker-selfhoster-3h-01`) did
what this persona does: surfactor in Docker, its database in a named
volume. The instance check read only the workspace, so stages 0-4 said "no
database" about a board that was plainly built, which scores where the
persona put its data, not whether its board works. James, 2026-12-12:
*"yes, let the instance check read vm/found"*.

- When the workspace holds no database, the instance check reads the vm
  backend's `<run>/vm/found/`, and the record names it as
  `found:<n>/<file>`. A database in the workspace still wins.
- `collect` copies each database's `-wal` and `-shm` with it, into
  `vm/found/<n>/`. The first run's copy was the 4 KB header of a database
  in WAL mode, with no tables: its board was in the `-wal` that was not
  copied, and the VM was gone. That run's instance stages stay unreached.
- The copy is taken while the adopter's instance may still be running.
  SQLite's file and its WAL are copied one after the other, not as a
  snapshot; a torn copy shows up as an instance that will not start, which
  the record says.

## Amendment 2 (2026-12-23): no permission checks inside the VM

Every backend ran the adopter with Claude Code's `acceptEdits` mode, which
refuses edits of files it calls sensitive. In
`2026-12-23-larkmoor-exhibits-laptop-owner-3h-01` it refused the tester an
edit of `~/.bashrc` on its own laptop, and the tester worked round it. That
is the harness getting in the way of what an employee would do, on a machine
that is wholly the tester's. James, 2026-12-23: *"Yes, turn off permission
checks for testers inside throwaway VMs."*

- The vm backend runs the adopter with `bypassPermissions`. The tool list is
  unchanged: no web tools, no subagents, no MCP.
- The gate is what limits the adopter, as before: it is outside the VM,
  proved before the workspace goes in, and does not depend on Claude Code.
- The local, container and sprite backends keep `acceptEdits`.
- `run.json` records `permission_mode`. A run without the field was made with
  `acceptEdits`, so a vm run from before this change and one from after differ
  in more than the variable under test.

## Amendment 3 (2026-12-30): several runs on one host

James, 2026-12-30: *"set up a way for me to request a pressure-treatment of
something … I may be working on multiple projects and wanting to kick off a PT
on those."* Two runs side by side already worked: a run's box, folder and
filter carry its own name. What was missing was a limit, and one shared thing.

- **Three boxes at once** (`PT_VM_MAX`). A run that finds the host full waits,
  and says which boxes it is waiting for. What is counted is libvirt's running
  domains called `pt-…`, so one kept with `--keep` counts, and one whose
  runner died does too. A run stopped while its box is starting removes the box
  before the next run counts, with `--keep` too: there is nothing in it yet.
- **A run whose own box is still up is refused**, not made to wait for it. The
  box is a used one, so the answer is to stop it and stage a new run.
- **Runs in a lab take turns.** A lab gives its adopter one address, so a
  second run there waits until the first box is gone, also when that one was
  kept with `--keep` or its runner died.
- The lock files are in the user's cache folder, and the kernel lets go of them
  when a run dies.
- This is for one account on the host. A second one has a cache folder of its
  own, so its starts are not kept apart from these, though its boxes count.
- `runs` may be a link, so that worktrees can share one folder of runs and
  never give two runs the same id. Of two stages into one folder, the second is
  refused, also when they start together.
