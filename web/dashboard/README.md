# WorkerGraph Dashboard

The operator dashboard for [WorkerGraph](../../README.md) — a real-time UI for monitoring distributed worker pools, queues, incidents, and policies.

Built with **Next.js 14** (App Router), **React Query**, and **Tailwind CSS**.

## Features

- **Queue overview** — Live list of all queues with status, risk score, backlog depth, and technology.
- **Incident tracker** — View active and resolved incidents with severity, affected queues, and findings.
- **Worker inspector** — Monitor workers by status, pool, host, and occupancy.
- **Policy browser** — Review configured operational policies and approval modes.
- **Responsive sidebar** — Navigation across all views with active-state highlighting.

## Architecture

```
src/
├── app/               # Next.js App Router pages
│   ├── page.tsx        # Dashboard home (queue list)
│   ├── queues/         # Queue detail views
│   ├── incidents/      # Incident list and detail views
│   ├── workers/        # Worker list view
│   └── policies/       # Policy list view
├── components/         # Shared UI components
│   ├── DataTable.tsx    # Generic sortable data table
│   ├── EmptyState.tsx   # Empty-state placeholder
│   ├── ErrorState.tsx   # Error boundary fallback
│   ├── LoadingSkeleton.tsx  # Loading skeleton
│   ├── Sidebar.tsx      # App sidebar navigation
│   ├── StatsCard.tsx    # Metric summary card
│   └── StatusBadge.tsx  # Colored status pill
└── lib/
    ├── api.ts          # Typed API client for the WorkerGraph REST API
    ├── format.ts       # Display formatting utilities
    └── providers.tsx   # React Query provider setup
```

## API contract

The dashboard communicates with the WorkerGraph server via its REST API. All requests go to the base URL configured via `NEXT_PUBLIC_API_URL`.

| Endpoint | Method | Dashboard usage |
| --- | --- | --- |
| `/v1/queues` | GET | Queue list page |
| `/v1/queues/{id}` | GET | Queue detail page |
| `/v1/workers` | GET | Workers page |
| `/v1/incidents` | GET | Incidents list page |
| `/v1/incidents/{id}` | GET | Incident detail page |
| `/v1/jobs/{id}` | GET | Job detail (from queue drill-down) |
| `/v1/policies` | GET | Policies page |
| `/v1/adapters/health` | GET | Adapter health display |
| `/health` | GET | Server health check |

See `src/lib/api.ts` for the full typed client and response interfaces.

## Environment variables

| Variable | Default | Description |
| --- | --- | --- |
| `NEXT_PUBLIC_API_URL` | `http://localhost:8080` | WorkerGraph server base URL |

Copy `.env.example` to `.env.local` and adjust as needed.

## Development setup

**Prerequisites**: Node.js (see `.nvmrc` for version).

```bash
# Install dependencies
npm install

# Start the dev server (http://localhost:3000)
npm run dev

# Run tests
npm test

# Lint
npm run lint

# Production build
npm run build
npm start
```

### Running with the WorkerGraph server

Start the backend first, then the dashboard:

```bash
# Terminal 1 — Start the server
make run

# Terminal 2 — Start the dashboard
cd web/dashboard
npm run dev
```

The dashboard will connect to the server at `NEXT_PUBLIC_API_URL` (default: `http://localhost:8080`).

### Running with Docker Compose

From the repository root:

```bash
docker compose up
```

This starts both the server and the dashboard. The dashboard is available at `http://localhost:3000`.

