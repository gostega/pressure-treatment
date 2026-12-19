# GitHub Actions

```
report-deploy.yml   the deploy window: unknown while deploying, up after smoke
```

Copy it to `.github/workflows/`, set the repository variable `SURFACTOR_URL` and
the secret `SURFACTOR_WRITE_TOKEN`, and point `SURFACTOR_NODE` at the node this
pipeline owns.

This is the one wrapper here that is not on a schedule, so it is the one where
the honest answer is most often `unknown`.

## The three rules it exists to get right

**1. Mid-deploy is `unknown`, not `down`.** The service may be fine, may be
half-swapped, may be draining connections — and nothing has tested it either
way. `unknown` says exactly that, and it is why the CONTRACT lists "the thing is
mid-deploy" as a grey case in its own right.

**2. Only the smoke test may turn the lamp red.** `if: failure()` on the job
reports `down` when the checkout 500s, when the runner dies, when a lint step
fails, when a registry credential expires — none of which say anything about
whether the service works. The workflow therefore reads
`steps.smoke.outcome` and nothing else: `success` → `up`, `failure` → `down`,
anything else (skipped, cancelled — it never ran) → `unknown`. That is spec §0
applied to CI, where the temptation to conflate "the pipeline is unhappy" with
"the service is down" is at its strongest.

**3. The board never fails the pipeline, and the pipeline never hides a failure.**
Every report ends in `|| true`, so an unreachable surfactor changes nothing —
the node goes stale and stale is grey. And because `continue-on-error` was
needed to keep the job alive long enough to report, the last step re-fails the
job when the smoke test failed. Without it, a broken deploy is a green tick.

## One node, one reporter — which node is this?

**Give the pipeline its own node** ("Last deploy succeeded", "Checkout API
smoke") wherever you can. A CI job reporting onto a node that a cron reporter
also owns is two reporters on one node: they fight, the last `PATCH` wins, and
surfactor marks the node **contested** ([`../../CONTRACT.md`](../../CONTRACT.md)).

The deploy-window pattern — CI taking over the *service's* node from `unknown`
to `up` — is worth it anyway in one case: when the scheduled reporter would
otherwise spend the deployment reporting `down` at a service that is being
replaced on purpose. If you do that, accept that for those few minutes there are
two reporters on the node, and expect the ⇄ if the deploy is slow.

## expect_every

**Interval × 3 does not apply here**, because deployments are not an interval.
Two ways to hold it:

* **The node is CI's alone** ("Last deploy succeeded"): leave `expect_every`
  unset. Silence then means `unknown` — *nobody has checked since the last
  deploy* — which is true and is what you want. Setting a deadline would grey
  the lamp on every quiet week and tell you nothing.
* **The node is a service node that CI touches during a deploy**: keep the
  `expect_every` of the *scheduled* reporter that normally owns it (its interval
  × 3), and make the deploy window shorter than that deadline. If a deploy
  routinely runs longer, the node will go stale mid-deploy — grey on top of
  grey, harmless, and the reason the window ends with a report either way.

Never put the dead man's switch (`"on_timeout": "down"`) on a node fed only by
CI. A quiet fortnight with no deploys is not an outage.
