# ADR 0008 — A company can be a directory of documents, with no bundle

Status: accepted for build, 2026-11-29 (part B1 of the cross-repo brief
James handed over on 2026-11-28; ADR 0007 named it as the next change).

## Context

Every company so far is a supaverse world: a pinned bundle, a seed, and
artifacts generated from the bundle (the stopgap). The leak check reads the
bundle's `truth/` and `registers/` for secret tokens and looks for them in
the transcript. ADR 0007 listed this as the last blast-radius-shaped part
of the loop: a product with no ground truth to hide needs a company that is
just documents and a brief.

The second target, surfactor, is that product. Its estate is real daemons
(surfactor's reporters lab), and its ground truth is what those daemons do
when they are broken on purpose. Nothing in a document handed to the adopter
is a secret, because the answer key is behaviour, not data.

## Decision

**A third artifacts kind, `documents`.** The company directory holds a
`documents/` directory, copied as the adopter's `company/` verbatim. It
must contain a `README.md`, because the prompt tells the adopter to read it
first.

- A `documents` company declares `id`, `name`, `brief` and `provides` (and
  optionally `target`). It must **not** declare `world`, `seed`,
  `supaverse_version`, `supaverse_commit`, `bundle` or `exposure_unit_word`.
  The loader refuses a mix, so a half-converted company fails at load.
- **Staging** skips the bundle pin check and copies `documents/`. The
  answer-key path check (`assertNoAnswerKey`) still runs on what was
  staged. It costs nothing and catches a document someone put there by
  mistake.
- **The leak check is skipped and recorded as not applicable.** `leak` in
  the record keeps its required fields (`secrets: 0`, `visible: 0`,
  `hits: []`) and gains `not_applicable`, a reason string. The schema
  accepts that field only with zero secrets and no hits, so a record can't
  claim the check didn't apply while carrying hits. *Amended 2026-12-09
  (issue #10, ADR 0010 amendment 2):* not applicable only when the target
  names no `answer_key` of its own either.
- **The record's company** carries `id` and `artifacts: documents`. The
  supaverse fields are required only for `stopgap` and `exported`.
- **`--supaverse`** is required only when the company has a bundle.
- **The prompt's `Run` line** names the company id, not a world, a seed and
  a supaverse version. Bundle companies render exactly as before, and the
  existing byte-identity test still holds.

## Consequences

- A target whose answer key is behaviour (a lab, a running service) can be
  field-tested without inventing a bundle for it.
- The answer-key rule ("the adopter never sees the answer key") is now
  enforced for `documents` companies by what the company author puts in
  `documents/`, plus the path check. For surfactor the key is the lab's
  break/restore schedule, which lives in the scorer, never in the workspace.
- "Change one variable at a time" is unchanged: a company is still one
  variable.

## Alternatives considered

- **A fake bundle per non-supaverse company.** It would keep the leak check
  running over nothing. The record would say a check ran that had nothing
  to check.
- **Generating surfactor estates from supaverse first (part C).** That's
  a test-and-demo seam for surfactor's load lab, not a company an adopter
  works at. The lab's real daemons are a better first estate, because a
  reporter's `down` must come from a real refusal.
