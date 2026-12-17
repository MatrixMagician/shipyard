# 5. Collect logs with Alloy and store them in Loki

- **Status:** Accepted
- **Date:** 2026-12-17

## Context

Metrics tell us that linkly is failing. Logs tell us why. The SLO work in this
phase needs both in one place: an on-call engineer follows a burn-rate alert to
a Grafana dashboard and then needs the pod's log lines without leaving Grafana.

The platform runs on a laptop first. Whatever collects and stores logs must fit
beside Prometheus, Grafana, Argo CD and Postgres in a k3d cluster, and must map
to object storage in the cloud phases.

## Decision

Run Loki in single-binary mode in the `logging` namespace, one replica, with
filesystem storage and a 5Gi volume. Authentication is off, replication factor
is 1, and the index uses TSDB with schema v13. The compactor deletes data older
than 48 hours, which matches the two-day Prometheus retention. Every
scalable-mode component, the chunk and result caches, the gateway, the canary
and the Helm tests are switched off.

Run Grafana Alloy as a single-replica Deployment. It discovers pods through the
Kubernetes API, tails their logs through the API with `loki.source.kubernetes`,
and pushes to Loki. Each line carries the labels `namespace`, `pod`, `container`
and `app` (from `app.kubernetes.io/name`). Alloy needs read access to pods and
namespaces only, and mounts no host paths.

Grafana gets Loki as a second datasource, provisioned from the
kube-prometheus-stack values, next to the two Sloth SLO dashboards.

Alternatives considered:

- **EFK or OpenSearch:** full-text indexing of every line gives richer search,
  but Elasticsearch and OpenSearch need gigabytes of heap and a JVM per node.
  Loki indexes labels only, which keeps the footprint small and reuses the label
  model and Grafana UI we already run for metrics.
- **Promtail:** the agent most Loki guides use, but it is end of life. Alloy is
  its successor, ships the same pipeline stages, and also covers metrics and
  traces if later phases want one agent.
- **Fluent Bit:** small and mature, but it adds a second configuration language
  and a separate path to Loki. Alloy speaks Loki natively and is maintained with
  it.
- **Scalable or distributed Loki:** needed above roughly a terabyte a day and
  requires object storage. Single-binary runs as one StatefulSet pod and uses
  the same configuration schema, so the move later is a values change.
- **A DaemonSet reading `/var/log/pods`:** the usual collector layout, with
  node-local reads. It needs hostPath mounts and one pod per node. API tailing
  from one Deployment needs neither, at the cost of load on the API server.

## Consequences

- Loki holds a single copy of the data on one volume. A node loss or a deleted
  volume loses the logs. That is acceptable for a laptop and not for the cloud
  phases, which move to S3 and Azure Blob with a replicated deployment.
- Log retention and metric retention both cover 48 hours. A dashboard panel and
  its logs expire together, and the compactor deletes with a delay of a few
  hours, so storage runs slightly past 48 hours.
- One Alloy replica is a single point of failure for collection. A restart
  resumes from the API and can miss or repeat a short window of lines. Running
  more replicas would duplicate lines unless clustering is turned on.
- Tailing through the API puts every container's stream through the API server.
  This is fine for a few dozen pods and is the first thing to replace with a
  node-local DaemonSet if the cluster grows.
- Only the four labels are indexed, so queries filter on them and then grep the
  line. Adding a label per request attribute would blow up the index; keep
  high-cardinality fields in the log line.
- Grafana downloads the Sloth dashboards from grafana.com when its pod starts.
  The revisions are pinned, and a start without internet access fails the init
  step.
