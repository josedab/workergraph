---
slug: mcp-server-infrastructure-tooling
title: "Building an MCP Server for Infrastructure Tooling"  
authors:
  - name: WorkerGraph Team
    title: Maintainers
tags: [MCP, AI-agents, infrastructure, go, tutorial]
description: "How we built WorkerGraph's MCP server in Go — tool design, JSON-RPC implementation, and why infrastructure tools need agent-native interfaces."
---

AI agents can read code, docs, tickets, and databases all day long and still fail on the operational question that matters at 2 a.m.: why are billing emails delayed?

That is not because the agent is stupid. It is because most infrastructure tooling was not designed to answer in the right shape.

A dashboard is great for a human who already knows where to look. An agent needs something else. It needs explicit tools, typed inputs, stable resource names, and structured outputs that preserve operational relationships instead of flattening them into screenshots and prose.

That is why MCP matters for infrastructure.

The ecosystem is moving fast. One 2026 state-of-the-ecosystem writeup puts MCP SDK downloads at 97 million, up from roughly 2 million at launch in November 2024, and counts more than 12,000 servers, up from about 1,000 in early 2025 ([Ooty, 2026](https://ooty.io/blog/state-of-mcp-ecosystem-2026)). Whether every number lands exactly where the market eventually settles is less important than the direction: agent-native tooling is becoming normal, quickly.

We built WorkerGraph’s MCP server because queue incidents are a perfect example of where this model wins. An agent should be able to ask for a queue snapshot, list incidents, inspect workers, and correlate ownership without screen-scraping Sidekiq Web or reverse-engineering ad hoc REST responses.

This post walks through the implementation in WorkerGraph’s Go codebase and explains the design choices behind it.

## Why infrastructure tools need agent-native interfaces

Traditional infrastructure products assume one of two consumers:

1. a human in a UI
2. a script hitting an HTTP API

Agents sit awkwardly between those modes. They are more dynamic than scripts and more structured than humans. They need to discover what tools exist, understand the argument schema, call them safely, and reason over the result.

That is especially important for operational systems. If the question is “why are billing emails delayed?”, the useful answer is not a PNG of a dashboard. It is a structured object containing queue state, incident evidence, worker context, and ownership links.

WorkerGraph already had those concepts in its domain layer. MCP gave us a clean way to surface them.

## The server is thin on purpose

The `Server` type in `internal/api/mcp/server.go` is intentionally small:

```go
type Server struct {
queues    store.QueueStore
jobs      store.JobStore
attempts  store.AttemptStore
workers   store.WorkerStore
incidents store.IncidentStore
policies  store.PolicyStore
owners    store.OwnerStore
}
```

This is one of our favorite design choices in the project. The MCP layer does not invent a second data model. It depends on the same stores the rest of the application uses.

That matters because it keeps the agent surface aligned with the operational model. If a queue has `RetryRate`, `BacklogDepth`, `OwnerID`, and incident relationships in the domain layer, the MCP server can expose those facts directly instead of reassembling them from custom SQL or presentation code.

The server is mounted alongside the REST and GraphQL surfaces in the main HTTP server:

```go
graphqlServer := graphqlapi.NewServer(queues, jobs, attempts, workers, pools, incidents, policies, owners)
mcpServer := mcp.NewServer(queues, jobs, attempts, workers, incidents, policies, owners)

mux := http.NewServeMux()
mux.Handle("/graphql", graphqlServer.Handler())
mux.Handle("/mcp", mcpServer.HTTPHandler())
mux.Handle("/", restRouter)
```

That keeps MCP a peer interface, not a bolt-on demo endpoint.

## Supporting both HTTP and stdio

WorkerGraph’s MCP server exposes two transport modes.

The HTTP handler is straightforward:

```go
func (s *Server) HTTPHandler() http.Handler {
return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
if r.Method != http.MethodGet && r.Method != http.MethodPost {
w.WriteHeader(http.StatusMethodNotAllowed)
return
}
payload, err := s.snapshot(r.Context())
if err != nil {
w.WriteHeader(http.StatusInternalServerError)
_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
return
}
w.Header().Set("Content-Type", "application/json")
_ = json.NewEncoder(w).Encode(payload)
})
}
```

That path is useful for simple integrations and quick inspection.

For actual MCP clients, stdio matters more. The server also supports newline-delimited JSON-RPC over stdin/stdout:

```go
func (s *Server) ServeStdio(ctx context.Context) error {
scanner := bufio.NewScanner(os.Stdin)
encoder := json.NewEncoder(os.Stdout)
encoder.SetEscapeHTML(false)
for {
select {
case <-ctx.Done():
return nil
default:
}
if !scanner.Scan() {
if err := scanner.Err(); err != nil {
return err
}
return nil
}
line := strings.TrimSpace(scanner.Text())
if line == "" {
continue
}
response, err := s.dispatch(ctx, line)
if err != nil {
return err
}
if err := encoder.Encode(response); err != nil {
return err
}
}
}
```

We like the simplicity here. No extra RPC framework. No giant abstraction stack. Just a scanner, an encoder, and explicit dispatch.

The limitation is equally clear: this is a minimal implementation. It assumes line-delimited requests, does not yet layer in authentication or multi-tenant policy checks at the transport edge, and keeps the protocol support intentionally narrow.

That is okay for where WorkerGraph is right now. Infrastructure tooling gets dangerous when it tries to be broad before it is legible.

## Dispatching the MCP protocol explicitly

The dispatch logic is plain JSON parsing plus method routing:

```go
switch method {
case "initialize":
return rpcResult(id, map[string]any{
"protocolVersion": "2024-11-05",
"serverInfo":      map[string]any{"name": "workergraph-mcp", "version": "1.0.0"},
"capabilities":    map[string]any{"tools": map[string]any{}},
}), nil
case "snapshot", "resources/read":
payload, err := s.snapshot(ctx)
if err != nil {
return nil, err
}
return rpcResult(id, payload), nil
case "tools/list":
return rpcResult(id, map[string]any{"tools": s.toolsList()}), nil
case "tools/call":
return s.handleToolCall(ctx, id, request)
}
```

There is something refreshing about infrastructure code that makes its protocol support obvious. You can read this and know what the server does.

We intentionally support a small set of operations:

- initialize
- read a snapshot/resource
- list tools
- call a tool

That is enough to make the server useful to agents while avoiding the temptation to surface every internal capability before we understand the safety story.

## Tool design: narrow verbs, typed schemas, read-only data

The tool list is where the interface gets opinionated.

Here is part of the real implementation:

```go
func (s *Server) toolsList() []map[string]any {
return []map[string]any{
{
"name":        "snapshot",
"description": "Return a full read-only WorkerGraph snapshot.",
"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
},
{
"name":        "list_queues",
"description": "List queues with optional environment, status, technology, limit, and offset filters.",
"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"environment": map[string]any{"type": "string"}, "status": map[string]any{"type": "string"}, "technology": map[string]any{"type": "string"}, "limit": map[string]any{"type": "integer"}, "offset": map[string]any{"type": "integer"}}},
},
{
"name":        "get_queue",
"description": "Fetch a single queue by id.",
"inputSchema": map[string]any{"type": "object", "required": []string{"id"}, "properties": map[string]any{"id": map[string]any{"type": "string"}}},
},
}
}
```

A few principles guided this design.

### 1. Keep the verbs operational

We exposed `snapshot`, `list_queues`, `get_queue`, `list_workers`, and `list_incidents`. Those are the things an agent actually needs in an investigation.

We did **not** expose mutation tools yet.

That is not because actions are uninteresting. Remediation will eventually matter a lot. It is because read-first infrastructure tooling is dramatically safer and more useful than prematurely letting an agent “fix” production.

### 2. Make schemas explicit

The `inputSchema` objects are not glamorous, but they are essential. Agents need to know which arguments are legal and which are required.

`get_queue` is a good example. It requires an `id`. If that is missing, the server responds with a proper JSON-RPC error:

```go
if queueID == "" {
return rpcError(id, -32602, "missing required argument: id"), nil
}
```

That is a small piece of ergonomics that matters a lot. Good tool design is mostly about making the valid path easy and the invalid path obvious.

### 3. Return structured content, not just text

Tool results include both human-readable text and machine-usable payloads:

```go
func toolResult(message string, payload map[string]any) map[string]any {
return map[string]any{
"content":           []map[string]any{{"type": "text", "text": message}},
"structuredContent": payload,
}
}
```

That is exactly what infrastructure tools for agents should do. A sentence is nice. A typed object is what makes reasoning possible.

## A real interaction flow

Against a populated WorkerGraph instance, the interaction pattern is simple.

### 1. Initialize

```json
{"jsonrpc":"2.0","id":1,"method":"initialize"}
```

The server returns protocol info and tool capability metadata.

### 2. Discover tools

```json
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
```

The result includes tool names like `snapshot`, `list_queues`, `get_queue`, `list_workers`, and `list_incidents`, along with their JSON schemas.

### 3. Ask a focused operational question

```json
{
  "jsonrpc":"2.0",
  "id":3,
  "method":"tools/call",
  "params":{
    "name":"list_incidents",
    "arguments":{
      "severity":"SEV1",
      "limit":10
    }
  }
}
```

The server routes that call through `handleToolCall`, builds typed filters, queries the incident store, and returns a tool result with both a text message and structured incident data.

### 4. Drill into a queue

```json
{
  "jsonrpc":"2.0",
  "id":4,
  "method":"tools/call",
  "params":{
    "name":"get_queue",
    "arguments":{
      "id":"billing-emails"
    }
  }
}
```

The relevant code path is very direct:

```go
case "get_queue":
queueID := stringArg(arguments, "id")
if queueID == "" {
return rpcError(id, -32602, "missing required argument: id"), nil
}
queue, err := s.queues.GetQueue(ctx, queueID)
if err != nil {
return nil, err
}
return rpcResult(id, toolResult(fmt.Sprintf("Loaded queue %s.", queue.ID), map[string]any{"data": queue})), nil
```

That is the whole point. The agent does not need a browser tab. It needs a stable operational object.

## Safety comes from intentional constraints

When people hear “AI agents” and “infrastructure” in the same sentence, their blood pressure should rise a little. Ours does.

That is why the current MCP surface is conservative.

### Read-only by default

The available tools only read state. They do not pause queues, replay dead letters, scale workers, or approve remediations. We are very comfortable with that decision.

### Typed input schemas

Arguments are constrained and documented. That helps agents, and it also helps humans audit what the tool is allowed to do.

### Narrow domain surface

The server exposes queue, worker, incident, policy, and owner data. That is enough for operational understanding without turning the MCP interface into a dump of every internal type in the codebase.

### Honest limitations

The safety story is good, but not complete.

- The HTTP handler does not yet enforce authentication itself.
- `snapshot` can return a large payload for bigger environments.
- The protocol support is intentionally minimal.
- There is no write path with policy-aware approval yet.

We are fine saying that plainly. Infrastructure interfaces should earn their way into more power.

## Why MCP fits WorkerGraph unusually well

Many products are adding MCP by wrapping existing REST endpoints and calling it a day. Sometimes that is enough. Often it is thin.

WorkerGraph is a better fit than most because the underlying model is already operationally structured. The queue, job, attempt, worker, incident, policy, and owner types already exist. The detection engine already produces evidence-backed incidents. The system already thinks in relationships.

MCP is not rescuing an unstructured product. It is giving that structured model an agent-native interface.

That distinction matters. If you hand an agent a random collection of logs and dashboards, it will still spend most of its effort reconstructing context. If you hand it typed tools over an operational graph, it can spend more effort on actual reasoning.

## Where this goes next

We think the future of infrastructure tooling has at least three layers:

1. raw telemetry collection
2. operational modeling
3. agent-native access

The first layer is crowded. The second is where WorkerGraph lives. The third is what MCP unlocks.

The next obvious steps are not “more tools” in the abstract. They are better operational questions and safer workflows.

- richer graph-aware queries
- incident explanation tools
- remediation planning with policy gates
- ownership-aware escalation context
- read/write separation with explicit approvals

The important part is sequence. We want agents to understand the system before they act on it.

That is why we built the MCP server the way we did: thin, explicit, typed, read-only, and grounded in the same domain model as the rest of WorkerGraph.

Infrastructure tools do not need agent support as a marketing checkbox. They need interfaces that let agents operate on real operational objects. For queue systems, that means moving beyond dashboards and into structured answers.

“Why are billing emails delayed?” should not require a scavenger hunt.

An agent-native operational graph is how we start fixing that.
