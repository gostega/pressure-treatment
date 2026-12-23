# What the field says, and what this repo did about it

A survey made at the kickoff (2026-10-09) so that a later session does not
repeat it. Each entry is a claim from a source, then what it changed here.
Sources were read through search summaries where the sites themselves were
unreachable from the build container; those are marked.

## Agents setting up repositories from written instructions

- **EnConda-Bench** (arXiv 2510.25694, 2025) injects realistic errors into
  READMEs and scores the agent's *trajectory*: planning, error diagnosis,
  repair, final execution, not just success. → Our run record scores stages
  reached with minutes-to-stage and keeps the adopter's failed tool calls;
  "did it finish" alone would hide where the README broke.
- **CSR-Bench** (arXiv 2502.06111, NAACL 2025): README as the primary source
  for deploying research repositories; repositories were filtered to those
  whose READMEs had enough information. **EnvBench** (arXiv 2503.14443):
  best approach configured 6.69% of Python and 29.47% of JVM repositories.
  **SetupBench** (arXiv 2507.09063): 93 tasks from a bare sandbox. →
  Failure is the expected outcome and the signal is *where*. Hence the
  calibration rule in ADR 0004: run a persona over `examples/acme-payments`
  (a README known to work) before reading its failures at a company as the
  product's.
- **ResearchEnvBench** (arXiv 2603.06739, 2026) defines a *capability
  hallucination* metric: the gap between an agent's self-reported success
  and executability. → The record carries both `stages` (verified from
  artefacts by `verify/`) and `claimed_stage` (the report's own last line),
  never one standing in for the other.
- **DeployBench** (2606.05238), **Build-Bench** (2509.25248),
  **Installamatic**, **Repo2Run**: more of the same shape; not used
  directly.

## How coding agents read documentation

- A 2026 preprint (arXiv 2608.20195, from Peking University per the search
  summary) analysed 557 agentic sessions and 33,097 agentic pull requests.
  Secondary write-ups of it report that instruction files (`AGENTS.md`,
  `CLAUDE.md`) are what agents mostly open, that about 70% of documentation
  lookups were self-initiated and about 7% followed a tool failure, and that
  instruction files outnumbered API references in the agent-facing material
  by roughly 27 to 1. Those figures are from the write-ups, not the paper,
  and should be checked before being quoted further.
  → Two consequences. The adopter's workspace must contain no instruction
  file of ours (the local backend uses a fresh `HOME`; the stager writes no
  `CLAUDE.md`), or the adopter tests our prompt rather than the README.
  And a product with no `AGENTS.md` is read by an agent adopter differently
  from how a human reads it; the persona's "reads the README end to end"
  temperament is there to counter the agent's default, and the *shared
  blind spot* hazard in DESIGN.md stays.

## Simulated users for usability testing

- **Uxcascade** (arXiv 2609.22971), **PerceptUI** (2606.05697),
  **Agent A/B** (CHI EA '26, 2504.09723), **VISTA** (2606.11079), and a
  HICSS study on simulating user behaviour for usability tests: LLM agents
  find issues humans overlook and miss issues humans find; they often fail
  to recognise task completion and act beyond the intended goal; run-to-run
  variability produces different traces and different frictions. No study
  found measured documentation or onboarding friction specifically.
  → Repeats are a feature: the same persona at the same company on the same
  commit, run more than once, is a coverage tool, and the record's `run_id`
  suffix exists for it. "Acts beyond the goal" is what the action budget and
  the workspace boundary are for. The human-adopter pass in DESIGN.md stays.
- **A hurried temperament did not make a hurried tester** (our own, 2026-12-23,
  one run each). `release-dev-30m` was `release-dev-2h` with half an hour, a
  call to get to, "skims documents" and "trusts a tool that says it worked".
  On the same release job it read every document and commit, chose the right
  number against the ticket, and repaired the notes by hand: the same path as
  the careful persona, in 10 calls against 11.
  → A mood in the prompt is a weak variable. What differs between people has
  to be in what the persona has: which documents, which commands it is handed,
  what it can see. A run that passes says the path can be followed by a careful
  reader, never that a careless one is safe.

## Fly.io Sprites

- Sprites launched in January 2026: Firecracker microVMs with a persistent
  filesystem, checkpoints that fork, Claude Code and Codex preinstalled,
  idle at no compute charge. Pricing snapshots in 2026 conflict ($0.07 and
  $0.03825 per CPU-hour were both seen); check the rate card. The network
  policy is a JSON list of domain allow/deny rules set through the API from
  outside the VM; an empty list means no enforcement; denied names fail
  fast with DNS REFUSED; a sprite cannot edit its own policy. (Fly.io's
  site and docs.sprites.dev were unreachable from the container; the SDK,
  `github.com/superfly/sprites-go` v0.2.1, was read directly and is the
  source for the API shape in `runner/sprite.go`.)
- Headless Claude Code: `claude -p` with `--output-format stream-json`;
  `claude setup-token` yields a long-lived token for
  `CLAUDE_CODE_OAUTH_TOKEN`; mid-2026 reports of 401s with such tokens and
  of a first-run onboarding gate ignoring the token until
  `hasCompletedOnboarding` is set.
  → ADR 0006. The local backend was verified in the build container; the
  sprite backend was not.

## Sources

- https://arxiv.org/abs/2510.25694 (EnConda-Bench)
- https://arxiv.org/abs/2502.06111 (CSR-Bench)
- https://arxiv.org/abs/2503.14443 (EnvBench)
- https://arxiv.org/abs/2507.09063 (SetupBench)
- https://arxiv.org/abs/2603.06739 (ResearchEnvBench)
- https://arxiv.org/abs/2606.05238 (DeployBench)
- https://arxiv.org/abs/2509.25248 (Build-Bench)
- https://arxiv.org/abs/2608.20195 (how coding agents discover, read and write documentation)
- https://arxiv.org/abs/2609.22971 (Uxcascade / UX recommendations from agent simulations)
- https://arxiv.org/abs/2606.05697 (PerceptUI)
- https://arxiv.org/abs/2504.09723 (Agent A/B)
- https://arxiv.org/abs/2606.11079 (VISTA)
- https://fly.io/sprites/claude-sandbox/ and https://fly.io/learn/ai-sandbox-pricing/
- https://docs.sprites.dev/concepts/networking/ (via search summary)
- https://pkg.go.dev/github.com/superfly/sprites-go
