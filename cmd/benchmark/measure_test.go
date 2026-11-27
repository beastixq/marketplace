package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestRunCase_PhaseCounts(t *testing.T) {
	calls := 0
	item := benchmarkCase{operation: func() error {
		calls++
		return nil
	}}
	var raw, metadata bytes.Buffer
	if err := runCase(0, item, 2, 3, &raw, &metadata); err != nil {
		t.Fatal(err)
	}

	var result caseResult
	if err := json.Unmarshal(metadata.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if calls != 5 || result.Warmup.Operations != 2 ||
		result.Measurement.Operations != 3 || result.Teardown.Operations != 0 {
		t.Fatalf("unexpected counts after %d calls: %+v", calls, result)
	}
	if got := strings.Count(raw.String(), "\n"); got != 3 {
		t.Fatalf("CSV contains %d samples, want 3", got)
	}
}

func TestRunCase_RejectsFailedMeasurement(t *testing.T) {
	failed := errors.New("codec failed")
	calls := 0
	item := benchmarkCase{operation: func() error {
		calls++
		if calls == 2 {
			return failed
		}
		return nil
	}}
	var raw, metadata bytes.Buffer
	if err := runCase(0, item, 1, 2, &raw, &metadata); !errors.Is(err, failed) {
		t.Fatalf("got %v, want %v", err, failed)
	}
	if raw.Len() != 0 || metadata.Len() != 0 {
		t.Fatal("the failed measurement must not publish samples or metadata")
	}
}
