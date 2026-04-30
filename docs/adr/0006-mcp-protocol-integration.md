# ADR-0006: MCP Protocol Integration

## Status

Accepted

## Context

WorkerGraph exposes its data via REST and GraphQL APIs. We evaluated adding Model Context Protocol (MCP) support to allow AI assistants and LLM-based tools to query WorkerGraph data through a standardized protocol.

Key considerations:
- MCP provides a structured way for AI tools to discover and invoke capabilities.
- The protocol uses JSON-RPC 2.0 over HTTP, which aligns with our existing HTTP server.
- Competing approaches include custom function-calling schemas or OpenAPI-based tool use.

## Decision

We implement an MCP server (`internal/api/mcp`) that exposes WorkerGraph resources as MCP tools. The MCP server:

- Registers tools for querying queues, jobs, workers, incidents, policies, and owners.
- Accepts standard MCP `tools/list` and `tools/call` requests.
- Reuses the same store interfaces as REST and GraphQL, ensuring data consistency.
- Is mounted at `/mcp` on the main HTTP server with the same security middleware.

## Consequences

### Positive

- AI assistants (e.g., Copilot, Claude) can query WorkerGraph data natively via MCP.
- The implementation reuses existing store interfaces — no new data access patterns.
- MCP's tool discovery (`tools/list`) provides self-documenting API surface for AI clients.
- Shared security middleware ensures MCP endpoints have the same auth/rate-limiting as REST.

### Negative

- MCP is a relatively new protocol; client ecosystem is still maturing.
- Adds another API surface to maintain and document.
- JSON-RPC 2.0 framing adds slight overhead compared to direct REST calls.

### Neutral

- MCP and REST/GraphQL serve different audiences (AI tools vs. human developers/dashboards).
- The MCP server is stateless and lightweight — minimal operational overhead.
