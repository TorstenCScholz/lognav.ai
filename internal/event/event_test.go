package event

import (
	"testing"
	"time"
)

func TestNormalizeJSONLineCanonicalFields(t *testing.T) {
	ev, err := NormalizeJSONLine([]byte(`{"event_id":"evt-1","ts":"2026-04-22T14:00:00.123Z","service":"api","env":"local","level":"ERROR","message":"failed","action_id":"act-1","seq":"7","extra":"kept"}`))
	if err != nil {
		t.Fatalf("NormalizeJSONLine returned error: %v", err)
	}
	if ev.EventID != "evt-1" {
		t.Fatalf("event id = %q", ev.EventID)
	}
	if ev.Level != "error" {
		t.Fatalf("level = %q", ev.Level)
	}
	if ev.Service != "api" {
		t.Fatalf("service = %q", ev.Service)
	}
	if ev.ActionID != "act-1" {
		t.Fatalf("action id = %q", ev.ActionID)
	}
	if ev.Seq == nil || *ev.Seq != 7 {
		t.Fatalf("seq = %#v", ev.Seq)
	}
	if ev.Attrs["extra"] != "kept" {
		t.Fatalf("unknown field was not preserved in attrs: %#v", ev.Attrs)
	}
	if ev.Raw["extra"] != "kept" {
		t.Fatalf("unknown field was not preserved in raw: %#v", ev.Raw)
	}
}

func TestNormalizeJSONLineMissingOptionalFields(t *testing.T) {
	before := time.Now().UTC().Add(-time.Second)
	ev, err := NormalizeJSONLine([]byte(`{"message":"hello"}`))
	if err != nil {
		t.Fatalf("NormalizeJSONLine returned error: %v", err)
	}
	after := time.Now().UTC().Add(time.Second)
	if ev.EventID == "" {
		t.Fatal("expected generated event id")
	}
	if ev.Service != "unknown" {
		t.Fatalf("service = %q", ev.Service)
	}
	if ev.Level != "info" {
		t.Fatalf("level = %q", ev.Level)
	}
	if ev.TS.Before(before) || ev.TS.After(after) {
		t.Fatalf("generated timestamp outside expected range: %s", ev.TS)
	}
}

func TestNormalizeJSONLineMalformed(t *testing.T) {
	if _, err := NormalizeJSONLine([]byte(`{"message":`)); err == nil {
		t.Fatal("expected malformed JSON error")
	}
}

func TestNormalizeAliases(t *testing.T) {
	ev, err := NormalizeJSONLine([]byte(`{"timestamp":1776866400000,"severity_text":"warning","msg":"careful","environment":"dev","operation":"sync","sequence_number":12}`))
	if err != nil {
		t.Fatalf("NormalizeJSONLine returned error: %v", err)
	}
	if ev.TS.Format(time.RFC3339) != "2026-04-22T14:00:00Z" {
		t.Fatalf("timestamp = %s", ev.TS.Format(time.RFC3339))
	}
	if ev.Level != "warn" {
		t.Fatalf("level = %q", ev.Level)
	}
	if ev.Message != "careful" {
		t.Fatalf("message = %q", ev.Message)
	}
	if ev.Env != "dev" {
		t.Fatalf("env = %q", ev.Env)
	}
	if ev.Op != "sync" {
		t.Fatalf("op = %q", ev.Op)
	}
	if ev.Seq == nil || *ev.Seq != 12 {
		t.Fatalf("seq = %#v", ev.Seq)
	}
}
