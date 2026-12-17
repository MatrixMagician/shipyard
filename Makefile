CLUSTER     := shipyard
ARGOCD_CHART_VERSION := 10.20.12
APP_DIR     := apps/linkly
CHART_DIR   := deploy/charts/linkly

.DEFAULT_GOAL := help

.PHONY: help
help: ## List targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-14s %s\n", $$1, $$2}'

.PHONY: up
up: ## Create the local k3d cluster, install Argo CD, and hand over to GitOps
	k3d cluster create --config platform/k3d/cluster.yaml
	helm upgrade --install argocd argo-cd --repo https://argoproj.github.io/argo-helm \
		--version $(ARGOCD_CHART_VERSION) --namespace argocd --create-namespace --wait
	kubectl apply -f platform/argocd/root.yaml
	@echo "Argo CD admin password: make argocd-password"

.PHONY: down
down: ## Delete the local cluster
	k3d cluster delete $(CLUSTER)

.PHONY: argocd-password
argocd-password: ## Print the initial Argo CD admin password
	@kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d; echo

.PHONY: argocd-ui
argocd-ui: ## Port-forward Argo CD to https://localhost:8443
	kubectl -n argocd port-forward svc/argocd-server 8443:443

.PHONY: grafana-ui
grafana-ui: ## Port-forward Grafana to http://localhost:3000
	kubectl -n monitoring port-forward svc/kube-prometheus-stack-grafana 3000:80

.PHONY: test
test: ## Run Go tests with the race detector
	cd $(APP_DIR) && go test -race ./...

.PHONY: lint
lint: ## Vet Go code and lint/render the Helm chart
	cd $(APP_DIR) && go vet ./...
	helm lint $(CHART_DIR)
	helm template linkly $(CHART_DIR) --set ingress.enabled=true > /dev/null

.PHONY: slo
slo: ## Regenerate the PrometheusRule from the Sloth spec (Docker)
	scripts/slo.sh generate

.PHONY: slo-check
slo-check: ## Fail on SLO rule drift, then promtool check and unit tests (Docker)
	scripts/slo.sh check

.PHONY: image
image: ## Build the container image locally
	docker build -t ghcr.io/matrixmagician/linkly:dev $(APP_DIR)
