# ADR 0018: Baseline runs, the job as it is done today

Status: accepted for a first pair of runs, 2027-01-01. James asked for them that
day. Anything beyond the pair is a new decision.

## Context

The other modes test a product, or an idea for one. Neither says what the job is
like without it. Before building something for a trade we don't work in, we want
to know what to ask the people who do: where a figure is written twice, what has
to be asked for, and how often.

The first is a small accounting practice preparing one client's quarterly
activity statement.

## Decision

**A target with `baseline: true` and no product.** Nothing is checked out, there
are no issues to draft, and the prompt is its own
(`templates/baseline-prompt.md`). The commit in the record is this repository's,
because the desk the tester sits at is ours. `pt stage` refuses a desk with
changes no commit has.

**The same papers twice, one thing different.** Two people do the same job for
the same client. Only what they already have on him differs.

**The client is a script, not a second model.** He answers in fixed words, by
subject. He gets to two questions in an e-mail and puts off the awkward one.
He answers everything by phone and sends the paper days later. A second model
would answer differently each time, and the two runs couldn't be compared. What
he can't follow is listed in the counts, because that is often the desk's fault.

**Nothing is imitated.** The ledger and the form are the plainest that do the job.
They are not a copy of any product, so a run says nothing about one.

**What the client would say is root's.** It is in a directory the tester's
account can't read, and its sudo runs one command. Asking is the way in.

**The client and the answers can live outside this repository.** `--company` and
`--persona` take any path. A company may have `behind/`, which goes to the
machine for root alone, and `key/`, which never leaves the operator's. `pt stage`
prints any wording of the answers that is also in the papers, for the operator to
judge. Only a small invented example is kept here.

**Counted now, scored later.** The stages and `counts.json` say what was done:
entries repeated, questions, rounds. None says whether a figure is right.
`score.py` does, and refuses until the key names who checked it.

## Consequences

- It is a rehearsal. A model playing an accountant is not one, so a run gives
  questions to put to a real one and never a finding about real practices.
- No working times are reported. A model's minutes are not a person's, and the
  days that pass are the script's.
- The count of repeats goes by amount. Two different things that cost the same
  look like one, and whole-dollar figures are left out. Read it beside the files.
- A later tool can be given the same client and papers, and the counts compared.
