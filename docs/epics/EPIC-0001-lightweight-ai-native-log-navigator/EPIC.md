# EPIC-0001: Lightweight AI-Native Log Navigator MVP

## Goal

Build a lightweight developer tool that makes application logs efficiently usable by coding agents like Cursor, Codex, and ChatGPT.

The product sits between application logs and the AI agent. Instead of pasting huge raw logs into the model, the agent queries a compact, structured log system that returns relevant events, timelines, and surrounding context.

## Core value

- ingest structured logs from apps, files, streams, and OTLP
- normalize records into a queryable internal event model
- group events by correlation IDs and logical actions
- expose focused query primitives for humans and AI agents
- export compact AI bundles instead of raw log dumps

## MVP scope

In scope:

- NDJSON/file/stdin ingestion
- OTLP log input
- local append-only persistence
- canonical event model and normalization
- query primitives for failures, timelines, context, related events, run events, search, and AI bundles
- CLI
- MCP server
- minimal local UI
- field mapping/config for existing application logs

Out of scope:

- metrics
- traces as a full first-class product area
- alerting
- production dashboards
- team auth/RBAC
- cloud multi-tenant hosting
- distributed storage or SIEM-style analytics

## Canonical event model

Each event supports:

```json
{
  "event_id": "internal unique id",
  "ts": "ISO timestamp",
  "service": "string",
  "env": "string",
  "level": "debug|info|warn|error",
  "message": "string",
  "run_id": "string|null",
  "action_id": "string|null",
  "parent_action_id": "string|null",
  "entity_id": "string|null",
  "trace_id": "string|null",
  "request_id": "string|null",
  "component": "string|null",
  "op": "string|null",
  "phase": "start|progress|success|failed|null",
  "seq": "number|null",
  "error_kind": "string|null",
  "attrs": {},
  "raw": {}
}
```

## Current implementation snapshot

Implemented:

- Go module and `cmd/lognav` CLI scaffold
- canonical `Event` model and NDJSON normalization
- SQLite-backed local store with indexes
- file/stdin ingestion
- query engine for latest failures, timelines, context, related events, run events, search, and AI bundles
- README usage and external logging guidance
- tests for event normalization, store behavior, query behavior, and CLI smoke flow

Not yet implemented:

- MCP server
- local web UI
- OTLP ingestion
- field mapping/config
- release packaging

## Acceptance criteria status

- Start locally with one command: partial, source CLI exists; binary packaging not done.
- JSON/NDJSON ingestion: implemented.
- OTLP logs: not implemented.
- Grouped latest failures: implemented.
- Timeline by action/request/trace: implemented.
- Expand context around a failure: implemented.
- Export AI bundle: implemented.
- Cursor/Codex MCP access: not implemented.
- Local UI: not implemented.
- No external observability platform required: implemented for local NDJSON/SQLite mode.
