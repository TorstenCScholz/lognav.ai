package event

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

type Event struct {
	InternalID     int64          `json:"-"`
	EventID        string         `json:"event_id"`
	TS             time.Time      `json:"ts"`
	Service        string         `json:"service"`
	Env            string         `json:"env,omitempty"`
	Level          string         `json:"level"`
	Message        string         `json:"message"`
	RunID          string         `json:"run_id,omitempty"`
	ActionID       string         `json:"action_id,omitempty"`
	ParentActionID string         `json:"parent_action_id,omitempty"`
	EntityID       string         `json:"entity_id,omitempty"`
	TraceID        string         `json:"trace_id,omitempty"`
	RequestID      string         `json:"request_id,omitempty"`
	Component      string         `json:"component,omitempty"`
	Op             string         `json:"op,omitempty"`
	Phase          string         `json:"phase,omitempty"`
	Seq            *int64         `json:"seq,omitempty"`
	ErrorKind      string         `json:"error_kind,omitempty"`
	Attrs          map[string]any `json:"attrs,omitempty"`
	Raw            map[string]any `json:"raw"`
}

var canonicalKeys = map[string]struct{}{
	"event_id": {}, "ts": {}, "timestamp": {}, "time": {}, "@timestamp": {},
	"service": {}, "env": {}, "environment": {}, "level": {}, "severity": {}, "severity_text": {},
	"message": {}, "msg": {}, "body": {}, "run_id": {}, "action_id": {},
	"parent_action_id": {}, "entity_id": {}, "trace_id": {}, "request_id": {},
	"component": {}, "op": {}, "operation": {}, "phase": {}, "seq": {},
	"sequence": {}, "sequence_number": {}, "error_kind": {}, "attrs": {}, "raw": {},
}

func NormalizeJSONLine(line []byte) (Event, error) {
	var payload map[string]any
	decoder := json.NewDecoder(strings.NewReader(string(line)))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return Event{}, err
	}
	if len(payload) == 0 {
		return Event{}, errors.New("empty JSON object")
	}
	return NormalizeMap(payload)
}

func NormalizeMap(payload map[string]any) (Event, error) {
	now := time.Now().UTC()
	ts, err := parseTime(first(payload, "ts", "timestamp", "time", "@timestamp"), now)
	if err != nil {
		return Event{}, fmt.Errorf("invalid timestamp: %w", err)
	}

	attrs := map[string]any{}
	if rawAttrs, ok := payload["attrs"].(map[string]any); ok {
		for k, v := range rawAttrs {
			attrs[k] = v
		}
	}
	for k, v := range payload {
		if _, ok := canonicalKeys[k]; !ok {
			attrs[k] = v
		}
	}
	if len(attrs) == 0 {
		attrs = nil
	}

	seq, err := parseOptionalInt(first(payload, "seq", "sequence", "sequence_number"))
	if err != nil {
		return Event{}, fmt.Errorf("invalid sequence: %w", err)
	}

	ev := Event{
		EventID:        stringValue(first(payload, "event_id")),
		TS:             ts.UTC(),
		Service:        defaultString(stringValue(first(payload, "service")), "unknown"),
		Env:            stringValue(first(payload, "env", "environment")),
		Level:          normalizeLevel(stringValue(first(payload, "level", "severity", "severity_text"))),
		Message:        stringValue(first(payload, "message", "msg", "body")),
		RunID:          stringValue(first(payload, "run_id")),
		ActionID:       stringValue(first(payload, "action_id")),
		ParentActionID: stringValue(first(payload, "parent_action_id")),
		EntityID:       stringValue(first(payload, "entity_id")),
		TraceID:        stringValue(first(payload, "trace_id")),
		RequestID:      stringValue(first(payload, "request_id")),
		Component:      stringValue(first(payload, "component")),
		Op:             stringValue(first(payload, "op", "operation")),
		Phase:          normalizePhase(stringValue(first(payload, "phase"))),
		Seq:            seq,
		ErrorKind:      stringValue(first(payload, "error_kind")),
		Attrs:          attrs,
		Raw:            cloneMap(payload),
	}
	if ev.EventID == "" {
		ev.EventID = newEventID(ev.TS)
	}
	if ev.Level == "" {
		ev.Level = "info"
	}
	return ev, nil
}

func (e Event) IsFailure() bool {
	return e.Level == "error" || e.Phase == "failed" || e.ErrorKind != ""
}

func (e Event) StrongestCorrelation() (kind string, value string) {
	switch {
	case e.ActionID != "":
		return "action_id", e.ActionID
	case e.RequestID != "":
		return "request_id", e.RequestID
	case e.TraceID != "":
		return "trace_id", e.TraceID
	case e.EntityID != "":
		return "entity_id", e.EntityID
	default:
		return "event_id", e.EventID
	}
}

func first(payload map[string]any, keys ...string) any {
	for _, key := range keys {
		if value, ok := payload[key]; ok {
			return value
		}
	}
	return nil
}

func parseTime(value any, fallback time.Time) (time.Time, error) {
	if value == nil {
		return fallback, nil
	}
	switch typed := value.(type) {
	case string:
		if typed == "" {
			return fallback, nil
		}
		if t, err := time.Parse(time.RFC3339Nano, typed); err == nil {
			return t, nil
		}
		if t, err := time.Parse("2006-01-02 15:04:05", typed); err == nil {
			return t, nil
		}
		return time.Time{}, fmt.Errorf("expected RFC3339 timestamp")
	case json.Number:
		return parseUnixNumber(typed.String())
	case float64:
		return parseUnixFloat(typed)
	case int64:
		return parseUnixFloat(float64(typed))
	case int:
		return parseUnixFloat(float64(typed))
	default:
		return time.Time{}, fmt.Errorf("unsupported timestamp type %T", value)
	}
}

func parseUnixNumber(raw string) (time.Time, error) {
	if strings.Contains(raw, ".") {
		f, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return time.Time{}, err
		}
		return parseUnixFloat(f)
	}
	i, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, err
	}
	if i > 10_000_000_000 {
		return time.UnixMilli(i).UTC(), nil
	}
	return time.Unix(i, 0).UTC(), nil
}

func parseUnixFloat(value float64) (time.Time, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return time.Time{}, errors.New("timestamp is not finite")
	}
	if value > 10_000_000_000 {
		return time.UnixMilli(int64(value)).UTC(), nil
	}
	sec, frac := math.Modf(value)
	return time.Unix(int64(sec), int64(frac*1_000_000_000)).UTC(), nil
}

func parseOptionalInt(value any) (*int64, error) {
	if value == nil {
		return nil, nil
	}
	var parsed int64
	switch typed := value.(type) {
	case json.Number:
		v, err := typed.Int64()
		if err != nil {
			return nil, err
		}
		parsed = v
	case float64:
		if typed != math.Trunc(typed) {
			return nil, errors.New("sequence must be an integer")
		}
		parsed = int64(typed)
	case string:
		if typed == "" {
			return nil, nil
		}
		v, err := strconv.ParseInt(typed, 10, 64)
		if err != nil {
			return nil, err
		}
		parsed = v
	case int:
		parsed = int64(typed)
	case int64:
		parsed = typed
	default:
		return nil, fmt.Errorf("unsupported sequence type %T", value)
	}
	return &parsed, nil
}

func stringValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case json.Number:
		return typed.String()
	case fmt.Stringer:
		return typed.String()
	default:
		return fmt.Sprint(typed)
	}
}

func normalizeLevel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "info", "information":
		return "info"
	case "debug", "trace":
		return "debug"
	case "warn", "warning":
		return "warn"
	case "error", "err", "fatal", "panic", "critical":
		return "error"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func normalizePhase(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "start", "progress", "success", "failed":
		return strings.ToLower(strings.TrimSpace(raw))
	case "fail", "failure", "error":
		return "failed"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func cloneMap(input map[string]any) map[string]any {
	out := make(map[string]any, len(input))
	for k, v := range input {
		out[k] = v
	}
	return out
}

func newEventID(ts time.Time) string {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("evt_%d", ts.UnixNano())
	}
	return fmt.Sprintf("evt_%d_%s", ts.UnixNano(), hex.EncodeToString(buf[:]))
}
