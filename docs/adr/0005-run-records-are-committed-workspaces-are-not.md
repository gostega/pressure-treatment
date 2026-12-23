# ADR 0005 — Run records and the adopter's deliverables are committed; workspaces and transcripts are not

Status: superseded by ADR 0013, 2026-12-23. Accepted 2026-10-09.

## Decision

`runs/<run-id>/` holds, in git: `stage.json` (what was staged, with file
hashes), `prompt.md`, `run.json`, `record.json` (validated against
`templates/run-record.schema.json`) and `adopter/` (the adopter's
`report.md`, `log.md`, issue drafts and register files). `workspace/`,
`transcript.jsonl`, `stderr.log`, `home/` and `score/` stay local and are
gitignored.

## Why

The record and the deliverables are what triage and the rubric read, and
they are small. The workspace is a product checkout plus the company and is
reproducible from `stage.json`; the transcript is large, carries the full
contents of every file the adopter read, and could carry a leak in a form the
check did not catch. Keeping it local keeps the answer key's blast radius
small. The record carries the audit and leak summaries the transcript was
read for, so a reader does not need it.

A test validates every committed `record.json` against the schema.
