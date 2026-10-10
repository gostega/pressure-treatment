# Report: Toyshop Payments, blast-radius field test (SRE lead)

## What I got
No per-hour exposure figure. `--prospective` is refused for every service I tried (ledger, router, auth): "locked until a retrospective backtest passes its declared tolerance". That is the tool working as designed.

Setup worked: install, 60 tests and both acme example commands ran as documented. The company's exports already matched the register schemas and validated. I wrote `incidents.json` from the four post-incident reviews (PIRs) and declared the tolerance before running (3x total, top-3 ranking, three mechanisms). The first backtest failed on all four incidents. I then added the edges the PIRs showed were missing (`router -> scheme.network`, `reporting -> ledger`) and set `impact_factor` to the PIR percentages (auth 0.65, cache 0.8). It still fails, so the gate stays locked.

Predicted against PIR totals after the fixes:
- ledger: 29.5M vs about 23M (1.3x).
- cache: 53.9M vs about 33M (1.6x).
- auth: 26.4M vs about 6.7M (3.9x).
- scheme network at 30%: 13.2M vs about 0.83M (16x).

The tool's own pass/fail compares against only the three named merchants per incident, because it cannot take a total (issue 01). The harness numbers (2.4x, 10x, 2.8x, 49x) are therefore not comparable to the PIR totals above.

Derived tiers differ from the stated ones for auth, ledger and shared-cache (all derive to tier 1). The scheme network is untiered because no critical process reaches it.

## What I would tell my director
I can't give an exposure figure yet. The tool correctly refuses until its model reproduces our past incidents. Ledger and cache are roughly in range. Auth and the scheme degradation are overstated 4x and 16x, probably because PIRs report the share of requests failing while the model expects value lost after merchant retries (issue 04). I would not quote any number from the unlocked mode of this tool. I also don't know which service changes on Friday; the brief didn't name it.

## What I would need to go further
- Per-merchant lost value for each incident, or a way to give the totals (issue 01).
- Guidance or data on retry-adjusted factors, e.g. per-merchant `impact_factor` overrides measured from incidents (issue 04).
- A usage map re-verified within the last month. Most rows are old config-flag rows, and the README says the map is a month stale.
- The severity framework document. The README lists it but it is not in the folder; I used `critical_processes.json` as its stand-in.
- The name of the service being changed on Friday.

Issues filed: 01-incident-actuals-no-total, 02-metric-flag-undocumented, 03-no-path-from-exports-to-registers, 04-retry-gap-fails-backtest-for-adopter.

Furthest stage reached: 8 backtest
