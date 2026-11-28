# Report: blast-radius at Toyshop Payments

## What I got
- Built registers from the platform exports in `out/registers/`: they validate with 0 errors. I added incidents from the 4 PIRs and a tolerance declared before the first backtest. I added one discovered edge (`router -> scheme.network`, from inc-0004). I derived one factor: `api-edge -> auth` = 0.1652, calibrated on inc-0001.
- Backtest (attempted_value_minor_units): inc-0001 1.00x (calibration, by construction), inc-0002 shared-cache 1.97x, inc-0003 ledger 1.28x, inc-0004 scheme (reference, not gating) 13.28x with a wrong ranking. The two gating incidents are inside the 3x tolerance and rank correctly.
- **The backtest FAILS, so prospective (per-hour) mode is locked.** Reasons: only 2 validation incidents against 3 required, and none exercises the `partial` mechanism (the one such incident was spent on calibration). I did not loosen the tolerance. `exposure_cli --prospective --service ledger` was refused (rc=3) with this reason.

## What I would tell my director
I cannot give a gated per-hour figure yet. Do not treat the numbers below as a decision input.
For orientation only, ungated retrospective 1h window (2026-09-08 12:00Z), exposed attempted value: api-edge, router, ledger and shared-cache each about 57.1M of 62.2M (all 50 merchants, factor 1.0). auth about 9.4M, which rests on the calibrated factor. Confirm which service is changing: it was not named in my brief.
The ledger and cache figures are probably over-estimates (1.3x and 2.0x against the PIRs), and exposed volume is an upper bound, since nothing models deferred versus lost volume.
The tier diff is usable now: auth, shared-cache and ledger are under-ranked by the stated framework.

## Caveats on the data
- Usage map covers only api-edge and reporting and is a month stale; 25 of 50 api-edge rows are only `provisioned`.
- Incident actuals are rounded PIR figures, with a total and 3 named merchants each.
- The scheme incident does not reproduce (13x), so third-party changes are not covered by any number here.
- The PIR "75% failing" translates to factor 0.165, which I accepted per the README, but it rests on one incident.

## What I need to go further
- One more incident that exercises a soft edge (`partial`), or a second reconciled measurement of the auth edge, so calibration and validation can be separate.
- A refreshed usage map, with edges for auth, router and ledger directly if merchants use them.
- Definition of the `mechanism` labels, and a preflight warning before calibration (issues 01 and 02).
- Names of the service and the window for Friday.

Furthest stage reached: 8 backtest
