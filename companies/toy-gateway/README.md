# toy-gateway (stopgap artifacts)

- world: supaverse `spec/worlds/toy-gateway.yaml`, seed `20261008`,
  supaverse `0.1.1`, bundle at supaverse `bundles/toy-gateway` (commit
  `ebbe298`)
- artifacts: **stopgap**. supaverse does not export `artifacts/` yet, so the
  adopter is handed `observed/` from the bundle as "the data the platform
  team already has", plus the incident records under `observed/incidents/`
  as "the PIRs". The adopter never receives `registers/`, `truth/` or
  `degradations.json`.
- what this does not test: discovery (stages 3–7). The adopter starts with
  registers already in shape. Run records from this company say
  `"artifacts": "stopgap"` and their stage timings for 3–7 are not comparable
  with a real-artifacts company.

When supaverse ships `artifacts/`, replace this file's second bullet and
retire the stopgap.
