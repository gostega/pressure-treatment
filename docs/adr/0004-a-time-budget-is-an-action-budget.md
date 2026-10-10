# ADR 0004 — A persona's time budget is enforced as an action budget

Status: accepted, 2026-10-09.

## Decision

Each persona declares `action_budget`: the number of tool calls (commands,
file reads, writes) the runner allows. The transcript writer counts
`tool_use` blocks as they stream and kills the session the moment the count
passes the budget; the run record says `"stopped": "budget"`. Claude Code's
`--max-turns` is set above it as a backstop, and `--max-budget-usd` caps the
cost. The prompt tells the adopter its budget in hours and in actions.

Wall-clock time is recorded (`wall_minutes`, and minutes-to-stage from the
transcript's timestamps and file modification times) but never enforced:
it measures the model's latency, not the persona's afternoon.

## Why not turns or tokens

A turn is one model response and may hold several tool calls; a token count
measures verbosity. A tool call is the closest analogue of "a thing the
engineer did", and it is the unit the audit and the stage timings already
use. The first persona's 4 hours is 150 actions; calibrate against the
example company (a run over `examples/acme-payments`, where the README is
known to work) before trusting the number.

## Note from run 01 (2026-10-09)

The budget never bound. The adopter chained reads into one tool call each
(16 calls carried 88 shell commands by the audit's count) and finished in two minutes,
stopping because the product's gate refused, which the prompt allows. A
tool call is therefore not a fixed slice of a persona's afternoon. The audit
now records `shell_commands` (Bash inputs split on `;`, `&&`, `||`) beside
`tool_calls`; whether to cap on that, or to replace the time budget with a
cost cap plus the prompt's stop rule, is open in DESIGN.md until a persona
actually runs out.
