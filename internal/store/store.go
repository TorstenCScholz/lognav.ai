package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"lognav.ai/internal/event"
)

type Store struct {
	db *sql.DB
}

type Filter struct {
	Since     *time.Time
	Until     *time.Time
	Service   string
	Level     string
	RunID     string
	ActionID  string
	RequestID string
	TraceID   string
	EntityID  string
	Query     string
	Limit     int
}

func Open(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("database path is required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	store := &Store{db: db}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Insert(ctx context.Context, ev event.Event) error {
	attrsJSON, err := json.Marshal(defaultMap(ev.Attrs))
	if err != nil {
		return err
	}
	rawJSON, err := json.Marshal(defaultMap(ev.Raw))
	if err != nil {
		return err
	}
	var seq any
	if ev.Seq != nil {
		seq = *ev.Seq
	}
	_, err = s.db.ExecContext(ctx, insertEventSQL,
		ev.EventID,
		formatTime(ev.TS),
		ev.Service,
		ev.Env,
		ev.Level,
		ev.Message,
		nullString(ev.RunID),
		nullString(ev.ActionID),
		nullString(ev.ParentActionID),
		nullString(ev.EntityID),
		nullString(ev.TraceID),
		nullString(ev.RequestID),
		nullString(ev.Component),
		nullString(ev.Op),
		nullString(ev.Phase),
		seq,
		nullString(ev.ErrorKind),
		string(attrsJSON),
		string(rawJSON),
	)
	return err
}

func (s *Store) GetByEventID(ctx context.Context, eventID string) (event.Event, error) {
	rows, err := s.db.QueryContext(ctx, selectEventsSQL+" WHERE event_id = ? LIMIT 1", eventID)
	if err != nil {
		return event.Event{}, err
	}
	defer rows.Close()
	if rows.Next() {
		return scanEvent(rows)
	}
	return event.Event{}, sql.ErrNoRows
}

func (s *Store) Search(ctx context.Context, filter Filter) ([]event.Event, error) {
	clauses := []string{}
	args := []any{}
	add := func(clause string, arg any) {
		clauses = append(clauses, clause)
		args = append(args, arg)
	}
	if filter.Since != nil {
		add("ts >= ?", formatTime(*filter.Since))
	}
	if filter.Until != nil {
		add("ts <= ?", formatTime(*filter.Until))
	}
	if filter.Service != "" {
		add("service = ?", filter.Service)
	}
	if filter.Level != "" {
		add("level = ?", strings.ToLower(filter.Level))
	}
	if filter.RunID != "" {
		add("run_id = ?", filter.RunID)
	}
	if filter.ActionID != "" {
		add("action_id = ?", filter.ActionID)
	}
	if filter.RequestID != "" {
		add("request_id = ?", filter.RequestID)
	}
	if filter.TraceID != "" {
		add("trace_id = ?", filter.TraceID)
	}
	if filter.EntityID != "" {
		add("entity_id = ?", filter.EntityID)
	}
	if filter.Query != "" {
		add("message LIKE ?", "%"+filter.Query+"%")
	}

	sqlText := selectEventsSQL
	if len(clauses) > 0 {
		sqlText += " WHERE " + strings.Join(clauses, " AND ")
	}
	sqlText += " ORDER BY ts ASC, COALESCE(seq, 9223372036854775807) ASC, id ASC"
	if filter.Limit > 0 {
		sqlText += " LIMIT ?"
		args = append(args, filter.Limit)
	}
	return s.queryEvents(ctx, sqlText, args...)
}

func (s *Store) LatestFailures(ctx context.Context, limit int) ([]event.Event, error) {
	if limit <= 0 {
		limit = 20
	}
	return s.queryEvents(ctx, selectEventsSQL+` WHERE level = 'error' OR phase = 'failed' OR error_kind IS NOT NULL
ORDER BY ts DESC, id DESC LIMIT ?`, limit*10)
}

func (s *Store) Neighbors(ctx context.Context, eventID string, before, after int) ([]event.Event, event.Event, []event.Event, error) {
	anchor, err := s.GetByEventID(ctx, eventID)
	if err != nil {
		return nil, event.Event{}, nil, err
	}
	if before < 0 {
		before = 0
	}
	if after < 0 {
		after = 0
	}

	beforeEvents, err := s.queryEvents(ctx, selectEventsSQL+` WHERE id < ? ORDER BY id DESC LIMIT ?`, anchor.InternalID, before)
	if err != nil {
		return nil, event.Event{}, nil, err
	}
	reverse(beforeEvents)
	afterEvents, err := s.queryEvents(ctx, selectEventsSQL+` WHERE id > ? ORDER BY id ASC LIMIT ?`, anchor.InternalID, after)
	if err != nil {
		return nil, event.Event{}, nil, err
	}
	return beforeEvents, anchor, afterEvents, nil
}

func (s *Store) queryEvents(ctx context.Context, sqlText string, args ...any) ([]event.Event, error) {
	rows, err := s.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []event.Event{}
	for rows.Next() {
		ev, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	return events, rows.Err()
}

func scanEvent(rows interface {
	Scan(dest ...any) error
}) (event.Event, error) {
	var ev event.Event
	var tsRaw string
	var runID, actionID, parentActionID, entityID, traceID, requestID sql.NullString
	var component, op, phase, errorKind sql.NullString
	var seq sql.NullInt64
	var attrsJSON, rawJSON string
	if err := rows.Scan(
		&ev.InternalID,
		&ev.EventID,
		&tsRaw,
		&ev.Service,
		&ev.Env,
		&ev.Level,
		&ev.Message,
		&runID,
		&actionID,
		&parentActionID,
		&entityID,
		&traceID,
		&requestID,
		&component,
		&op,
		&phase,
		&seq,
		&errorKind,
		&attrsJSON,
		&rawJSON,
	); err != nil {
		return event.Event{}, err
	}
	ts, err := time.Parse(time.RFC3339Nano, tsRaw)
	if err != nil {
		return event.Event{}, err
	}
	ev.TS = ts
	ev.RunID = runID.String
	ev.ActionID = actionID.String
	ev.ParentActionID = parentActionID.String
	ev.EntityID = entityID.String
	ev.TraceID = traceID.String
	ev.RequestID = requestID.String
	ev.Component = component.String
	ev.Op = op.String
	ev.Phase = phase.String
	ev.ErrorKind = errorKind.String
	if seq.Valid {
		ev.Seq = &seq.Int64
	}
	if err := json.Unmarshal([]byte(attrsJSON), &ev.Attrs); err != nil {
		return event.Event{}, fmt.Errorf("invalid attrs_json for %s: %w", ev.EventID, err)
	}
	if len(ev.Attrs) == 0 {
		ev.Attrs = nil
	}
	if err := json.Unmarshal([]byte(rawJSON), &ev.Raw); err != nil {
		return event.Event{}, fmt.Errorf("invalid raw_json for %s: %w", ev.EventID, err)
	}
	return ev, nil
}

func (s *Store) migrate() error {
	statements := []string{
		`PRAGMA journal_mode = WAL`,
		`CREATE TABLE IF NOT EXISTS events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			event_id TEXT NOT NULL UNIQUE,
			ts TEXT NOT NULL,
			service TEXT NOT NULL,
			env TEXT NOT NULL,
			level TEXT NOT NULL,
			message TEXT NOT NULL,
			run_id TEXT,
			action_id TEXT,
			parent_action_id TEXT,
			entity_id TEXT,
			trace_id TEXT,
			request_id TEXT,
			component TEXT,
			op TEXT,
			phase TEXT,
			seq INTEGER,
			error_kind TEXT,
			attrs_json TEXT NOT NULL,
			raw_json TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_events_ts ON events(ts)`,
		`CREATE INDEX IF NOT EXISTS idx_events_service ON events(service)`,
		`CREATE INDEX IF NOT EXISTS idx_events_level ON events(level)`,
		`CREATE INDEX IF NOT EXISTS idx_events_run_id ON events(run_id)`,
		`CREATE INDEX IF NOT EXISTS idx_events_action_id ON events(action_id)`,
		`CREATE INDEX IF NOT EXISTS idx_events_request_id ON events(request_id)`,
		`CREATE INDEX IF NOT EXISTS idx_events_trace_id ON events(trace_id)`,
		`CREATE INDEX IF NOT EXISTS idx_events_entity_id ON events(entity_id)`,
		`CREATE INDEX IF NOT EXISTS idx_events_time_seq_id ON events(ts, seq, id)`,
	}
	for _, stmt := range statements {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func nullString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func defaultMap(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func reverse(events []event.Event) {
	for i, j := 0, len(events)-1; i < j; i, j = i+1, j-1 {
		events[i], events[j] = events[j], events[i]
	}
}

const selectEventsSQL = `SELECT id, event_id, ts, service, env, level, message, run_id, action_id,
parent_action_id, entity_id, trace_id, request_id, component, op, phase, seq, error_kind,
attrs_json, raw_json FROM events`

const insertEventSQL = `INSERT INTO events (
	event_id, ts, service, env, level, message, run_id, action_id, parent_action_id,
	entity_id, trace_id, request_id, component, op, phase, seq, error_kind, attrs_json, raw_json
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
