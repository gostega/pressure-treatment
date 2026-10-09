# AGENTS.md — pressure-treatment

pressure-treatment is **a field test for blast-radius**: an agent who works at
a fictional company, with only what an employee would have, sets blast-radius
up from the README and files what broke. It tests whether the written path
works for someone who didn't write it.

`CLAUDE.md` is a symlink to this file.

## Status

Proposal only. Nothing is built. The kickoff session should read the design,
challenge it, and do the first manual run.

## Read in this order

1. `DESIGN.md` — the loop, personas, companies, the run record, the issue
   policy, triage, the rubric, the MVP.
2. `templates/` — the fieldtest issue template (canonical; installed in
   blast-radius as `.github/ISSUE_TEMPLATE/fieldtest.md`) and the adopter
   prompt skeleton.
3. Siblings: [blast-radius](https://github.com/gostega/blast-radius) is the
   product under test; [supaverse](https://github.com/gostega/supaverse)
   supplies companies (worlds and, when it exists, `artifacts/`).

## Rules that should not drift

- **The adopter never reads blast-radius source** (`core/`). They run it.
  They read README, `docs/`, `schema/`, `examples/`.
- **The adopter never sees the answer key**: no `registers/`, no `truth/`, no
  degradations list, no rubric. Enforced by what is checked out, not by
  instruction. A leak invalidates the run.
- **Every run leaves a run record** in `runs/`, written by the runner, not
  the adopter.
- **Issues follow the policy**: one per distinct failure, search first, bug
  or feature never both, full citation, no answer-key content, `fieldtest`
  label.
- **Triage belongs to blast-radius.** This repo files and scores; it does
  not fix the product.
- **Change one variable at a time** between runs: persona, company, or
  blast-radius commit.
- **Nothing real.** No real company names, endpoints or identifiers in a
  persona, a company or an issue.

## Conventions (proposed, confirm at kickoff)

- Scoped commit subjects: `personas: …`, `companies: …`, `runner: …`,
  `runs: …`, `templates: …`, `docs: …`.
- Commit locally; never push unasked. Stage explicit paths.
