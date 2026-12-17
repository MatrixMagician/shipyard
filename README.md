# Shipyard

A multi-cloud internal developer platform. One template gives a developer a new
service with CI, GitOps deployment to **AWS EKS** and **Azure AKS**, and SLO
dashboards and alerts. The platform underneath is tested by failing one cloud and
watching traffic move to the other.

> **Status:** Phases 1 (local platform) and 2 (SRE) are in place. See the [roadmap](#roadmap).

## Architecture (target)

```mermaid
flowchart LR
    dev[Developer] -->|golden-path template| repo[(GitHub repo)]
    repo -->|CI: test, scan, SBOM| ghcr[(GHCR)]
    repo -->|desired state| argo[Argo CD hub]
    argo -->|ApplicationSet| eks[EKS · AWS]
    argo -->|ApplicationSet| aks[AKS · Azure]
    dns[Route 53 health-checked failover] --> eks
    dns --> aks
    eks & aks --> prom[Prometheus · SLOs · Alertmanager]
    prom --> graf[Grafana]
```

## Phase 1: local platform

| Piece | Where | What it shows |
|---|---|---|
| `linkly` URL shortener (Go) | [`apps/linkly`](apps/linkly) | Graceful shutdown, health probes, Prometheus RED metrics with bounded label cardinality |
| Postgres (CloudNativePG) | [`deploy/charts/linkly/templates/database.yaml`](deploy/charts/linkly/templates/database.yaml) | Operator-managed primary + replica; every app replica shares one store; readiness follows the database |
| Container image | [`apps/linkly/Dockerfile`](apps/linkly/Dockerfile) | Multi-stage build, distroless, non-root |
| Helm chart | [`deploy/charts/linkly`](deploy/charts/linkly) | HPA, PDB, topology spread, read-only root FS, dropped capabilities, ServiceMonitor |
| Local cluster | [`platform/k3d`](platform/k3d) | 1 server + 2 agents, so PDBs and spreading actually mean something |
| GitOps | [`platform/argocd`](platform/argocd) | App-of-apps; only `root.yaml` is applied by hand; operators sync in an earlier wave |
| Observability | [`platform/argocd/apps/kube-prometheus-stack.yaml`](platform/argocd/apps/kube-prometheus-stack.yaml) | Prometheus, Alertmanager, Grafana |
| CI | [`.github/workflows/ci.yml`](.github/workflows/ci.yml) | SHA-pinned actions, Postgres-backed tests, Trivy gate, multi-arch image with SBOM and provenance |
| Delivery | `pin-image` job in [`ci.yml`](.github/workflows/ci.yml) | Commits the immutable `sha-<commit>` image tag to the chart; Argo CD deploys only images that exist |

## Phase 2: SRE

| Piece | Where | What it shows |
|---|---|---|
| SLOs as code | [`deploy/charts/linkly/slo/linkly.sloth.yaml`](deploy/charts/linkly/slo/linkly.sloth.yaml) | 99.9% availability and 99% of redirects under 250ms over 30 days; Sloth generates the rules, CI fails if they drift |
| Burn-rate alerts | [`slo/tests.yaml`](deploy/charts/linkly/slo/tests.yaml) | Multi-window page and ticket alerts, unit-tested with promtool: 0.8x burn stays quiet, 5x tickets, 10x and 20x page |
| Blind-spot alert | [`templates/alerts.yaml`](deploy/charts/linkly/templates/alerts.yaml) | Pages when no replica is ready, the outage the app-side SLI cannot see |
| Runbooks | [`docs/runbooks`](docs/runbooks) | Linked from every alert's `runbook_url` |
| Error budget policy | [`docs/error-budget-policy.md`](docs/error-budget-policy.md) | What happens at 50% and 100% of budget spent |
| Logs | [`platform/argocd/apps/loki.yaml`](platform/argocd/apps/loki.yaml), [`alloy.yaml`](platform/argocd/apps/alloy.yaml) | Loki single binary, Alloy tails pods through the API; linkly logs the cause of every 500 |
| Dashboards | [`kube-prometheus-stack.yaml`](platform/argocd/apps/kube-prometheus-stack.yaml) | Sloth SLO dashboards and the Loki datasource in Grafana; Prometheus keeps 31 days for the 30-day window |

### Run it

Requires Docker, [k3d](https://k3d.io), kubectl and Helm.

```bash
make up                 # cluster + Argo CD + GitOps hand-off
make argocd-password    # then: make argocd-ui  -> https://localhost:8443 (user: admin)
make grafana-ui         # http://localhost:3000
```

Try the app once Argo CD reports `linkly` healthy:

```bash
curl -s -X POST http://linkly.localhost:8081/api/links -d '{"url":"https://example.com"}'
curl -i http://linkly.localhost:8081/<code>
```

`make test`, `make lint` and `make slo-check` run the same checks as CI. After
editing the Sloth spec, `make slo` regenerates the rules. To include the Postgres
store tests, point `LINKLY_TEST_DATABASE_URL` at a disposable database. `make down` removes everything.

## Roadmap

- [x] **1. Local platform:** sample service, Postgres via CloudNativePG, Helm, k3d, Argo CD, Prometheus/Grafana, CI
- [x] **2. SRE:** SLOs as code (Sloth), multi-window burn-rate alerts, runbooks, error budget policy, Loki
- [ ] **3. Cloud infra:** Terraform modules for EKS and AKS behind one interface, GitHub OIDC to both clouds, Infracost, Checkov
- [ ] **4. Multi-cluster:** Argo CD ApplicationSets across EKS + AKS, Route 53 failover
- [ ] **5. Developer platform:** Backstage golden-path template, Crossplane database claims, Kyverno policies
- [ ] **6. Game day:** k6 load test, kill a cloud, postmortem

## Decisions

Architecture decision records live in [`docs/adr`](docs/adr).

## Cost

Phase 1 runs on a laptop for free. Cloud phases are designed to be ephemeral:
the AKS control plane is free on the Free tier, while the EKS control plane costs
about $0.10/hour. Clusters are created for a demo and destroyed afterwards.
