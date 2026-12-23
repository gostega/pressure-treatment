# pressure-treatment

An agent who tests whether the written path works for someone who didn't
write it.

An **adopter** works at a fictional company, has only what an employee would
have, and must take a product from `git clone` to working, using nothing but
its README and docs. The product is a **target** (`targets/<id>/target.yaml`,
ADR 0007); the first is [blast-radius](https://github.com/gostega/blast-radius),
where "working" means a passing backtest.
Then it writes up what broke; the runner files the write-ups as issues on the
product, and a blast-radius session triages them. Companies come from
[supaverse](https://github.com/gostega/supaverse) worlds, so the adopter's
result can be scored against ground truth it never saw.

Status: built, with three targets. Runs are written to `runs/`, which is
gitignored. Start with `DESIGN.md`,
then `docs/adr/`. `AGENTS.md` is the agent handoff.

```bash
make test
make stage COMMIT=<target sha> [TARGET=blast-radius REPO=../blast-radius] RUN=runs/$(date -u +%F)-toy-gateway-sre-lead-4h-02
make run RUN=runs/...        # needs a working `claude`
make record RUN=runs/...
```
