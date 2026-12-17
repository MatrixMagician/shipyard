# linkly availability

Alerts: `LinklyHighErrorRate` (`severity: page` or `ticket`) and
`LinklyNoAvailableReplicas` (`severity: page`).

SLO: 99.9% of requests do not return a 5xx over 30 days. 400 and 404 are not
errors. The budget is 0.1% of requests, about 43 minutes of total failure.

## What the alerts mean

`LinklyHighErrorRate` fires when the 5xx ratio burns the error budget faster than
the SLO allows, over two windows at once so it clears quickly after a fix.

| Severity | Burn rate | Windows | Budget gone in |
|---|---|---|---|
| page | 14.4x | 5m and 1h | about 2 days |
| page | 6x | 30m and 6h | 5 days |
| ticket | 3x | 2h and 1d | 10 days |
| ticket | 1x | 6h and 3d | 30 days |

A page needs a human now. A ticket needs a fix this week and no one woken.

`LinklyNoAvailableReplicas` fires when the Deployment has had zero available
replicas for 2 minutes. During a database outage `/readyz` fails, every pod
leaves the Service, and Traefik answers 503 itself. linkly sees no traffic, so
the SLO alert stays quiet. This alert covers that gap.

## First 5 minutes

1. Confirm the error ratio. In Prometheus or Grafana Explore:

   ```promql
   sum by (route, code) (rate(http_requests_total{job="linkly",code=~"5.."}[5m]))
   sum(rate(http_requests_total{job="linkly",code=~"5.."}[5m])) / sum(rate(http_requests_total{job="linkly"}[5m]))
   ```

   No series at all while the page is firing means no traffic reaches linkly. Go
   to step 3.

2. Read the cause in the logs. Both 500 paths log it. In Grafana Explore on Loki:

   ```logql
   {namespace="linkly"} | json | level="ERROR"
   ```

   The `route` and `err` fields name the failing handler and the underlying error.
   Without Loki: `kubectl -n linkly logs deploy/linkly --since=15m | grep '"level":"ERROR"'`.

3. Check the workload:

   ```bash
   kubectl -n linkly get deploy,pods -o wide
   kubectl -n linkly describe deploy linkly
   kubectl -n linkly get events --sort-by=.lastTimestamp | tail -20
   ```

   Pods `0/1 Running` mean readiness is failing, which means the database is
   unreachable from that pod.

4. Check the database. The CloudNativePG cluster is `linkly-db`:

   ```bash
   kubectl -n linkly get cluster linkly-db
   kubectl -n linkly get pods -l cnpg.io/cluster=linkly-db -o wide
   kubectl -n linkly describe cluster linkly-db
   ```

   A healthy cluster reports `Cluster in healthy state` with one primary and one
   replica. A failover in progress recovers on its own in under a minute.

5. Check the last change. A bad deploy is the most common cause:

   ```bash
   kubectl -n argocd get application linkly
   kubectl -n linkly rollout history deploy/linkly
   ```

## Mitigations

- **Bad release:** revert the `Deploy linkly sha-...` commit on `main`. Argo CD
  rolls the chart back. Do not `kubectl rollout undo`: Argo CD reverts it.
- **Database down or failing over:** wait for CloudNativePG to promote the
  replica. If the cluster stays unhealthy, read `kubectl -n linkly describe
  cluster linkly-db` and the operator logs in the `cnpg-system` namespace.
- **Database out of disk:** raise `postgres.storage` in `values.yaml` and merge.
- **Pods crash-looping on startup:** the app retries the database for 60 seconds
  and then exits. Fix the database first. Restarting pods does not help.
- **Overload (CPU-bound 5xx under load):** the HPA scales to 6 replicas. If it
  is pinned at the maximum, raise `autoscaling.maxReplicas`.

## Escalate

- The page is still firing 30 minutes after the first mitigation.
- The CloudNativePG cluster has no primary, or the volume is lost.
- More than 50% of the 30-day budget is spent. Follow the
  [error budget policy](../error-budget-policy.md).

Open an incident note while you work. After resolving, write a short postmortem
for any page that spent more than 10% of the budget.
