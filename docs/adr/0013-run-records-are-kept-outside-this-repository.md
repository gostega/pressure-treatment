# ADR 0013 — Run records are kept outside this repository

Status: accepted, 2026-12-23 (James). Supersedes ADR 0005, and the
paragraph on private targets in ADR 0012.

## Decision

No run is committed here. `runs/` is gitignored whole. `pt record` still
writes `stage.json`, `prompt.md`, `run.json`, `record.json` and `adopter/`
to `runs/<run-id>/`; the operator then saves them to the maintainer's notes,
and the transcript and bulk evidence to an archive. What each run found, and
the comparison between runs, goes with the records.

What stays is what the next commit needs: the record's schema
(`templates/run-record.schema.json`), and `testdata/`, a staged run and two
records, one from before targets existed and one from the vm backend, that
the prompt, stage and record tests read.

## Why

A run record is a record of using this tool, not part of it. James:
*"Records of the usage of something should go in a meta location right?"*
Nobody needs one open to change the runner, and they grew with every run
(about 250 files and 4.6 MB over seven runs).

ADR 0005 committed them because triage and the rubric read them. They still
do, from the notes.

Committing them also needed guards. ADR 0012 had an ignore pattern for a
private target's runs, and then a `private` flag, because a record quotes the
product's documents. A record also carries whatever the adopter wrote,
including credentials it made up for the instance it set up. With nothing
committed, neither guard is needed, so `private` is removed.

## Consequences

- A reader of this repository can no longer open a past run. What came of a
  run is still public where it matters: the issues filed on the product.
- The seven runs committed before this are in the git history. It is not
  rewritten.
- A schema change is checked against the fixtures, not every past record.
