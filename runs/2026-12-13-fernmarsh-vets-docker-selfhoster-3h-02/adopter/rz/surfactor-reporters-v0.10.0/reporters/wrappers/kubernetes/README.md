# Kubernetes CronJob

```
cronjob.yaml   one reporter, one node, one report per run
```

The Python reporter is mounted from a ConfigMap and the write token comes from a
Secret. Nothing is copied into the manifest: a check pasted into YAML stops
matching the one in the repo the first time either is fixed.

## Install

```sh
kubectl create configmap surfactor-reporters \
  --from-file=surfactor_report.py=reporters/python/surfactor_report.py \
  --from-file=check_tcp_port.py=reporters/python/check_tcp_port.py

kubectl create secret generic surfactor-write-token --from-literal=token='<token>'

kubectl apply -f cronjob.yaml
```

Prove it before you walk away:

```sh
kubectl create job --from=cronjob/surfactor-mail-587 surfactor-once
kubectl logs job/surfactor-once      # surfactor: node 17 -> up
kubectl get cronjob surfactor-mail-587
```

## The worked example

`check_tcp_port.py mail01 587` — the Python TCP-port reporter, because
**TASK-95's DNS reporter is not on this branch yet**. When it lands, add it to
the ConfigMap and change the `command:` list; nothing else here moves.

Both files go in the ConfigMap because every scenario reporter imports
`surfactor_report` from beside it. They are standard library only, so any image
with Python 3.8+ works and there is nothing to `pip install` — which is the
whole reason this is a stock `python:` image and not one you have to build.

## What bites here

**`backoffLimit: 0`, and it is the only thing in this file you must not
change.** The reporter exits with the check's own code — 0 up, 1 down, 2
degraded, 3 unknown ([`../../CONTRACT.md`](../../CONTRACT.md) §Exit codes) — so
every `down` makes the Job fail. With the default `backoffLimit: 6`, Kubernetes
would then retry it six times, sending six identical reports seconds apart from
one reporter. Surfactor marks a node changed four or more times in five minutes
by two or more reporters as **contested**; a retry storm looks exactly like the
first half of that, and the node's history becomes unreadable for the outage you
were trying to look at.

If you would rather Jobs not show as failed at all, do it by choosing not to
care about Job status — not by making the reporter lie about its exit code.

**A pod that never starts reports nothing.** An image pull failure, an admission
webhook, a scheduling deadlock — all of them produce silence, not `down`, and
that is correct: nothing checked the service. Silence is what `expect_every` on
the node is for.

**The reporter needs to reach surfactor, not the other way round.** If surfactor
is outside the cluster, that is an egress NetworkPolicy and possibly an
`externalName` Service. If it is inside, use its in-cluster DNS name as in the
manifest.

## expect_every

**Interval × 3**, plus however long the check can legitimately take:

| `schedule` | `expect_every` |
|---|---|
| `* * * * *` (1 min) | 180 |
| `*/2 * * * *` | 420 |
| `*/5 * * * *` | 900 |
| `*/15 * * * *` | 2700 |
| `0 2 * * *` (nightly) | 93600 (26 h — one missed night, not one late start) |

```sh
kubectl run -q --rm -i --image=curlimages/curl surfactor-expect --restart=Never -- \
  curl -sS -X PATCH -H 'Content-Type: application/json' \
  -d '{"expect_every": 180}' http://surfactor.surfactor.svc.cluster.local:9090/api/nodes/17
```

A nightly CronJob is the one place to consider the dead man's switch
(`"on_timeout": "down"`): a backup that did not run is a backup that did not
happen. Declare it on the node, in advance — that is the only way surfactor
allows a red lamp with no report behind it.
