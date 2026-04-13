---
title: AI Agent Integration
sidebar_position: 3
---

# AI Agent Integration

WorkerGraph exposes a read-only MCP server so AI agents can inspect queue and worker state without mutating production systems.

## What the current OSS build exposes

The stdio MCP server currently supports these tools:

- `snapshot`
- `list_queues`
- `get_queue`
- `list_workers`
- `list_incidents`

## Start the MCP server

```bash
cd /Users/josedab/Code/yc-26-startup-ideas/workergraph
go run ./cmd/cli mcp
```

That starts the server on stdio.

## Initialize over JSON-RPC

```json
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}
```

Example response:

```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": {
    "protocolVersion": "2024-11-05",
    "serverInfo": {
      "name": "workergraph-mcp",
      "version": "1.0.0"
    },
    "capabilities": {
      "tools": {}
    }
  }
}
```

## List tools

```json
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
```

## Call a tool

List production queues:

```json
{
  "jsonrpc": "2.0",
  "id": 3,
  "method": "tools/call",
  "params": {
    "name": "list_queues",
    "arguments": {
      "environment": "prod",
      "limit": 10
    }
  }
}
```

## HTTP access

WorkerGraph also exposes `/mcp` over HTTP. In the current implementation, that endpoint returns a snapshot payload for `GET` or `POST` requests.

```bash
curl http://localhost:8080/mcp | jq
```

Use stdio for tool calls and `/mcp` when you want a simple snapshot over HTTP.

## Claude Desktop example

```json
{
  "mcpServers": {
    "workergraph": {
      "command": "go",
      "args": [
        "run",
        "/Users/josedab/Code/yc-26-startup-ideas/workergraph/cmd/cli",
        "mcp"
      ]
    }
  }
}
```

## Safety model

The current MCP implementation is read-only:

- no mutation tools are exposed
- remediation approval is not available over MCP
- tool responses are structured for inspection, not action execution
