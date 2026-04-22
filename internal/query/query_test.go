package query

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"lognav.ai/internal/event"
	"lognav.ai/internal/store"
)

func TestQueryEnginePrimitives(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "lognav.db"))
	if err != nil {
		t.Fatalf("Open returned error: %v", err)
	}
	defer db.Close()

	base := time.Date(2026, 4, 22, 14, 0, 0, 0, time.UTC)
	insert := func(ev event.Event) {
		t.Helper()
		if err := db.Insert(ctx, ev); err != nil {
			t.Fatalf("Insert returned error: %v", err)
		}
	}
	insert(event.Event{EventID: "evt-1", TS: base, Service: "api", Level: "info", Message: "start", ActionID: "act-1", RequestID: "req-1", EntityID: "order-9", Raw: map[string]any{}})
	insert(event.Event{EventID: "evt-2", TS: base.Add(time.Second), Service: "worker", Level: "error", Message: "worker failed", TraceID: "trace-2", EntityID: "job-1", Raw: map[string]any{}})
	insert(event.Event{EventID: "evt-3", TS: base.Add(2 * time.Second), Service: "api", Level: "error", Message: "failed", ActionID: "act-1", RequestID: "req-1", EntityID: "order-9", ErrorKind: "PaymentDeclined", Raw: map[string]any{}})

	engine := NewEngine(db)
	failures, err := engine.LatestFailures(ctx, 10)
	if err != nil {
		t.Fatalf("LatestFailures returned error: %v", err)
	}
	if len(failures) != 2 {
		t.Fatalf("expected 2 failure groups, got %d", len(failures))
	}
	if failures[0].GroupKind != "action_id" || failures[0].GroupKey != "act-1" {
		t.Fatalf("first group did not prefer action_id: %#v", failures[0])
	}

	timeline, err := engine.Timeline(ctx, TimelineActionID, "act-1", 10)
	if err != nil {
		t.Fatalf("Timeline returned error: %v", err)
	}
	if len(timeline) != 2 || timeline[0].EventID != "evt-1" || timeline[1].EventID != "evt-3" {
		t.Fatalf("unexpected timeline: %#v", timeline)
	}

	contextWindow, err := engine.ExpandContext(ctx, "evt-2", 1, 1)
	if err != nil {
		t.Fatalf("ExpandContext returned error: %v", err)
	}
	if contextWindow.Anchor.EventID != "evt-2" || len(contextWindow.Before) != 1 || len(contextWindow.After) != 1 {
		t.Fatalf("unexpected context window: %#v", contextWindow)
	}

	bundle, err := engine.ExportAIBundle(ctx, "evt-3")
	if err != nil {
		t.Fatalf("ExportAIBundle returned error: %v", err)
	}
	if bundle.Summary.CorrelationKind != "action_id" || bundle.Summary.CorrelationKey != "act-1" {
		t.Fatalf("unexpected bundle summary: %#v", bundle.Summary)
	}
	if bundle.Summary.EventCount != 2 || bundle.Summary.FailureCount != 1 {
		t.Fatalf("unexpected bundle counts: %#v", bundle.Summary)
	}
}
