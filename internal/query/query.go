package query

import (
	"context"
	"errors"
	"fmt"
	"time"

	"lognav.ai/internal/event"
	"lognav.ai/internal/store"
)

type Engine struct {
	store *store.Store
}

type TimelineKey string

const (
	TimelineActionID  TimelineKey = "action_id"
	TimelineRequestID TimelineKey = "request_id"
	TimelineTraceID   TimelineKey = "trace_id"
)

type FailureGroup struct {
	GroupKind string        `json:"group_kind"`
	GroupKey  string        `json:"group_key"`
	Count     int           `json:"count"`
	Latest    event.Event   `json:"latest"`
	Events    []event.Event `json:"events"`
}

type ContextWindow struct {
	Before []event.Event `json:"before"`
	Anchor event.Event   `json:"anchor"`
	After  []event.Event `json:"after"`
}

type AIBundle struct {
	GeneratedAt time.Time     `json:"generated_at"`
	Anchor      event.Event   `json:"anchor"`
	Summary     BundleSummary `json:"summary"`
	Timeline    []event.Event `json:"timeline"`
	Context     ContextWindow `json:"context"`
}

type BundleSummary struct {
	CorrelationKind string `json:"correlation_kind"`
	CorrelationKey  string `json:"correlation_key"`
	EventCount       int    `json:"event_count"`
	FailureCount     int    `json:"failure_count"`
	Services         []string `json:"services"`
}

func NewEngine(store *store.Store) *Engine {
	return &Engine{store: store}
}

func (e *Engine) LatestFailures(ctx context.Context, limit int) ([]FailureGroup, error) {
	if limit <= 0 {
		limit = 20
	}
	events, err := e.store.LatestFailures(ctx, limit)
	if err != nil {
		return nil, err
	}

	groups := []FailureGroup{}
	seen := map[string]int{}
	for _, ev := range events {
		kind, key := ev.StrongestCorrelation()
		groupKey := kind + ":" + key
		if idx, ok := seen[groupKey]; ok {
			groups[idx].Count++
			if len(groups[idx].Events) < 5 {
				groups[idx].Events = append(groups[idx].Events, ev)
			}
			continue
		}
		if len(groups) == limit {
			continue
		}
		seen[groupKey] = len(groups)
		groups = append(groups, FailureGroup{
			GroupKind: kind,
			GroupKey:  key,
			Count:     1,
			Latest:    ev,
			Events:    []event.Event{ev},
		})
	}
	return groups, nil
}

func (e *Engine) Timeline(ctx context.Context, key TimelineKey, value string, limit int) ([]event.Event, error) {
	if value == "" {
		return nil, errors.New("timeline value is required")
	}
	filter := store.Filter{Limit: limit}
	switch key {
	case TimelineActionID:
		filter.ActionID = value
	case TimelineRequestID:
		filter.RequestID = value
	case TimelineTraceID:
		filter.TraceID = value
	default:
		return nil, fmt.Errorf("unsupported timeline key %q", key)
	}
	return e.store.Search(ctx, filter)
}

func (e *Engine) ExpandContext(ctx context.Context, eventID string, before, after int) (ContextWindow, error) {
	beforeEvents, anchor, afterEvents, err := e.store.Neighbors(ctx, eventID, before, after)
	if err != nil {
		return ContextWindow{}, err
	}
	return ContextWindow{Before: beforeEvents, Anchor: anchor, After: afterEvents}, nil
}

func (e *Engine) RelatedEvents(ctx context.Context, entityID string, limit int) ([]event.Event, error) {
	if entityID == "" {
		return nil, errors.New("entity_id is required")
	}
	return e.store.Search(ctx, store.Filter{EntityID: entityID, Limit: limit})
}

func (e *Engine) EventsWithinRun(ctx context.Context, runID string, limit int) ([]event.Event, error) {
	if runID == "" {
		return nil, errors.New("run_id is required")
	}
	return e.store.Search(ctx, store.Filter{RunID: runID, Limit: limit})
}

func (e *Engine) SearchEvents(ctx context.Context, filter store.Filter) ([]event.Event, error) {
	return e.store.Search(ctx, filter)
}

func (e *Engine) ExportAIBundle(ctx context.Context, eventID string) (AIBundle, error) {
	anchor, err := e.store.GetByEventID(ctx, eventID)
	if err != nil {
		return AIBundle{}, err
	}
	kind, key := anchor.StrongestCorrelation()

	var timeline []event.Event
	switch kind {
	case "action_id":
		timeline, err = e.Timeline(ctx, TimelineActionID, key, 200)
	case "request_id":
		timeline, err = e.Timeline(ctx, TimelineRequestID, key, 200)
	case "trace_id":
		timeline, err = e.Timeline(ctx, TimelineTraceID, key, 200)
	case "entity_id":
		timeline, err = e.RelatedEvents(ctx, key, 200)
	default:
		timeline = []event.Event{anchor}
	}
	if err != nil {
		return AIBundle{}, err
	}
	contextWindow, err := e.ExpandContext(ctx, eventID, 10, 10)
	if err != nil {
		return AIBundle{}, err
	}

	return AIBundle{
		GeneratedAt: time.Now().UTC(),
		Anchor:      anchor,
		Summary: BundleSummary{
			CorrelationKind: kind,
			CorrelationKey:  key,
			EventCount:       len(timeline),
			FailureCount:     countFailures(timeline),
			Services:         services(timeline),
		},
		Timeline: timeline,
		Context:  contextWindow,
	}, nil
}

func countFailures(events []event.Event) int {
	count := 0
	for _, ev := range events {
		if ev.IsFailure() {
			count++
		}
	}
	return count
}

func services(events []event.Event) []string {
	seen := map[string]struct{}{}
	values := []string{}
	for _, ev := range events {
		if ev.Service == "" {
			continue
		}
		if _, ok := seen[ev.Service]; ok {
			continue
		}
		seen[ev.Service] = struct{}{}
		values = append(values, ev.Service)
	}
	return values
}
