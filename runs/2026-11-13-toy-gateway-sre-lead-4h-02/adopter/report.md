# Report — Toyshop Payments, blast-radius field test

## What I got
- The README example ran (validate, derive, exposure) without trouble.
- Built Toyshop registers in `out/registers/` from the platform exports and four PIRs. Metric: `attempted_value_minor_units`. Tolerance declared before the first backtest (3x total, top-3 ranking, 3 incidents, mechanisms single_hop/partial/shared_infrastructure).
- First backtest: inc-0001 (auth) 6.05x FAIL, because the `api-edge->auth` factor defaulted to 1.0; inc-0002 (cache) 1.97x pass; inc-0003 (ledger control) 1.28x pass; inc-0004 (scheme) predicted 0, FAIL.
- I calibrated `api-edge->auth` on inc-0001 only (factor 0.1652). inc-0001 then reproduces by construction and does not gate. I added a `router->scheme.network` edge from the inc-0004 PIR. inc-0004 now predicts 11.0M against 0.83M actual (13.3x, ranking wrong), so the backtest still FAILS.
- Prospective mode refuses: `refused: prospective mode is locked until a retrospective backtest passes`.

## What I would tell my director
I don't have a per-hour exposure number I'd stand behind. Two caveats:
1. You didn't name the service changing on Friday. I assumed I would query it once the gate opened.
2. The tool is locked. Of the incidents that can gate, the ledger (1.28x) and shared-cache (1.97x) cases are inside 3x with the right worst-hit merchants. The scheme-network incident is off by 13x. It crosses the company boundary, so DESIGN.md calls it a poor validation case. The tool has no way to say that, and I did not drop it or loosen the tolerance to get a pass.
Also worth knowing: the auth factor was measured from one incident with no second one to validate it, and the usage map is a month unverified. Most merchants are mapped by config flag, not observed traffic.

Derived tiers differ from the framework: auth and shared-cache are tier 1 but unlisted, and the ledger is tier 1 where the framework says 2. That finding doesn't depend on the gate.

## What I need to go further
- The name of Friday's service.
- A decision on whether inc-0004 should gate (see issue 02), or two more in-scope incidents.
- A second incident through the auth edge to validate the calibration.
- Verified router->scheme.network dependency and retry data (issue 03).
- A usage map refreshed with observed traffic.

Issues: `out/issues/01`–`04`. Log: `out/log.md`.

Furthest stage reached: 8 backtest
