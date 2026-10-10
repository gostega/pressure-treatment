# ADR 0006 — Two backends: local for development, a Fly.io Sprite for runs that count

Status: accepted in shape, 2026-10-09; the sprite backend is written and not
yet exercised against a real sprite.

## Decision

`pt run --backend local` runs `claude -p` on the operator's machine with the
workspace as its working directory, a fresh `HOME`, a scrubbed environment
and only the shell and file tools. It cannot stop the adopter reading
outside the workspace; the transcript audit catches it afterwards and the
record says `"enforcement": "instruction"`.

`pt run --backend sprite` creates a Fly.io Sprite, sets its egress policy
to the model and pip only, uploads the workspace, runs the preinstalled
`claude -p` there with `CLAUDE_CODE_OAUTH_TOKEN`, streams the same
transcript back, downloads `out/`, and destroys the sprite. The answer key
is not on the machine and the policy is enforced outside the VM; the record
says `"enforcement": "sandbox"`.

## Why Sprites and not Claude Code's own cloud sessions

A cloud session attaches whole repositories. It cannot hand the adopter a
blast-radius checkout with `examples/bundles/` removed, nor a company
directory that is not a repository, so it cannot enforce ADR 0002 by
checkout. A sprite takes an arbitrary directory, has no credentials but the
ones passed to the one command, and can be forked from a checkpoint so one
staged company serves many personas. Fly.io's own docs (via the SDK's
network policy API) say a sprite cannot rewrite its own egress rules, which
is the property the hazard list asks for.

## What is known and what is not

Known from the SDK (`sprites-go` v0.2.1): `CreateSprite`,
`UpdateNetworkPolicy` with domain allow/deny rules, `Command` mirroring
`os/exec`, checkpoints, a filesystem API. Not yet verified: the sprite's
preinstalled Claude Code version and whether `claude setup-token` tokens
work headlessly on it (there were reports of 401s and an onboarding gate in
mid-2026; the local backend writes `hasCompletedOnboarding` into a fresh
`.claude.json` for that reason), where `claude` sits on the sprite's PATH,
and the current rate card. The first sprite run should expect to adjust
these; `docs/research.md` has the sources.

## Amendment after the review of PR 1 (2026-10-09): what the local audit does not catch

The local backend's "instruction" enforcement is a transcript audit, and the
audit is a heuristic. It now resolves relative paths (`../`) against the
workspace and treats anything that resolves outside it as an escape; it
matches `core/*.py`, `core/*` and `core/<name>.py` inside a Python one-liner
as source reads when paired with something that prints them; and it counts a
Grep or shell search rooted above `core/` as a source read when the output
names a core file. It still does not catch:

- a shell that has `cd`'d elsewhere before using a relative path (relative
  paths are resolved against the workspace, the adopter's starting
  directory);
- symlinks, `$(...)` indirection, paths built from variables, or
  `python3 -c "import inspect, core.exposure; print(inspect.getsource(...))"`;
- a Glob listing of `core/` (listing is not reading);
- anything in a tool result that the adopter was shown without asking for
  the file by a recognisable path.

A local-backend record's `audit` therefore means "nothing the heuristic
recognises", not "nothing". The sprite backend makes the question moot,
which is the argument for exercising it before run 02.

`PT_INHERIT_HOME` is recorded: the result and the record carry
`"home": "inherited"` when it was set, `"fresh"` otherwise, because an
inherited `~/.claude` brings the operator's `CLAUDE.md` and settings into the
adopter's session and such a run must not pass for a clean one.
