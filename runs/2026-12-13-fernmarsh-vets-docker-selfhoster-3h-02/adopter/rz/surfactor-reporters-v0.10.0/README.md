# surfactor reporters — v0.10.0

Example **reporters**: small scripts you run on your own infrastructure, each
of which checks one thing and makes one HTTP call to a surfactor board.
Surfactor owns no probes; every lamp on the board is lit by something in here,
or by something you wrote after reading it.

Nothing in this archive is a dependency of anything. Copy the file nearest your
problem, change the check, keep the reporting half.

## Which version is this

```
v0.10.0
```

That string is also in `VERSION` beside this file, and it is `git describe
--tags` of the commit these scripts were built from. `dev` there means
somebody built the archive outside `make release`.

## Where to start

| File | What it is |
|---|---|
| `docs/reporters.md` | the index — every reporter by the **question it answers** |
| `reporters/CONTRACT.md` | the rules all of them honour; read this before writing your own |
| `reporters/bash/report.sh` | the shared bash reporter every bash example sources |
| `reporters/python/surfactor_report.py` | the same for Python (standard library only) |
| `reporters/powershell/Report-Surfactor.ps1` | the same for PowerShell (no modules to install) |

**The one rule**, in one line: a reporter reports `unknown` — never `down` —
when it could not run its check. A missing binary, an expired credential, a
probe that timed out before reaching a verdict: all of those are grey. Only a
check that ran and failed may turn a lamp red.

## The rest of it

The full documentation, the API these call, the spec and the lab that proves
these reporters against real daemons all live with the source:

<https://github.com/gostega/surfactor>

A handful of links inside `docs/reporters.md` and `reporters/CONTRACT.md`
point at files that are not in this archive — `spec.md`, the top-level
`README.md`, `reporters/lab/`. They resolve in the repository. The lab in
particular is deliberately not shipped here: it is Docker-based dev tooling and
every password in it is committed on purpose.
