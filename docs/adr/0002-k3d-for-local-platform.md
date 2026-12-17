# 2. Use k3d for the local platform

- **Status:** Accepted
- **Date:** 2026-12-17

## Context

Most development should happen without paying for cloud clusters, but the local
setup must be close enough to EKS/AKS that the same Argo CD config and Helm
charts work unchanged.

## Decision

Use k3d (k3s in Docker) with one server and two agents. It starts in under a
minute, ships an ingress controller (Traefik) and a load balancer, and multiple
nodes make PodDisruptionBudgets and topology spread constraints testable.

kind was the alternative. It is closer to upstream Kubernetes but needs an extra
ingress controller and port mapping setup for the same result.

## Consequences

- Traefik is the local ingress class; the cloud clusters will use their own
  ingress (AWS Load Balancer Controller, Application Gateway for Containers), so
  ingress class stays a per-environment value.
- k3s differs from EKS/AKS in storage classes and CNI; anything depending on them
  is verified in the cloud phases, not locally.
