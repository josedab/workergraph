---
title: Kubernetes and Helm
sidebar_position: 2
---

# Kubernetes and Helm

WorkerGraph includes a Helm chart at `deploy/helm/workergraph`.

## Install

```bash
cd workergraph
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
  resources:
    limits:
      cpu: 500m
      memory: 256Mi
    requests:
      cpu: 100m
      memory: 128Mi
  config:
    httpAddr: ":8080"
    databaseDriver: memory
    logLevel: info
    corsOrigins:
      - "http://localhost:3000"

dashboard:
  enabled: true
  image:
    repository: workergraph/workergraph-dashboard
    pullPolicy: IfNotPresent
    tag: latest
  service:
    type: ClusterIP
    port: 3000
  resources:
    limits:
      cpu: 300m
      memory: 256Mi
    requests:
      cpu: 100m
      memory: 128Mi

postgres:
  enabled: false
  image:
    repository: postgres
    tag: 16-alpine
  storage: 10Gi

ingress:
  enabled: false
  className: ""
  annotations: {}
    # kubernetes.io/ingress.class: nginx
    # cert-manager.io/cluster-issuer: letsencrypt-prod
  hosts:
    - host: workergraph.example.com
      paths:
        - path: /
          pathType: Prefix
          service: server
  tls: []
    # - secretName: workergraph-tls
    #   hosts:
    #     - workergraph.example.com
```

### Resource limits

Both the server and dashboard deployments have default resource requests and limits. Override them in your `values.yaml`:

```yaml
server:
  resources:
    limits:
      cpu: 1000m
      memory: 512Mi
    requests:
      cpu: 200m
      memory: 256Mi
```

### CORS origins

`server.config.corsOrigins` controls which browser origins can call the REST and GraphQL APIs. Set this to the dashboard URL or your custom frontend:

```yaml
server:
  config:
    corsOrigins:
      - "https://dashboard.example.com"
```

### Ingress

Enable ingress to expose WorkerGraph through your cluster's ingress controller:

```yaml
ingress:
  enabled: true
  className: nginx
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
  hosts:
    - host: workergraph.example.com
      paths:
        - path: /
          pathType: Prefix
          service: server
  tls:
    - secretName: workergraph-tls
      hosts:
        - workergraph.example.com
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
