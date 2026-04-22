package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"lognav.ai/internal/query"
	"lognav.ai/internal/store"
)

const (
	defaultFailureLimit = 20
	defaultEventLimit   = 200
	maxEventLimit       = 1000
	defaultContextSize  = 20
	maxContextSize      = 200
)

type LatestFailuresInput struct {
	Limit *int `json:"limit,omitempty" jsonschema:"maximum failure groups to return"`
}

type TimelineInput struct {
	ActionID  string `json:"action_id,omitempty" jsonschema:"action ID to build a timeline for"`
	RequestID string `json:"request_id,omitempty" jsonschema:"request ID to build a timeline for"`
	TraceID   string `json:"trace_id,omitempty" jsonschema:"trace ID to build a timeline for"`
	Limit     *int   `json:"limit,omitempty" jsonschema:"maximum events to return"`
}

type ExpandContextInput struct {
	EventID string `json:"event_id" jsonschema:"anchor event ID"`
	Before  *int   `json:"before,omitempty" jsonschema:"maximum events before the anchor"`
	After   *int   `json:"after,omitempty" jsonschema:"maximum events after the anchor"`
}

type RelatedEventsInput struct {
	EntityID string `json:"entity_id" jsonschema:"entity ID to search for"`
	Limit    *int   `json:"limit,omitempty" jsonschema:"maximum events to return"`
}

type EventsWithinRunInput struct {
	RunID string `json:"run_id" jsonschema:"run ID to search for"`
	Limit *int   `json:"limit,omitempty" jsonschema:"maximum events to return"`
}

type SearchEventsInput struct {
	Service   string `json:"service,omitempty" jsonschema:"service name filter"`
	Level     string `json:"level,omitempty" jsonschema:"level filter such as debug, info, warn, or error"`
	RunID     string `json:"run_id,omitempty" jsonschema:"run ID filter"`
	ActionID  string `json:"action_id,omitempty" jsonschema:"action ID filter"`
	RequestID string `json:"request_id,omitempty" jsonschema:"request ID filter"`
	TraceID   string `json:"trace_id,omitempty" jsonschema:"trace ID filter"`
	EntityID  string `json:"entity_id,omitempty" jsonschema:"entity ID filter"`
	Query     string `json:"q,omitempty" jsonschema:"message substring search"`
	Since     string `json:"since,omitempty" jsonschema:"inclusive start time as RFC3339 or RFC3339Nano"`
	Until     string `json:"until,omitempty" jsonschema:"inclusive end time as RFC3339 or RFC3339Nano"`
	Limit     *int   `json:"limit,omitempty" jsonschema:"maximum events to return"`
}

type ExportAIBundleInput struct {
	EventID string `json:"event_id" jsonschema:"anchor event ID"`
}

func New(engine *query.Engine) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "lognav", Version: "v0.0.0"}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "latest_failures",
		Description: "Return recent failure groups, grouped by the strongest available correlation ID.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input LatestFailuresInput) (*mcp.CallToolResult, any, error) {
		limit, err := optionalLimit(input.Limit, defaultFailureLimit, maxEventLimit)
		if err != nil {
			return nil, nil, err
		}
		failures, err := engine.LatestFailures(ctx, limit)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"failures": failures, "count": len(failures)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "timeline",
		Description: "Return a chronological timeline for exactly one action_id, request_id, or trace_id.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input TimelineInput) (*mcp.CallToolResult, any, error) {
		key, value, err := timelineKey(input)
		if err != nil {
			return nil, nil, err
		}
		limit, err := optionalLimit(input.Limit, defaultEventLimit, maxEventLimit)
		if err != nil {
			return nil, nil, err
		}
		events, err := engine.Timeline(ctx, key, value, limit)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{
			"events":           events,
			"count":            len(events),
			"correlation_kind": string(key),
			"correlation_key":  value,
		}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "expand_context",
		Description: "Return events immediately before and after an anchor event.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input ExpandContextInput) (*mcp.CallToolResult, any, error) {
		if input.EventID == "" {
			return nil, nil, errors.New("event_id is required")
		}
		before, err := optionalCount(input.Before, defaultContextSize, maxContextSize)
		if err != nil {
			return nil, nil, fmt.Errorf("before: %w", err)
		}
		after, err := optionalCount(input.After, defaultContextSize, maxContextSize)
		if err != nil {
			return nil, nil, fmt.Errorf("after: %w", err)
		}
		contextWindow, err := engine.ExpandContext(ctx, input.EventID, before, after)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"context": contextWindow}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "related_events",
		Description: "Return events related to an entity_id.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input RelatedEventsInput) (*mcp.CallToolResult, any, error) {
		if input.EntityID == "" {
			return nil, nil, errors.New("entity_id is required")
		}
		limit, err := optionalLimit(input.Limit, defaultEventLimit, maxEventLimit)
		if err != nil {
			return nil, nil, err
		}
		events, err := engine.RelatedEvents(ctx, input.EntityID, limit)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"events": events, "count": len(events)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "events_within_run",
		Description: "Return events associated with a run_id.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input EventsWithinRunInput) (*mcp.CallToolResult, any, error) {
		if input.RunID == "" {
			return nil, nil, errors.New("run_id is required")
		}
		limit, err := optionalLimit(input.Limit, defaultEventLimit, maxEventLimit)
		if err != nil {
			return nil, nil, err
		}
		events, err := engine.EventsWithinRun(ctx, input.RunID, limit)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"events": events, "count": len(events)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "search_events",
		Description: "Search events with optional field, message, and time filters.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input SearchEventsInput) (*mcp.CallToolResult, any, error) {
		filter, err := searchFilter(input)
		if err != nil {
			return nil, nil, err
		}
		events, err := engine.SearchEvents(ctx, filter)
		if err != nil {
			return nil, nil, err
		}
		return nil, map[string]any{"events": events, "count": len(events)}, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "export_ai_bundle",
		Description: "Return a compact AI debugging bundle around an anchor event.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input ExportAIBundleInput) (*mcp.CallToolResult, any, error) {
		if input.EventID == "" {
			return nil, nil, errors.New("event_id is required")
		}
		bundle, err := engine.ExportAIBundle(ctx, input.EventID)
		if err != nil {
			return nil, nil, err
		}
		return nil, bundle, nil
	})

	return server
}

func RunStdio(ctx context.Context, dbPath string) error {
	db, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer db.Close()

	server := New(query.NewEngine(db))
	return server.Run(ctx, &mcp.StdioTransport{})
}

func optionalLimit(value *int, fallback, max int) (int, error) {
	if value == nil || *value == 0 {
		return fallback, nil
	}
	if *value < 0 {
		return 0, errors.New("limit must be non-negative")
	}
	if *value > max {
		return max, nil
	}
	return *value, nil
}

func optionalCount(value *int, fallback, max int) (int, error) {
	if value == nil {
		return fallback, nil
	}
	if *value < 0 {
		return 0, errors.New("must be non-negative")
	}
	if *value > max {
		return max, nil
	}
	return *value, nil
}

func timelineKey(input TimelineInput) (query.TimelineKey, string, error) {
	found := 0
	key := query.TimelineKey("")
	value := ""
	if input.ActionID != "" {
		found++
		key, value = query.TimelineActionID, input.ActionID
	}
	if input.RequestID != "" {
		found++
		key, value = query.TimelineRequestID, input.RequestID
	}
	if input.TraceID != "" {
		found++
		key, value = query.TimelineTraceID, input.TraceID
	}
	if found != 1 {
		return "", "", errors.New("timeline requires exactly one of action_id, request_id, or trace_id")
	}
	return key, value, nil
}

func searchFilter(input SearchEventsInput) (store.Filter, error) {
	limit, err := optionalLimit(input.Limit, defaultEventLimit, maxEventLimit)
	if err != nil {
		return store.Filter{}, err
	}
	filter := store.Filter{
		Service:   input.Service,
		Level:     input.Level,
		RunID:     input.RunID,
		ActionID:  input.ActionID,
		RequestID: input.RequestID,
		TraceID:   input.TraceID,
		EntityID:  input.EntityID,
		Query:     input.Query,
		Limit:     limit,
	}
	filter.Since, err = parseOptionalTime(input.Since)
	if err != nil {
		return store.Filter{}, fmt.Errorf("invalid since: %w", err)
	}
	filter.Until, err = parseOptionalTime(input.Until)
	if err != nil {
		return store.Filter{}, fmt.Errorf("invalid until: %w", err)
	}
	return filter, nil
}

func parseOptionalTime(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
