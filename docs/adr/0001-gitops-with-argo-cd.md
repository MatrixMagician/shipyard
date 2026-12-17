# 1. Deliver with GitOps using Argo CD

- **Status:** Accepted
- **Date:** 2026-12-17

## Context

The platform deploys to several clusters (local k3d, EKS, AKS). CI pushing
straight to each cluster would need cluster credentials in CI, would not detect
drift, and would make "what is running where" hard to answer.

## Decision

Git is the source of truth for cluster state. Argo CD runs in-cluster and pulls.
An app-of-apps root (`platform/argocd/root.yaml`) is the only manifest applied
by hand; it later becomes an ApplicationSet that targets EKS and AKS from one hub.

Flux was the main alternative. Argo CD was chosen for its UI (useful in demos and
incident review), ApplicationSet generators for multi-cluster fan-out, and its
sync-wave ordering.

## Consequences

- CI needs only registry credentials, never cluster credentials.
- Manual `kubectl` changes are reverted by self-heal, which forces changes through review.
- Image tags: phase 1 tracks the `main` tag with `pullPolicy: Always`. This is
  not reproducible, and will be replaced by CI committing immutable SHA tags
  (or Argo CD Image Updater) before the cloud phases.
