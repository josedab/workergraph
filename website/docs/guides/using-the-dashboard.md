---
title: Using the Dashboard
sidebar_position: 2
---

# Using the Dashboard

The WorkerGraph dashboard lives in `web/dashboard` and is built with Next.js 14, TypeScript, Tailwind, and TanStack Query.

## Start it locally

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph/web/dashboard
npm install
NEXT_PUBLIC_API_URL=http://localhost:8080 npm run dev
```

Open:

```text
http://localhost:3000
```

## Main views

### Overview

The landing page summarizes:

- total queues
- active incidents
- total workers
- policy count
- highest-risk queue
- average worker occupancy
- adapter health

### Queues

The queues page shows:

- name and queue id
- technology and environment
- status
- risk score
- backlog depth
- retry rate
- drain ETA

This is the page to use when you want to rank queue pressure quickly.

### Workers

The workers page shows:

- worker id
- pool id
- technology
- host and region
- status
- occupancy
- last heartbeat

Use it to spot offline workers, busy pools, and saturation.

### Incidents

The incidents page shows:

- incident id
- incident type
- severity
- status
- linked queues
- first seen timestamp

It also exposes status and severity filters.

### Policies

The policies page shows:

- policy id
- action type
- scope
- approval mode
- max batch size
- policy conditions

## How the dashboard gets data

Every screen calls the REST API directly through `src/lib/api.ts`.

```mermaid
flowchart LR
  A[Next.js page] --> B[TanStack Query]
  B --> C[REST API]
  C --> D[WorkerGraph store]
```

## What to check first during an incident

1. open **Overview** for platform health
2. open **Queues** sorted by risk score
3. open **Incidents** filtered to `active`
4. inspect **Workers** for heartbeat gaps or occupancy spikes
5. check **Policies** before creating remediation plans
