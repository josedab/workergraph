---
title: Interactive API Reference
sidebar_position: 5
---

# Interactive API Reference

WorkerGraph provides an interactive API reference generated from the [OpenAPI 3.1 specification](https://github.com/workergraph/workergraph/blob/main/api/openapi.yaml).

## View the API Playground

👉 **[Open Interactive API Docs](/api/)**

The interactive docs are generated using [Redocly](https://redocly.com/) and allow you to explore all endpoints, request/response schemas, and authentication requirements.

## Generate Locally

To generate the interactive API docs locally:

```bash
make api-docs
```

This runs `@redocly/cli build-docs` against the OpenAPI spec and outputs the result to `website/static/api/index.html`.

## Validate the Spec

To lint and validate the OpenAPI specification:

```bash
make validate-api
```

## OpenAPI Spec

The raw OpenAPI 3.1 YAML specification is available at [`api/openapi.yaml`](https://github.com/workergraph/workergraph/blob/main/api/openapi.yaml) in the repository root.

You can also load it directly into tools like [Swagger Editor](https://editor.swagger.io/), [Insomnia](https://insomnia.rest/), or [Postman](https://www.postman.com/) for testing.
