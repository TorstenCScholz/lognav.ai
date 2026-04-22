# lognav.ai

Lightweight AI-native log navigator foundation for local NDJSON ingestion, SQLite-backed event storage, compact debug queries, and MCP access.

## Current scope

This implements Milestones 1-2:

- canonical event normalization
- NDJSON ingestion from files or stdin
- local SQLite persistence
- query primitives for failures, timelines, context, related events, search, and AI bundles
- stdio MCP server for agent access to the query primitives
- CLI entrypoint at `cmd/lognav`

OTLP and the local web UI are intentionally deferred.

## Usage

```powershell
go run ./cmd/lognav ingest --file testdata/sample.ndjson
go run ./cmd/lognav failures --limit 20
go run ./cmd/lognav timeline --action-id act-1
go run ./cmd/lognav context --event-id evt-3 --before 2 --after 2
go run ./cmd/lognav bundle --event-id evt-3
go run ./cmd/lognav mcp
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

## How to log for LogNav

LogNav expects ordinary structured application logs: one JSON object per line, written to stdout or an NDJSON file. This follows the same pattern used by containers, systemd, Kubernetes, cloud log collectors, and OpenTelemetry-friendly logging setups.

Prefer established logging libraries. Do not build a custom LogNav client into your app just to emit logs.

Good LogNav-compatible logs should:

- emit JSON, one event per line
- use RFC3339 timestamps in UTC
- include a stable `service`, `env`, `level`, and `message`
- propagate `request_id` for request-scoped debugging
- propagate `trace_id` when OpenTelemetry tracing is enabled
- use `action_id` for one logical business operation
- use `entity_id` for the domain object being acted on
- use `component`, `op`, and `phase` to make timelines readable
- keep unknown domain fields as normal JSON fields; LogNav stores them in `attrs`

Example:

```json
{"ts":"2026-04-22T14:00:00.123Z","service":"billing-api","env":"local","level":"info","message":"payment request started","request_id":"req_123","trace_id":"4bf92f3577b34da6a3ce929d0e0e4736","action_id":"charge_order_789","entity_id":"order_789","component":"payments","op":"charge","phase":"start","seq":1}
```

### NestJS

For NestJS, use Pino via `nestjs-pino`. Pino is a common high-performance JSON logger for Node.js, and `nestjs-pino` adapts it cleanly to Nest's logger and request lifecycle.

Install:

```bash
npm install nestjs-pino pino
```

Configure `LoggerModule` in your app module:

```ts
import { Module } from '@nestjs/common';
import { LoggerModule } from 'nestjs-pino';

function traceIdFromTraceparent(value: unknown): string | undefined {
  const raw = Array.isArray(value) ? value[0] : value;
  if (typeof raw !== 'string') {
    return undefined;
  }

  return raw.split('-')[1];
}

@Module({
  imports: [
    LoggerModule.forRoot({
      pinoHttp: {
        level: process.env.LOG_LEVEL ?? 'info',
        timestamp: () => `,"ts":"${new Date().toISOString()}"`,
        messageKey: 'message',
        base: {
          service: process.env.SERVICE_NAME ?? 'api',
          env: process.env.NODE_ENV ?? 'local',
        },
        customProps: (req) => ({
          request_id: req.headers['x-request-id'],
          trace_id: traceIdFromTraceparent(req.headers.traceparent),
          component: 'http',
        }),
        serializers: {
          req: () => undefined,
          res: () => undefined,
        },
      },
    }),
  ],
})
export class AppModule {}
```

Use Nest's Pino logger in services:

```ts
import { Injectable } from '@nestjs/common';
import { PinoLogger } from 'nestjs-pino';

@Injectable()
export class PaymentsService {
  constructor(private readonly logger: PinoLogger) {
    this.logger.setContext(PaymentsService.name);
  }

  async charge(orderId: string, requestId: string) {
    const actionId = `charge_${orderId}`;

    this.logger.info({
      request_id: requestId,
      action_id: actionId,
      entity_id: `order_${orderId}`,
      component: 'payments',
      op: 'charge',
      phase: 'start',
      seq: 1,
    }, 'payment request started');

    try {
      // Call provider here.

      this.logger.info({
        request_id: requestId,
        action_id: actionId,
        entity_id: `order_${orderId}`,
        component: 'payments',
        op: 'charge',
        phase: 'success',
        seq: 2,
      }, 'payment request completed');
    } catch (error) {
      this.logger.error({
        request_id: requestId,
        action_id: actionId,
        entity_id: `order_${orderId}`,
        component: 'payments',
        op: 'charge',
        phase: 'failed',
        seq: 2,
        error_kind: error instanceof Error ? error.constructor.name : 'UnknownError',
        err: error,
      }, 'payment request failed');

      throw error;
    }
  }
}
```

In `main.ts`, make Nest use the Pino logger:

```ts
import { Logger } from 'nestjs-pino';
import { NestFactory } from '@nestjs/core';
import { AppModule } from './app.module';

async function bootstrap() {
  const app = await NestFactory.create(AppModule, { bufferLogs: true });
  app.useLogger(app.get(Logger));
  await app.listen(process.env.PORT ?? 3000);
}

bootstrap();
```

For local development, pipe stdout directly into LogNav:

```bash
npm run start:dev | go run ./cmd/lognav ingest --stdin
```

Or write NDJSON to a file and ingest the file:

```bash
npm run start:dev > app.ndjson
go run ./cmd/lognav ingest --file app.ndjson
```

If your NestJS app already uses OpenTelemetry, keep using it. Add `@opentelemetry/instrumentation-pino` or the Node auto-instrumentation bundle so trace context can be injected into Pino log records, then map or emit the trace ID as `trace_id`.

### Other common stacks

Use the same field names across services, even when each service uses a different logging library.

- Node.js / Express / Fastify: use `pino` or `winston` with JSON output; prefer `pino` for low overhead.
- Python / FastAPI / Django: use `structlog` or `logging` with `python-json-logger`.
- Go: use `log/slog`, `zap`, or `zerolog` with JSON output.
- Java / Spring Boot: use Logback or Log4j2 with a JSON encoder/layout.
- .NET / ASP.NET Core: use Serilog with a JSON formatter.
- Ruby / Rails: use a structured JSON logger such as `lograge` plus a JSON formatter.

The important part is not the library. The important part is stable structured fields and consistent correlation IDs.

### Correlation guidelines

- `request_id`: one inbound HTTP request or message handling attempt.
- `trace_id`: the distributed trace ID from OpenTelemetry or your tracing provider.
- `action_id`: one logical product operation, such as `checkout_123`, `charge_order_789`, or `sync_customer_456`.
- `entity_id`: the domain object, such as `order_789`, `user_42`, or `invoice_abc`.
- `run_id`: one local script run, job run, test run, import run, or worker execution batch.
- `seq`: optional monotonic order inside an action when timestamps may be too close together.

Try to create the IDs at the edge of the operation and pass them through function calls, jobs, queues, and downstream requests. This gives LogNav enough structure to rebuild useful timelines without receiving a huge raw log dump.
