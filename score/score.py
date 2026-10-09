"""Score an adopter's registers against a supaverse bundle's truth, using
blast-radius's own harness.

    python3 -I score.py <blast-radius> <bundle> <adopter registers> <out dir>

The adopter's six register files and declared tolerance are copied to <out>.
incidents.json is rebuilt: for each bundle incident, the adopter's own row is
used when one names the same impaired service over an overlapping window
(their window, severity and mechanism are part of what they set up), and the
`actual` losses come from truth either way. Prints one JSON object.
"""

import json
import shutil
import sys
from datetime import datetime, timezone
from pathlib import Path


def utc(s):
    return datetime.fromisoformat(s.replace("Z", "+00:00")).astimezone(timezone.utc)


def main():
    br, bundle, regs, out = (Path(a) for a in sys.argv[1:5])
    sys.path.insert(0, str(br))
    from core.backtest import INCIDENTS_FILE, TOLERANCE_FILE, run_backtest, write_result
    from core.bundle import REGISTER_FILES, load_bundle

    b = load_bundle(bundle, "observed")
    out.mkdir(parents=True, exist_ok=True)
    for name in REGISTER_FILES:
        src = regs / name
        if not src.exists():
            print(json.dumps({"error": f"adopter registers lack {name}"}))
            return 3
        shutil.copyfile(src, out / name)
    tol = regs / TOLERANCE_FILE
    if not tol.exists():
        print(json.dumps({"error": "adopter declared no tolerance"}))
        return 3
    shutil.copyfile(tol, out / TOLERANCE_FILE)

    theirs = []
    if (regs / INCIDENTS_FILE).exists():
        theirs = json.loads((regs / INCIDENTS_FILE).read_text())
    rows, declared = [], {}
    for inc in b.incidents:
        row = inc.to_harness_row()
        declared[inc.id] = False
        s, e = utc(inc.window_start), utc(inc.window_end)
        for t in theirs:
            if t.get("impaired_service") != inc.impaired_service:
                continue
            ts, te = utc(t["window_start"]), utc(t["window_end"])
            if ts < e and s < te:
                row["window_start"], row["window_end"] = t["window_start"], t["window_end"]
                if "severity" in t:
                    row["severity"] = t["severity"]
                row["mechanism"] = t.get("mechanism", row["mechanism"])
                row["notes"] = (row.get("notes", "") + f"; adopter's row {t.get('id')}").strip("; ")
                declared[inc.id] = True
                break
        rows.append(row)
    (out / INCIDENTS_FILE).write_text(json.dumps(rows, indent=2) + "\n")

    r = run_backtest(out)
    write_result(out, r)
    print(json.dumps({
        "passed": r.passed,
        "incidents": [{
            "id": s.incident.id, "mechanism": s.incident.mechanism, "ratio": s.ratio,
            "passed": s.passed, "ranking_ok": s.ranking_ok, "missed": sorted(s.missed),
            "declared_by_adopter": declared.get(s.incident.id, False),
        } for s in r.scores],
        "skipped": list(b.skipped),
    }))
    return 0


if __name__ == "__main__":
    sys.exit(main())
