# ADR 0012 — removable media on the vm backend, and a check with no product

Status: accepted, 2026-12-19 (James: *"you may use a vm and give it various
fake USB media, or mount various volumes in a docker container and tell the
tester just to pretend they're removable USB media, or whatever you think is
best"*). Built; preflighted; no recorded run yet.

## Context

code-pantry, the third target, keeps a shelf of software and a ledger of
where each copy is, across **media**: drives that are plugged in and taken
away. A medium is a path carrying a `.code-pantry-target` marker; whether it
is attached is whether the marker is at its remembered path, and noticing an
attach is the OS's job (code-pantry ADR 0009, a udev rule). Its README's
survival surface is a self-contained HTML index on the drive itself.

Three ways to give an adopter drives:

1. **Docker volumes, and a prompt saying "pretend they are USB sticks".**
   No real capacity, no filesystem a shop would sell (FAT32's 4 GB file
   limit, exFAT, no Unix permissions), no `lsblk` or label, nothing to
   unplug. And the prompt itself would tell the adopter it is a test.
2. **A sprite.** No block devices to attach.
3. **Disks on the VM's USB bus.** The vm backend (ADR 0011) already gives
   the adopter a whole Debian machine behind a host-enforced gate; libvirt
   attaches a raw volume as a USB mass-storage device that the guest sees
   as a real one: a serial, `lsblk` model and label, a real filesystem of a
   real size, and a disk that can be detached live.

## Decision

**Option 3.** A target's `vm:` block takes `media:` (id, label, size,
`vfat` | `exfat` | `ext4`, bus `usb` by default). After the gate holds and
before the workspace goes in, the runner (`runner/media.go`) makes each
medium a raw volume in libvirt's `default` pool, attaches it live with the
serial `pt-<id>`, gives it one MBR partition of the type a shop uses,
formats it with its label, and mounts it at `/media/admin/<LABEL>` with the
adopter's ownership, as a desktop's automounter would. Nothing in the
prompt says they are virtual. The volumes are deleted with the box.

**What comes back.** After the run, each medium is found by its serial
(wherever the adopter left it mounted, or mounted read-only if it was
unmounted) and `<run>/vm/media/<id>/` gets `medium.txt` (partition, fs,
label, mount), `files.tsv` (every file, its size and time), and `files/`:
the files the target names in `media_keep`, under 5 MB each. The
existing `collect` (ADR 0011 amendment 1) is generalised from one database
name to the target's list, so a pantry kept outside `/work` comes back too.

**No lab.** `network` and `address` are now optional together: without
them the VM has its management NIC only, and the gate (the target's own
`gate.xml` and `prove.sh`) refuses every private range, this host and the
management network's gateway included, and lets the internet through.

**A check with no product.** An `instance:` block with no `binary` runs its
`check` with `{workspace}` and `{found}` (the run's `vm/found`, beside
which `vm/media` lies) and starts nothing. code-pantry's checker reads the
ledger and the drives itself.

**Reach.** A target's `prompt.outside` names what beyond the workspace is
the adopter's as well, and lets it reach GitHub for the product's own use
(code-pantry's `sync` mirrors git repositories) while it still files
nothing there. Empty, the prompt is byte-identical to before.

**Records of a private target stay out of this repository.** code-pantry is
private and this repository is public; a run's record quotes the product's
documents. `runs/*-tallowbrook-surveys-*/` is ignored here and the record is
kept in the maintainer's notes, outside this repository. The target, company
and persona are this repository's own writing and stay. Provisional
(2026-12-19), until James says otherwise. **Superseded 2026-12-23 by ADR
0013:** no target's records are kept here, whether it is private or not.

## Consequences

- Detaching a drive mid-run (code-pantry's "absent is not missing") is now
  possible (`virsh detach-disk`) and is not built: one variable at a time.
- Media evidence is read by the target's checker, not by a new `verify`
  evidence kind. If a second target wants media, that is the time to make
  it one.
- The media are formatted by the runner as root on the box before the
  adopter arrives, with `dosfstools` and `exfatprogs`, which therefore are
  on the adopter's PC too, as they are on most desktops.

## Amendment 1 (2026-12-20): what the review of PR 18 found

A review of the first build found seven ways a run could be misread. All
are fixed before the second run.

- **A pantry on a drive.** `collect` searches the PC's own filesystem
  (`find / -xdev`), so a pantry kept on ARCHIVE was never seen. `media_keep`
  now takes `ledger.db` and its `-wal`/`-shm`, and the checker reads ledgers
  off the media as well as the workspace and the PC.
- **What is copied off a drive.**
  - A drive formatted whole, with no partition table, is now listed as one
    filesystem.
  - Each unmounted filesystem is mounted at a directory of its own, so one
    can't hide another.
  - Each filesystem's kept files go under `files/p<n>/`.
  - A mount point with spaces is kept whole: findmnt's `\x20` is decoded
    and the mount point is the last field, not split.
  - The copy runs as root throughout, so a drive whose root is mode 700 is
    still read.
- **The audit and `prompt.outside`.** The prompt gave the adopter paths
  beyond the workspace, but the audit counted any Read, Write, Edit, Grep or
  `..` path outside it as an escape. `prompt.outside_roots` lists those
  paths, and the audit doesn't count them. It still counts paths under this
  repository, supaverse and the target's checkout. code-pantry's prompt
  says "wherever on this PC", so its root is `/`. The PC is a throwaway VM
  behind the gate.
- **Private records by target, not by name.** The ignore pattern matched
  the company slug in the run id, which the operator chooses. A target can
  now say `private: true`, and `pt stage` writes a `.gitignore` of `*` into
  every run directory of that target. The pattern stays as a second guard.
  (ADR 0013 replaces both: `runs/` is ignored whole, and `private` is gone.)

## Amendment 2 (2026-12-20): a drive taken mid-run

code-pantry's third principle is "absent is not missing". A drive that isn't
plugged in is `PRESENT-ELSEWHERE` with a date it was last seen, and is never
a deficit. Runs 01 and 02 kept every drive in the PC throughout, so they
never tested it.

A medium may now say `unplug_when: <path on the medium>`. While the adopter
works, the runner checks every 15 seconds. Once the adopter has put a file
there, the runner:

1. syncs and unmounts the drive, as a desktop does when a drive is ejected;
2. detaches the disk from the running VM, so it is gone from `lsblk`, as a
   pulled stick is;
3. records the time, and the file that triggered it, in
   `vm/media/<id>/unplugged.txt`.

After the run, it plugs the disk back in, only so the collector can copy
its evidence off.

For code-pantry, FIELDKIT2 goes once `manifests/index.html` is on it: the
moment Crew B's stick has its list, Crew B takes it to the ute. Nothing in
the documents warns the adopter. The drive register already says the sticks
live in the utes, and a stick taken once it looks ready is what an office
sees. The trigger is the list rather than the tools, so the stick may leave
half-loaded. That is the case where absent and missing are easiest to
confuse.

This is a change to the target alone. The commit, company and persona are
the same as run 02.

## Amendment 3 (2026-12-30): the drives again, now that `place` copies

Until code-pantry's PR 10, nothing copied items onto a drive, and five runs
ended with the tester doing it by hand. The copying is newer than any release,
and the README sends somebody without Go to the releases page.

**A target of its own**, `targets/code-pantry-place/`, with the first one's firm,
documents, drives and pulled stick. The gate, its proof and the provisioning are
links to `targets/code-pantry/vm/`. Two things differ:

- **The office PC has Go** (`vm/go.sh`, pinned and checked against the published
  sum), and the persona, `office-it-go-3h`, is told that the copy in the folder is
  newer than the last release. It is `office-it-3h` otherwise.
- **A seventh stage, `items_on_drives`**, reads each drive's listing for files
  under the storage directories. A list with nothing behind it does not reach it,
  and neither does a file still under a `.part` name.

The first target stays as it was, so its five runs can still be repeated.

## Amendment 4 (2026-12-30): the same firm, some weeks later

code-pantry's PRs 19 to 21 add a drive that must stay connected, and make
`verify` check git mirrors. The first ticket asks for neither, so a tester
following it would never reach them.

**A company of its own**, `companies/tallowbrook-always-on/`: the same firm,
people and drives, with a new ticket. Its ARCHIVE drive now stays plugged into the
office PC, was off for six days, and nobody noticed. The ticket asks to be told
next time, not to be warned about the sticks, and to know the copies have been
read back. The target, the persona and the pulled stick are the same as in
amendment 3, so only the ticket and the commit differ.

The office PC has no desktop, so a run can show that the check fails and not that
an alert appears.
