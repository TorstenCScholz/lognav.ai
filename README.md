# lognav.ai

Lightweight AI-native log navigator foundation for local NDJSON ingestion, SQLite-backed event storage, and compact debug queries.

## Current scope

This implements Milestones 1-2:

- canonical event normalization
- NDJSON ingestion from files or stdin
- local SQLite persistence
- query primitives for failures, timelines, context, related events, search, and AI bundles
- CLI entrypoint at `cmd/lognav`

MCP, OTLP, and the local web UI are intentionally deferred.

## Usage

```powershell
go run ./cmd/lognav ingest --file testdata/sample.ndjson
go run ./cmd/lognav failures --limit 20
go run ./cmd/lognav timeline --action-id act-1
go run ./cmd/lognav context --event-id evt-3 --before 2 --after 2
go run ./cmd/lognav bundle --event-id evt-3
```

By default, LogNav stores events in `.lognav/lognav.db`. Pass `--db path/to/lognav.db` to use a different store.

## Input shape

Canonical NDJSON fields include:

```json
{
  "event_id": "evt-1",
  "ts": "2026-04-22T14:00:00Z",
  "service": "api",
  "env": "local",
  "level": "info",
  "message": "request started",
  "run_id": "run-1",
  "action_id": "act-1",
  "parent_action_id": null,
  "entity_id": "order-9",
  "trace_id": "trace-1",
  "request_id": "req-1",
  "component": "payments",
  "op": "charge",
  "phase": "start",
  "seq": 1,
  "error_kind": null
}
```

Unknown fields are preserved in `attrs` and the full original payload is preserved in `raw`.
