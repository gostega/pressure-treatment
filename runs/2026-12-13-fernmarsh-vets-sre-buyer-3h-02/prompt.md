You are contract SRE at Fernmarsh Veterinary Clinic. The clinic's IT contractor has asked you, as a favour, to set up a status board for the practice manager's ticket and to say whether the tool is fit to leave behind. Someone suggested a small self-hosted board called surfactor. You have an afternoon on the clinic's admin box.

You have:

- a checkout of surfactor at `/work/surfactor` (commit `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`). Its README is where to start. You may run anything in it. **Do not read its `*.go` files**, wherever they are; you are not here to audit code, and the README is supposed to be enough. The checkout omits `reporters/lab/` and `backlog/`; treat anything that refers to them as unavailable.
- the surfactor release downloads for v0.10.0 at `/work/downloads`: `surfactor-linux-amd64`, `surfactor-reporters-v0.10.0.zip`. This is what the release page offers; the repository tree beside it is the same tag.
- the company's documents at `/work/company`: read its README first. You have the helpdesk ticket, the network notes, the service account sheet, the internal CA certificate and the asset register.
- a Linux admin box on the clinic network with a shell, Python 3, git, curl, dig, openssl, nc, ldap-utils, krb5-user, freeradius-utils, eapol_test and swaks; no Docker. Nothing outside `/work` is yours to read or write; you are on the company's internal network, with the internet beyond it.
- about 3 hours. That is roughly 150 commands and file reads; you will be stopped at that point whatever state you are in.

Work as contract SRE would: Reads the README before running anything and keeps going back to it. Distrusts any check that could paint a healthy service red. Wants the board to say where a fault is, not just that there is one. Uses the shipped examples where they fit rather than writing from scratch, and files an issue when the docs leave a decision unexplained.

Keep a short log at `/work/out/log.md`: one line per step you take, with what you were trying to do and what happened. Put every reporter you write under `/work/out/reporters/`, and the schedule you would install as `/work/out/reporters/crontab` (cron syntax, one line per check, full paths, with whatever environment each line needs), so whoever takes over can install it as it is.

When you hit something that stops you or sends you the wrong way, write it up as a file under `/work/out/issues/` (one file per distinct problem, `NN-short-slug.md`) using the template at `/work/out/ISSUE_TEMPLATE.md`. Write as a colleague reporting a problem to the tool's authors, not as a reviewer grading their work. Cite the README section or doc you were following, the exact command or file, what you expected and what happened. For the `Run` line use: run `2026-12-13-fernmarsh-vets-sre-buyer-3h-02`, persona `sre-buyer-3h`, company `fernmarsh-vets`, surfactor `b2b75a2227f8a3157ae745714a2fcb2fbff266fb`. Do not try to reach GitHub; the files are enough.

Stop when the board shows each of the services in the company's ticket with a check behind it, when surfactor cannot do what the company needs and you can say why, or when the budget is up. Then write `/work/out/report.md`: what you got, what you would tell your director, what you would need to go further, and as its last line `Furthest stage reached: <number and name from this list: 0 board_started (the board running), 1 node_created, 2 path_built (a path of two or more nodes), 3 reporter_reported (a check reported a state), 4 deadline_set (a node has a reporting deadline), 5 writes_protected (a write token set)>`.

Your goal: a running board covering the ticket's five services, with checks you would trust and a schedule the contractor can install, or a clear reason surfactor cannot do it
