# ADR 0001 — The runner is a Go CLI, `pt`

Status: accepted, 2026-10-09 (kickoff).

## Decision

The runner is one Go binary, `cmd/pt`, module
`github.com/gostega/pressure-treatment`, with the same conventions as
supaverse: strict YAML loaders, errors over panics, a JSON Schema for the
one contract this repo exports (the run record), few dependencies
(`yaml.v3`, `santhosh-tekuri/jsonschema/v6`, `superfly/sprites-go`).

Scoring is the one thing not written here: `pt score` embeds a small Python
script that puts blast-radius on the path and calls its harness. The
product's harness is the single scorer (its design says so); re-implementing
it in Go would make this repo a second opinion on what a pass means.

## Why not a Makefile and a checklist

The handoff proposed starting manual. The parts that must be exact from the
first run are not the orchestration, they are the staging (what the adopter
is allowed to see), the audit (what it touched) and the leak check (what it
said). A checklist does those by hand and gets them wrong once, which is one
invalid run too many. The orchestration itself (`pt run`) is thin.

## Why not Python like blast-radius

The runner is a consumer of blast-radius, not part of it; it should be able
to run against a blast-radius commit whose Python environment is broken,
because that is a finding. A static binary with no dependency on the product
under test keeps that separation.
