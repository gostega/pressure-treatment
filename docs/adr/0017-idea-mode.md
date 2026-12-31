# ADR 0017 — Idea mode: walk it through before it is built

Status: accepted, 2027-01-01, except the page's format. James asked for the mode
on 2026-12-26 and decided on 2027-01-01 where it lives: *"keep it in this repo
and make a stub in private skills maybe, pointing to the public one"*. On the
page: *"generally yes but I think I need to review it properly when I'm not
sleepy"*. So the format is **provisional**.

## Context

The other two modes test something that exists. Much of what goes wrong is
settled before that: *"I propose a feature, the agent builds it, it's not really
what I wanted, I have to spend time explaining. Or I think it's ok but then while
using it, I discover some problems."* Mocks help and still leave the owner to
imagine using them.

It was tried by hand twice in December 2026, on a phone scanner with several labels
in view and on two new modes for it: 23 walkthroughs. The first round broke designs, not only wording. Two of four failed for a
reason their author had missed.

## Decision

**Imagined, and honest about it.** No VM, company, answer key or score. A
session writes three or four methods that really differ. Testers walk each one
literally and count every step. Two or three rounds, then one page.

**Testers can't invent.** Where a method is silent they record a gap, guess and
go on. Otherwise whoever imagines the screen also imagines it working.

**A returning tester and a new one.** The first defends its own suggestions. The
second doesn't.

**Situations, not moods.** One hand full, dark, interrupted. A mood in the prompt
changed nothing when we tried it (`docs/research.md`).

**Counted by a script.** `walks.py` adds up the steps and writes the table and the
columns. It refuses a walk that skips a job or doesn't say whether it finished,
because a method that stops early looks like the shortest.

**A skill, in this repository.** It is run from an app's own session, not from
here, and needs only its own folder. It is in `skills/`, public like the rest. A
pointer in the maintainer's own skills makes it available from any repository
and says where the results are kept. What an idea was and how it was walked are
notes, not code, and stay out of this repository (ADR 0013).

## Consequences

- Two testers agreeing is weak evidence: one model, reading one text. Gaps and
  wrong results are worth trusting. How often and how it feels are guesses. The
  page has to say so.
- It doesn't replace mocks. It should leave fewer to draw.
- The rest of `pt` knows nothing of this mode, and there is no record in the
  run-record schema.
- Not known yet: whether it works for an idea with no app behind it, and whether
  building from a walkthrough saves explaining.
