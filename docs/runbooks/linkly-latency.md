# linkly latency

Alert: `LinklySlowRedirects` (`severity: page` or `ticket`).

SLO: 99% of redirects (`GET /{code}`) complete within 250ms over 30 days. The
budget is 1% of redirects. Other routes are not part of this SLO.

## What the alert means

The alert fires when the share of redirects slower than 250ms burns the budget
faster than the SLO allows. The windows and burn rates are the same as in
[linkly availability](linkly-availability.md#what-the-alerts-mean).

A page at 14.4x means about 14% of redirects are slower than 250ms right now. A
ticket means a smaller, longer slowdown that will exhaust the budget in days.

A slow request still counts as good if it finishes in time, so a latency alert
with no errors means the service is up but slow. Failed requests that return
fast do not count here. The availability SLO covers those.

## First 5 minutes

1. Confirm the slow share and find the latency level:

   ```promql
   1 - (
     sum(rate(http_request_duration_seconds_bucket{job="linkly",route="/{code}",le="0.25"}[5m]))
     /
     sum(rate(http_request_duration_seconds_count{job="linkly",route="/{code}"}[5m]))
   )

   histogram_quantile(0.99, sum by (le) (rate(http_request_duration_seconds_bucket{job="linkly",route="/{code}"}[5m])))
   ```

   The first query is the slow share. Compare it with 1% (the budget).

2. Check whether one pod is slow or all of them:

   ```promql
   histogram_quantile(0.99, sum by (le, pod) (rate(http_request_duration_seconds_bucket{job="linkly",route="/{code}"}[5m])))
   ```

3. Check saturation:

   ```bash
   kubectl -n linkly top pods
   kubectl -n linkly get hpa linkly
   kubectl -n linkly get pods -o wide
   ```

   CPU near the request with the HPA at `maxReplicas` means overload. Memory near
   the 128Mi limit means restarts and cold caches.

4. Check the database, which is the only dependency of a redirect:

   ```bash
   kubectl -n linkly get cluster linkly-db
   kubectl -n linkly get pods -l cnpg.io/cluster=linkly-db -o wide
   ```

   A failover, a replica rebuilding, or a node under pressure all slow queries.

5. Read the logs for errors that accompany the slowdown:

   ```logql
   {namespace="linkly"} | json | level="ERROR"
   ```

   Timeouts in `err` point at the database. No errors points at CPU or the node.

## Mitigations

- **Overload:** raise `autoscaling.maxReplicas` or `replicaCount` in `values.yaml`
  and merge. Argo CD applies it.
- **Slow database:** wait for a failover to finish. If one node is under
  pressure, `kubectl cordon` it and delete the pod on it so Kubernetes
  reschedules it.
- **Bad release:** revert the `Deploy linkly sha-...` commit on `main`.
- **Noisy neighbor on the node:** check `kubectl top nodes` and move the pod.

## Escalate

- The page is still firing 30 minutes after the first mitigation.
- Slow redirects come with a database that reports healthy. That needs query
  analysis, not scaling.
- More than 50% of the 30-day budget is spent. Follow the
  [error budget policy](../error-budget-policy.md).
