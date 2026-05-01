# Deployment

This directory contains deployment configurations for WorkerGraph across different infrastructure strategies.

## Deployment Options

| Strategy | Directory | Best For |
| --- | --- | --- |
| **Helm** | [`helm/`](helm/) | Kubernetes clusters with Helm package manager. Production-ready chart with configurable values. |
| **Kubernetes CRDs** | [`k8s/`](k8s/) | Kubernetes clusters using raw manifests and Custom Resource Definitions. Useful when Helm is not available. |
| **Terraform** | [`terraform/`](terraform/) | Infrastructure-as-code provisioning of supporting resources (e.g., AWS RDS). Pair with Helm or K8s for the application layer. |

## Choosing a Strategy

- **Helm** is the recommended approach for most Kubernetes deployments. It provides templated values, upgrade management, and rollback support.
- **Kubernetes CRDs** are useful if you prefer raw manifests or need to integrate with an existing operator-based workflow. Includes `WorkerGraphConfig` and `WorkerGraphScaler` CRDs.
- **Terraform** provisions infrastructure dependencies (databases, networking). Use it alongside Helm or K8s manifests to deploy the WorkerGraph application itself.

## Getting Started

Each subdirectory contains its own README with prerequisites, configuration options, and usage examples. See the individual READMEs for detailed instructions.
