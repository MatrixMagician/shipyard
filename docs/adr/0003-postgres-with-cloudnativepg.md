# 3. Run Postgres in-cluster with CloudNativePG

- **Status:** Accepted
- **Date:** 2026-12-17

## Context

linkly first kept links in process memory. With two replicas behind the
ingress, a link created on one pod was unknown to the other: Traefik's
round-robin sent every lookup to the pod that had not created it, so 10 of 10
create-then-resolve requests returned 404. Per-pod metrics in Prometheus showed
all creates on one pod and all lookups on the other.

The app needs one store that every replica shares, and the platform needs a
database story that later maps to managed services on AWS and Azure.

## Decision

Run Postgres in the cluster with the CloudNativePG operator, installed by Argo CD
in an earlier sync wave. The linkly chart declares a two-instance `Cluster`
(primary and streaming replica). The app reads its connection string from the
operator-generated `<name>-app` Secret, so no credentials are written by hand.

Alternatives considered:

- **Redis:** fits a key-value lookup, but durability is weaker and it gives no
  path to the managed relational databases the cloud phases will use.
- **A plain Postgres StatefulSet or Bitnami chart:** no automated failover,
  backups or replica management; the work CloudNativePG does would be ours.
- **Managed RDS / Azure Database now:** the local platform must run offline and
  free. Phase 5 adds Crossplane claims that pick the managed service per cloud.

## Consequences

- `/readyz` checks the database, so pods leave the Service during a database
  outage instead of serving errors; `/healthz` stays static so the outage does
  not cause restart loops.
- Schema setup runs at startup under a Postgres advisory lock, so replicas
  starting together do not race.
- On first sync the app may start before the database is ready. It retries for
  60 seconds, then exits and is restarted; the platform converges without manual
  ordering.
- Setting `postgres.enabled=false` falls back to the in-memory store, which is
  only correct with a single replica.
