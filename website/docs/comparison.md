---
id: comparison
title: Why WorkerGraph
sidebar_position: 8
---

# Why WorkerGraph

WorkerGraph is not trying to replace every queue-specific UI. It solves the cross-system observability problem that those tools leave behind.

## Comparison table

| Tool | Best at | Limits compared to WorkerGraph |
| --- | --- | --- |
| Sidekiq Web | Sidekiq-only queue inspection | no unified model across Celery and BullMQ |
| Celery Flower | Celery task visibility | no shared graph across worker stacks |
| Bull Board | BullMQ administration | no cross-platform ownership, incidents, or MCP surface |
| Temporal UI | Temporal-native workflows | optimized for Temporal, not heterogeneous worker fleets |
| Datadog / Grafana | metrics and dashboards | requires you to build the queue semantics yourself |
| Honeycomb | event exploration | not a first-class worker control plane |
| WorkerGraph | queue + worker operational graph | focused on worker systems, not general observability |

## What makes WorkerGraph different

- one schema across multiple worker systems
- queryable graph instead of isolated queue screens
- AI-readable MCP interface
- built-in detector model for queue operations
- remediation planning linked to incidents and policies
