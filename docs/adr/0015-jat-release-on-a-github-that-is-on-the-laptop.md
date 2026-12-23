# ADR 0015 — `jat release`, on a GitHub that is on the laptop

Status: accepted, 2026-12-23 (James: *"yes, build the jat release scenario
with the stand-in gh"*). The scenario's details are the session's calls and
provisional until James has read a run.

## Context

`jat release` writes a changelog section, commits it on `main`, tags it and
pushes both. It needs a GitHub remote, and `gh` to ask what the latest
release is. The adopter has no GitHub account, and a real token in an
adopter's hands is a credential in a transcript.

## Decision

**A second target for the same product**, `targets/jat-util-release`, as
surfactor has two: the work, the stages and the machine all differ, and only
the checkout is shared. Its company, `larkmoor-touchwall`, is the same studio
with only this job's documents.

**GitHub is on the box, and only as much of it as the work touches:**

- *The remote is real.* `git@github.com:larkmoor/touchwall.git` goes over SSH
  to the box's own sshd, through a `Host github.com` block in the adopter's
  SSH config. The URL stays a github.com one, because jat reads owner/name
  from it. (`url.insteadOf` would not do: `git remote get-url` prints the
  rewritten URL.)
- *The release workflow is a hook.* A pushed `v*` tag becomes a release with
  the tag's message as its notes.
- *`gh` is a stand-in* (`vm/gh`) that answers from what the hook published.
  What it lacks, it refuses, naming the laptop's installation, so a gap in
  the stand-in is not mistaken for GitHub's answer. Every call is logged and
  comes back with the probe.

The documents tell the adopter about the relay and the limited `gh`. An issue
draft about either is about this repository, not jat, and is not filed.

**The history has the traps a real one has.** Since v1.3.2, `main` has a fix;
a feature, so the "patch" the ticket asks for is the wrong number by the
studio's own rules; a folder move the technician must act on, whose trailers
have a blank line under them, so git ignores them; and a tidy-up with none.
No commit git does parse has an `Upgrade:` line. The clone is one commit
behind.

**What counts is what the museum sees**: the published notes, not the
adopter's account of them. `jat release patch --yes` completes and exits 0,
and reaches neither `right_number`, `changes_listed` nor `upgrade_told`.

## Rejected

- *A throwaway private repository on GitHub with a token limited to it.* The
  most realistic, and it puts a live credential in the adopter's hands.
- *Waiting for a mock GitHub in the lab.* Asked of netlab (its inbox,
  2026-12-23). This can move to it later.

## Consequences

- jat after v0.9.1 offers the minor when a patch release has a feature. A run
  on each side of that change is a comparison of one variable.
- An adopter that lists GitHub's settings or opens a pull request finds
  nothing there. The rules do not ask for either.
- jat's own download is from the real GitHub, as in ADR 0014.

## Amendment 1 (2026-12-23): the hurried persona, and what it did not show

`release-dev-30m` was meant to fall for what `jat release patch --yes` allows.
It did not: it reached every stage by the same route as `release-dev-2h`
(docs/research.md). The rehearsal is still the only evidence of what a
careless release publishes. To have a tester meet it, change what it is
given, not its mood: a documented release step that already says
`jat release patch --yes`, or no `release-rules.md`.
