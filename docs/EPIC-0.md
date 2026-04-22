# EPIC: Lightweight AI-Native Log Navigator

## Goal

Build a lightweight developer tool that makes application logs efficiently usable by coding agents like Cursor, Codex, and ChatGPT.

The product should sit between application logs and the AI agent. Instead of pasting huge raw logs into the model, the agent should query a compact, structured log system that can return only the relevant events, timelines, and surrounding context.

The tool must work well for:

* local development
* small single-service apps
* multi-service setups
* teams already using standard observability tooling

## Core Value

Current AI debugging with logs is inefficient because models receive too much irrelevant text and lack navigational structure.

This product solves that by:

* ingesting structured logs from apps or files
* normalizing them into a queryable model
* grouping events by correlation IDs and logical actions
* exposing focused query primitives for humans and AI agents
* exporting compact “AI bundles” instead of raw log dumps

## Product Principles

* lightweight first
* one binary / one product feeling
* easy local setup
* compatible with existing O11y standards
* agent-first querying, not paste-first debugging
* useful without requiring a full observability stack

---

# MVP Scope

## In Scope

### Ingestion

* accept logs from file input
* accept logs from stdout/stream input
* accept OTLP log input
* support newline-delimited JSON as first-class input
* normalize records into one internal event model

### Storage

* store raw events append-only
* support local persistence
* support efficient querying by time, service, level, correlation IDs, and action IDs

### Correlation Model

Support the following key fields:

* timestamp
* service
* environment
* level
* message
* run_id
* action_id
* parent_action_id
* entity_id
* trace_id
* request_id
* component
* operation
* phase
* sequence number
* error_kind

### Query Layer

Provide focused query primitives:

* latest failures
* timeline for action_id / request_id / trace_id
* expand context around event
* related events for entity_id
* events within run_id
* export AI bundle for incident / failure

### Agent Integration

* expose MCP server
* allow Cursor / Codex to query logs directly
* return compact structured results instead of full raw logs

### UX

* CLI for local use
* minimal local web UI for browsing failures and timelines

---

# Out of Scope for MVP

* metrics
* traces as a full first-class product area
* alerting
* dashboards beyond a very small incident/timeline UI
* team auth / RBAC
* cloud multi-tenant hosting
* deep production-scale indexing/distributed storage
* custom collector protocol
* full log analytics / SIEM features

---

# Target Users

## Primary

* solo developers using Cursor / Codex / ChatGPT locally
* small teams with one backend or a few services
* developers who want better AI-assisted debugging without adopting a large observability stack

## Secondary

* teams with existing OTLP / OpenTelemetry setups who want an AI-friendly query/debug layer on top

---

# Proposed Architecture

## High-Level Flow

```text
Application(s) / service(s)
  -> file / stdout / OTLP ingest
  -> normalization layer
  -> local event store
  -> query engine
  -> CLI / Web UI / MCP
```

## Internal Components

### 1. Ingest Layer

Responsibilities:

* receive logs from file, stream, OTLP
* parse JSON / NDJSON
* validate required fields where possible
* enrich missing metadata where applicable
* pass normalized events downstream

### 2. Normalization Layer

Responsibilities:

* map input logs to canonical internal event schema
* preserve original payload
* derive correlation keys if possible
* assign internal event ID
* support optional app-specific field mapping config

### 3. Event Store

Responsibilities:

* persist normalized events locally
* allow filtering by indexed fields
* allow sequential context lookup
* support retrieval by time window + correlation keys

### 4. Query Engine

Responsibilities:

* expose higher-level debug queries
* resolve related events efficiently
* generate compact timelines
* generate AI bundles

### 5. MCP Server

Responsibilities:

* expose log query tools to agents
* return compact, structured, low-noise payloads
* prevent models from needing full log dumps

### 6. Local UI

Responsibilities:

* show latest failures
* open incident/timeline views
* inspect compact event lists
* expand raw details only on demand

---

# Suggested Tech Direction

## Protocol / Compatibility

* OpenTelemetry-compatible ingestion via OTLP
* JSON/NDJSON for local developer ergonomics

## Storage

* start with DuckDB or SQLite-backed local storage
* preserve raw payload + normalized indexed fields

## Product Runtime

* single local binary if possible
* optional Docker mode later

## Agent Integration

* MCP server as first-class interface
* CLI should internally call same query layer as MCP

---

# Canonical Event Model

Each event should support at least:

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

---

# MVP User Stories

## Local Developer

As a developer, I want to point the tool at a local log file and see the latest failures grouped by action or request, so I can quickly identify where to start.

## AI-Assisted Debugging

As a developer using Cursor or Codex, I want the agent to query the log system directly via MCP, so I do not need to copy/paste huge logs manually.

## Timeline Reconstruction

As a developer, I want to retrieve all relevant events for one action/request/trace, so I can understand what happened before and after a failure.

## Noise Reduction

As a developer, I want an exported AI bundle containing only the likely relevant events, so the model can analyze a bug with minimal wasted context.

## Compatibility

As a team, we want to send OTLP logs into the tool, so we can adopt it without replacing existing logging/instrumentation patterns.

---

# Functional Requirements

## Ingestion

* ingest NDJSON log files
* ingest stdin / stream logs
* ingest OTLP logs
* tolerate missing optional fields
* preserve unknown fields in raw payload

## Query

* filter by time window
* filter by service
* filter by level
* filter by correlation keys
* fetch neighboring events around anchor event
* build ordered timeline view
* export compact AI bundle

## MCP

Provide tools like:

* `latest_failures`
* `timeline`
* `expand_context`
* `related_events`
* `search_events`
* `export_ai_bundle`

## UI

* latest failures page
* timeline page
* raw event detail drawer/page

---

# Non-Functional Requirements

* fast startup
* low local memory usage
* zero required external infrastructure for local mode
* simple install
* sensible defaults
* safe behavior on malformed input
* support large local log files without loading everything into prompt context

---

# Acceptance Criteria for MVP

The MVP is done when:

1. A developer can start the product locally with one command.
2. A JSON/NDJSON log file can be ingested successfully.
3. OTLP logs can be received successfully.
4. Failures can be listed and grouped by relevant correlation keys.
5. A timeline for one action/request/trace can be retrieved.
6. Context around a failure can be expanded without dumping the whole log.
7. An AI bundle can be exported for a selected failure.
8. Cursor/Codex can call the product through MCP and retrieve useful debugging context.
9. The local UI can show latest failures and event timelines.
10. The product works without requiring Grafana, Loki, Elastic, or another full platform.

---

# Recommended Milestones

## Milestone 1: Core Event Pipeline

* define canonical event schema
* implement NDJSON ingestion
* implement normalization
* implement local persistence
* implement basic query API

## Milestone 2: Debug Query Features

* latest failures query
* timeline query
* expand-context query
* related-events query
* AI bundle generation

## Milestone 3: Local UX

* CLI commands
* minimal web UI
* inspect failure -> timeline -> raw event flow

## Milestone 4: Agent Integration

* MCP server
* tool definitions
* validate real workflow with Cursor / Codex

## Milestone 5: Compatibility

* OTLP ingest
* field mapping config
* optional forward/export hooks for existing O11y stacks

---

# First Implementation Tasks

## TASK-0001: Define canonical event schema

Create the internal event model, required/optional fields, validation rules, and normalization strategy.

## TASK-0002: Implement local NDJSON ingestion

Support reading structured log files and storing normalized events locally.

## TASK-0003: Implement event store

Persist events and support indexed lookup by time, service, level, action_id, request_id, trace_id, entity_id.

## TASK-0004: Implement query primitives

Build application-level queries for latest failures, timeline, expand context, related events, and search.

## TASK-0005: Implement AI bundle export

Generate a compact debugging artifact containing summary, anchor events, timeline, and nearby raw events.

## TASK-0006: Build CLI

Add commands for ingesting logs, listing failures, opening timelines, and exporting AI bundles.

## TASK-0007: Build MCP server

Expose query primitives as agent-callable tools for Cursor/Codex.

## TASK-0008: Build minimal local web UI

Show latest failures, timeline, and raw detail view.

## TASK-0009: Add OTLP ingest

Allow apps and services to send logs directly using OpenTelemetry-compatible ingestion.

## TASK-0010: Add field mapping / config

Allow mapping existing app log fields to canonical internal fields without code changes.

---

# Open Questions

* DuckDB vs SQLite as default store
* single binary language/runtime choice
* embedded UI strategy
* how opinionated the correlation fields should be
* whether AI bundle generation should be rule-based only or also include summarization later

---

# One-Sentence Product Definition

A lightweight AI-native log navigator that turns raw logs into queryable incident timelines for humans and coding agents.
