---
title: Kubernetes and Helm
sidebar_position: 2
---

# Kubernetes and Helm

WorkerGraph includes a Helm chart at `deploy/helm/workergraph`.

## Install

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph
helm upgrade --install workergraph ./deploy/helm/workergraph
```

## Key values

```yaml
replicaCount: 1

server:
  image:
    repository: workergraph/workergraph-server
    pullPolicy: IfNotPresent
    tag: latest
  service:
    type: ClusterIP
    port: 8080
  config:
    httpAddr: ":8080"
    databaseDriver: memory
    logLevel: info

dashboard:
  enabled: true
  image:
    repository: workergraph/workergraph-dashboard
    pullPolicy: IfNotPresent
    tag: latest
  service:
    type: ClusterIP
    port: 3000

postgres:
  enabled: false
  image:
    repository: postgres
    tag: 16-alpine
  storage: 10Gi
```

## Deployment topology

```mermaid
flowchart TD
  A[Ingress / Service] --> B[workergraph-server Deployment]
  A --> C[workergraph-dashboard Deployment]
  B --> D[ConfigMap mounted at /etc/workergraph/workergraph.yaml]
  C --> E[NEXT_PUBLIC_API_URL points to server service]
  F[Optional postgres] --> B
```

## What the chart creates

- server `Deployment`
- dashboard `Deployment` when `dashboard.enabled=true`
- server `Service`
- dashboard `Service`
- config `ConfigMap`

## Verify

```bash
kubectl get deploy,svc | grep workergraph
kubectl port-forward svc/workergraph-workergraph-server 8080:8080
kubectl port-forward svc/workergraph-workergraph-dashboard 3000:3000
```
