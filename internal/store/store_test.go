package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"lognav.ai/internal/event"
)

func TestStoreInsertSearchAndNeighbors(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "lognav.db"))
	if err != nil {
		t.Fatalf("Open returned error: %v", err)
	}
	defer db.Close()

	base := time.Date(2026, 4, 22, 14, 0, 0, 0, time.UTC)
	events := []event.Event{
		testEvent("evt-1", base, "info", "act-1", "req-1", ""),
		testEvent("evt-2", base.Add(time.Second), "warn", "act-1", "req-1", ""),
		testEvent("evt-3", base.Add(2*time.Second), "error", "act-1", "req-1", "order-9"),
	}
	for _, ev := range events {
		if err := db.Insert(ctx, ev); err != nil {
			t.Fatalf("Insert returned error: %v", err)
		}
	}

	byAction, err := db.Search(ctx, Filter{ActionID: "act-1"})
	if err != nil {
		t.Fatalf("Search returned error: %v", err)
	}
	if len(byAction) != 3 {
		t.Fatalf("expected 3 action events, got %d", len(byAction))
	}
	if byAction[0].EventID != "evt-1" || byAction[2].EventID != "evt-3" {
		t.Fatalf("events not ordered by timeline: %#v", byAction)
	}

	failures, err := db.LatestFailures(ctx, 10)
	if err != nil {
		t.Fatalf("LatestFailures returned error: %v", err)
	}
	if len(failures) != 1 || failures[0].EventID != "evt-3" {
		t.Fatalf("unexpected failures: %#v", failures)
	}

	before, anchor, after, err := db.Neighbors(ctx, "evt-2", 1, 1)
	if err != nil {
		t.Fatalf("Neighbors returned error: %v", err)
	}
	if anchor.EventID != "evt-2" || len(before) != 1 || before[0].EventID != "evt-1" || len(after) != 1 || after[0].EventID != "evt-3" {
		t.Fatalf("unexpected context: before=%#v anchor=%#v after=%#v", before, anchor, after)
	}
}

func testEvent(id string, ts time.Time, level, actionID, requestID, entityID string) event.Event {
	return event.Event{
		EventID:   id,
		TS:        ts,
		Service:   "api",
		Env:       "test",
		Level:     level,
		Message:   id,
		ActionID:  actionID,
		RequestID: requestID,
		EntityID:  entityID,
		Raw:       map[string]any{"event_id": id},
	}
}
