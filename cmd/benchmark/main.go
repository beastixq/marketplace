package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	depth := flag.Int("depth", 1, "JSON depth (1, 10 or 100)")
	warmup := flag.Int("warmup", 0, "warmup operations per case (0 uses the depth default)")
	bench := flag.Int("bench", 0, "measured operations per case (0 uses the depth default)")
	reverse := flag.Bool("reverse", false, "run go-json before encoding/json")
	verify := flag.Bool("verify", false, "check the codecs on the test products")
	flag.Parse()

	operations, ok := operationsByDepth[*depth]
	if !ok {
		return fmt.Errorf("unsupported JSON depth %d; use 1, 10 or 100", *depth)
	}

	if *warmup < 0 || *bench < 0 {
		return fmt.Errorf("warmup and bench counts must not be negative")
	}
	if *warmup == 0 {
		*warmup = operations
	}
	if *bench == 0 {
		*bench = operations
	}

	if *verify {
		if err := verifyCodecs(); err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Both codecs produced identical JSON and restored all fields at depths 1, 10 and 100.")
		return writeExperimentInfo(*warmup, *bench)
	}

	cases, err := benchmarkCases(*depth)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(os.Stdout, "case,offset_ns,latency_ns"); err != nil {
		return err
	}

	for i := range cases {
		id := i
		// On even trials, swap the codecs in each scenario and keep the overhead case last.
		if *reverse && i < len(cases)-1 {
			id = i ^ 1
		}
		if err := runCase(id, cases[id], *warmup, *bench, os.Stdout, os.Stderr); err != nil {
			return fmt.Errorf("benchmark case %d: %w", id, err)
		}
	}
	return nil
}

func writeExperimentInfo(warmup, bench int) error {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return fmt.Errorf("read benchmark build info")
	}
	for _, dependency := range info.Deps {
		if dependency.Path == "github.com/goccy/go-json" {
			return json.NewEncoder(os.Stdout).Encode(map[string]any{
				"go_version":      fmt.Sprintf("go version %s %s/%s", info.GoVersion, runtime.GOOS, runtime.GOARCH),
				"go_json_version": dependency.Version,
				"warmup":          warmup,
				"bench":           bench,
			})
		}
	}
	return fmt.Errorf("go-json module is missing from benchmark build info")
}
