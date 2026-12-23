# ADR 0014 — jat-util, and a product whose result is the machine

Status: accepted, 2026-12-23 (James: *"pressure-treat jat-util"*). The
scenario and the stage rules are the session's calls and provisional until
James has read the first run.

## Context

jat-util, the fourth target, is one binary that installs tools and moves
configs between machines. Every earlier target left a file or a running
service to check: registers, a database, a ledger on a drive. jat leaves a
changed machine. Whether it worked is whether `node` runs in the next
terminal, whether an alias from the old laptop is there, and whether what was
on the new laptop before is still there.

The runner can copy named files back from the box (ADR 0012). That is not
enough here. A `.bashrc` with the right lines in it does not show that a new
shell gets that far, and a tool can be on disk and not on PATH.

## Decision

**A probe.** A target's `vm:` block may name `probe: <file in vm.dir>`. After
the adopter has finished and the workspace is back, the runner copies it to
the box, runs it as root and keeps what it prints in `<run>/vm/probe.json`.
The probe reports and does not judge; the target's checker reads the report
(an `instance:` block with no `binary`, ADR 0012) and decides each stage.
It is copied in afterwards, so the adopter cannot see what is looked at.
A preflight runs it too: an untouched box must reach no stage.

jat-util's probe opens a new terminal as each account and asks there: which
of the studio's tools run, which aliases and git settings are in force, and
what the standard build's variable is.

**The scenario** is the one jat's README describes: a new laptop, a bundle
from the old one, and a setup saved as a template. Two things in it are
there because a real machine has them and an empty one does not:

- *The new laptop is not blank.* The standard build put a block in
  `~/.bashrc`. The bundle's `.bashrc` replaces the whole file, so taking the
  old settings without looking loses it (`standard_build_kept`).
- *There is a second account.* Mina needs the same setup and not Robin's
  name. That uses the template for what it is for, on someone else
  (`starter_settings`, `starter_tools`).

**A release tag, and the README's own download.** The run is staged from a
tag, so the README is the one that release shipped with. The adopter
downloads "latest" from GitHub as the README says; the assets are not staged
beside the checkout, because the download is part of what is tested. If the
latest release is no longer the tag, the evidence for `jat_installed` names
the version that was installed.

**The bundle is a document of the company's.** It was sent once, by jat
v0.9.1, in a container named as the old laptop
(`companies/larkmoor-exhibits/old-laptop/`), and is committed. Every run gets
the same bundle whatever version is under test.

**Claude Code comes from its native installer** on this box, not npm: npm
would put node on the laptop, and node is on the list to install.

## Rejected

- *Two VMs, one sending and one receiving.* The sending half would be tested
  as well, at twice the cost and with the runner carrying a file between
  them. Worth it when a run is about `send` or the vault transports.
- *A container.* No `sudo`, no login and no second account as a laptop has
  them, and the adopter would see that it is one.
- *Collecting the dotfiles and judging their text.* See Context.

## Consequences

- Linux only. jat's macOS half (casks, `mac dock-clean`, `iterm2`) and its
  password-manager transports are untested here.
- The adopter has no screen but has tmux, so it can drive jat's menus. It may
  prefer `--all`; a finding that only a person at a menu would have needs a
  person.
- The scoring of `starter_settings` looks for Robin's names and addresses in
  Mina's git config, the conditional file included. Mina's SSH config may
  still name Robin's remote user; the ticket does not rule on it.
