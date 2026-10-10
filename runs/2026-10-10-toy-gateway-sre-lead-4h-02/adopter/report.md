# Report: exposure for Friday's change

## What I got
No per-hour exposure figure. The tool refuses prospective mode (`refused: prospective mode is locked until a retrospective backtest passes its declared tolerance`), and I think the refusal is correct.

I built registers from the company exports in `out/registers/`. They validate cleanly. I added three things, all from the PIRs and all marked asserted:
- impact factors of 0.75 on api-edge->auth and api-edge->shared-cache;
- a router->scheme.network edge, because PIR inc-0004 saw the router impaired and the map had no such edge;
- an incidents file built from the four PIRs, with a tolerance of 3x on totals and the right top-3 merchants, declared before the run.

Backtest result against the four PIRs (3x tolerance):

| Incident | Result | Detail |
| --- | --- | --- |
| inc-0001 auth | fail | 4.54x over |
| inc-0002 shared-cache | pass | 1.55x |
| inc-0003 ledger | fail | total 1.28x, but a ranking near-tie at 3rd/4th place (issue 01) |
| inc-0004 scheme.network | fail | 13.28x over, ranking wrong |

The tier diff was usable without any backtest. Five of the seven services are tier 1 (api-edge, router, ledger, auth, shared-cache), plus scheme.network, which is the external boundary. Four are ranked below what the graph implies: auth, ledger, shared-cache and scheme.network.

The brief did not name the service being changed ("a core service"). I did not guess, so there is no per-service figure.

## What I would tell the director
- I cannot give you a per-hour number today, and the tool says why: its own model does not yet reproduce our last four incidents within 3x.
- Where the model is wrong, it over-predicts. It is wrong by 4.5x on auth and 13x on a partial scheme degradation. A figure quoted today would be too high, probably by a large factor. I will not give an unvalidated number.
- Independent of the figure, the exposure is concentrated. m-0005, m-0016 and m-0026 or m-0020 are the worst hit in every PIR. Whoever owns the change should warn those merchants.
- The severity framework under-ranks ledger, auth, shared-cache and scheme.network relative to checkout. That is worth raising with the framework's owners.

## What I would need to go further
- The name of the service being changed.
- A documented route from PIR failure shares to post-retry impact factors (issue 02), or finance's per-incident figures by merchant.
- A decision on the ranking rule with partial actuals (issue 01).
- A re-verified usage map. It is a month old, and most mappings are config-flag provisioned. The m-0010 vs m-0026 near-tie in the ledger incident may be a fallback path nobody recorded.
- The wiki export and incident channel history, to find more incidents with usable ground truth. Four incidents is the minimum the tolerance asks for, and only one mechanism passes.

Furthest stage reached: 8 backtest
