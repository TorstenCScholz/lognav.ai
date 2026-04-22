package ingest

import (
	"bufio"
	"context"
	"io"
	"strings"

	"lognav.ai/internal/event"
)

type Sink interface {
	Insert(context.Context, event.Event) error
}

type Report struct {
	Source   string      `json:"source,omitempty"`
	Read     int         `json:"read"`
	Ingested int         `json:"ingested"`
	Failed   int         `json:"failed"`
	Errors   []LineError `json:"errors,omitempty"`
}

type LineError struct {
	Line  int    `json:"line"`
	Error string `json:"error"`
}

func NDJSON(ctx context.Context, r io.Reader, sink Sink) Report {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	report := Report{}
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		report.Read++
		ev, err := event.NormalizeJSONLine([]byte(line))
		if err != nil {
			report.addError(report.Read, err)
			continue
		}
		if err := sink.Insert(ctx, ev); err != nil {
			report.addError(report.Read, err)
			continue
		}
		report.Ingested++
	}
	if err := scanner.Err(); err != nil {
		report.addError(report.Read+1, err)
	}
	return report
}

func (r *Report) addError(line int, err error) {
	r.Failed++
	if len(r.Errors) < 20 {
		r.Errors = append(r.Errors, LineError{Line: line, Error: err.Error()})
	}
}
