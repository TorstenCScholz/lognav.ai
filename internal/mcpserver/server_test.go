package mcpserver

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"lognav.ai/internal/event"
	"lognav.ai/internal/query"
	"lognav.ai/internal/store"
)

func TestMCPServerTools(t *testing.T) {
	ctx := context.Background()
	db := newTestStore(t)
	engine := query.NewEngine(db)

	session := connectTestServer(t, ctx, New(engine))

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools returned error: %v", err)
	}
	toolNames := map[string]bool{}
	for _, tool := range tools.Tools {
		toolNames[tool.Name] = true
	}
	for _, name := range []string{
		"latest_failures",
		"timeline",
		"expand_context",
		"related_events",
		"events_within_run",
		"search_events",
		"export_ai_bundle",
	} {
		if !toolNames[name] {
			t.Fatalf("tool %q was not listed; got %#v", name, toolNames)
		}
	}

	latest := callTool(t, ctx, session, "latest_failures", map[string]any{"limit": 10})
	if latest["count"].(float64) != 1 {
		t.Fatalf("latest_failures count = %#v", latest["count"])
	}

	timeline := callTool(t, ctx, session, "timeline", map[string]any{"action_id": "act-1"})
	if timeline["count"].(float64) != 3 {
		t.Fatalf("timeline count = %#v", timeline["count"])
	}
	if timeline["correlation_kind"] != "action_id" || timeline["correlation_key"] != "act-1" {
		t.Fatalf("unexpected timeline correlation fields: %#v", timeline)
	}

	runEvents := callTool(t, ctx, session, "events_within_run", map[string]any{"run_id": "run-1"})
	if runEvents["count"].(float64) != 3 {
		t.Fatalf("events_within_run count = %#v", runEvents["count"])
	}

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "timeline",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatalf("invalid timeline returned protocol error: %v", err)
	}
	if !result.IsError {
		t.Fatalf("invalid timeline did not return a tool-visible error: %#v", result)
	}
}

func newTestStore(t *testing.T) *store.Store {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "lognav.db"))
	if err != nil {
		t.Fatalf("Open returned error: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Fatalf("Close returned error: %v", err)
		}
	})

	base := time.Date(2026, 4, 22, 14, 0, 0, 0, time.UTC)
	events := []event.Event{
		{EventID: "evt-1", TS: base, Service: "api", Env: "test", Level: "info", Message: "start", RunID: "run-1", ActionID: "act-1", RequestID: "req-1", EntityID: "order-9", Raw: map[string]any{}},
		{EventID: "evt-2", TS: base.Add(time.Second), Service: "api", Env: "test", Level: "warn", Message: "retry", RunID: "run-1", ActionID: "act-1", RequestID: "req-1", EntityID: "order-9", Raw: map[string]any{}},
		{EventID: "evt-3", TS: base.Add(2 * time.Second), Service: "api", Env: "test", Level: "error", Message: "failed", RunID: "run-1", ActionID: "act-1", RequestID: "req-1", EntityID: "order-9", ErrorKind: "Boom", Raw: map[string]any{}},
	}
	for _, ev := range events {
		if err := db.Insert(context.Background(), ev); err != nil {
			t.Fatalf("Insert returned error: %v", err)
		}
	}
	return db
}

func connectTestServer(t *testing.T, ctx context.Context, server *mcp.Server) *mcp.ClientSession {
	t.Helper()
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatalf("server Connect returned error: %v", err)
	}
	t.Cleanup(func() {
		if err := serverSession.Close(); err != nil {
			t.Fatalf("server session Close returned error: %v", err)
		}
	})

	client := mcp.NewClient(&mcp.Implementation{Name: "lognav-test", Version: "v0.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client Connect returned error: %v", err)
	}
	t.Cleanup(func() {
		if err := clientSession.Close(); err != nil {
			t.Fatalf("client session Close returned error: %v", err)
		}
	})
	return clientSession
}

func callTool(t *testing.T, ctx context.Context, session *mcp.ClientSession, name string, arguments map[string]any) map[string]any {
	t.Helper()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s returned protocol error: %v", name, err)
	}
	if result.IsError {
		t.Fatalf("%s returned tool error: %#v", name, result)
	}
	payload, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content returned error: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(payload, &out); err != nil {
		t.Fatalf("unmarshal structured content returned error: %v payload=%s", err, payload)
	}
	return out
}
