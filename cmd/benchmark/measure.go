package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"time"
)

type sample struct {
	started  time.Time
	finished time.Time
	err      error
}

type phase struct {
	Operations int   `json:"operations"`
	ElapsedNS  int64 `json:"elapsed_ns"`
}

type caseResult struct {
	Case          int    `json:"case"`
	Depth         int    `json:"depth"`
	Scenario      string `json:"scenario"`
	Library       string `json:"library"`
	StartedUnixNS int64  `json:"started_unix_ns"`
	Warmup        phase  `json:"warmup"`
	Measurement   phase  `json:"measurement"`
	Teardown      phase  `json:"teardown"`
}

func runCase(id int, item benchmarkCase, warmupCount, sampleCount int, output, metadata io.Writer) error {
	samples := make([]sample, sampleCount)
	startedWarmup := time.Now()
	for i := 0; i < warmupCount; i++ {
		if err := item.operation(); err != nil {
			return fmt.Errorf("warmup operation %d: %w", i+1, err)
		}
	}

	startedMeasurement := time.Now()
	measure(item.operation, samples)
	startedTeardown := time.Now()
	if err := writeSamples(output, id, startedMeasurement, samples); err != nil {
		return err
	}
	result := caseResult{
		Case:          id,
		Depth:         item.depth,
		Scenario:      item.scenario,
		Library:       item.library,
		StartedUnixNS: startedMeasurement.UnixNano(),
		Warmup:        phase{warmupCount, startedMeasurement.Sub(startedWarmup).Nanoseconds()},
		Measurement:   phase{sampleCount, startedTeardown.Sub(startedMeasurement).Nanoseconds()},
		Teardown:      phase{0, time.Since(startedTeardown).Nanoseconds()},
	}
	return json.NewEncoder(metadata).Encode(result)
}

func measure(operation func() error, samples []sample) {
	for i := range samples {
		started := time.Now()
		err := operation()
		finished := time.Now()
		samples[i] = sample{started: started, finished: finished, err: err}
	}
}

func writeSamples(output io.Writer, id int, origin time.Time, samples []sample) error {
	for i, s := range samples {
		if s.err != nil {
			return fmt.Errorf("measured operation %d: %w", i+1, s.err)
		}
	}

	buffer := bufio.NewWriterSize(output, 64*1024)
	line := make([]byte, 0, 48)
	for _, s := range samples {
		line = strconv.AppendInt(line[:0], int64(id), 10)
		line = append(line, ',')
		line = strconv.AppendInt(line, s.started.Sub(origin).Nanoseconds(), 10)
		line = append(line, ',')
		line = strconv.AppendInt(line, s.finished.Sub(s.started).Nanoseconds(), 10)
		line = append(line, '\n')
		if _, err := buffer.Write(line); err != nil {
			return err
		}
	}
	return buffer.Flush()
}
