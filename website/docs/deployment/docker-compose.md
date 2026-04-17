---
title: Docker Compose Deployment
sidebar_position: 1
---

# Docker Compose Deployment

The repository ships with a production-style local deployment in `docker-compose.yml`.

## Default file

```yaml
version: "3.9"
services:
  server:
    build:
      context: .
      dockerfile: Dockerfile
    ports:
      - "8080:8080"
    environment:
      - WG_DATABASE_DRIVER=memory
      - WG_SERVER_HTTP_ADDR=:8080
      - WG_SERVER_CORS_ORIGINS=http://localhost:3000
      - WG_ADAPTERS_SIDEKIQ_ENABLED=true
      - WG_ADAPTERS_CELERY_ENABLED=true
      - WG_ADAPTERS_BULLMQ_ENABLED=true
    volumes:
      - ./workergraph.yaml:/etc/workergraph/workergraph.yaml:ro
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:8080/health"]
      interval: 10s
      timeout: 5s
      retries: 5
      start_period: 10s
    restart: unless-stopped

  dashboard:
    build:
      context: .
      dockerfile: Dockerfile.dashboard
    ports:
      - "3000:3000"
    environment:
      - NEXT_PUBLIC_API_URL=http://localhost:8080
    depends_on:
      server:
        condition: service_healthy
    healthcheck:
      test: ["CMD", "curl", "-f", "http://localhost:3000"]
      interval: 10s
      timeout: 5s
      retries: 5
      start_period: 15s
    restart: unless-stopped

  postgres:
    image: postgres:16-alpine
    ports:
      - "5432:5432"
    environment:
      - POSTGRES_USER=${POSTGRES_USER:-workergraph}
      - POSTGRES_PASSWORD=${POSTGRES_PASSWORD:-workergraph}
      - POSTGRES_DB=${POSTGRES_DB:-workergraph}
    volumes:
      - pgdata:/var/lib/postgresql/data
    profiles:
      - postgres

volumes:
  pgdata:
```

## Start the default stack

```bash
cd workergraph
docker compose up -d
```

## Start with Postgres profile

```bash
docker compose --profile postgres up -d
```

## Operational checks

```bash
curl http://localhost:8080/health
curl http://localhost:8080/v1/queues
open http://localhost:3000
```

## Volume and config considerations

- mount `workergraph.yaml` read-only
- persist Postgres with the `pgdata` named volume
- set `NEXT_PUBLIC_API_URL` to the externally reachable server URL for the dashboard
