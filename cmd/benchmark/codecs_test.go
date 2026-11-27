package main

import (
	"encoding/json"
	"testing"
)

func TestProductFixtures_JSONDepth(t *testing.T) {
	fixtures := []struct {
		depth int
		value any
	}{
		{1, product()},
		{10, nestedProduct(10)},
		{100, nestedProduct(100)},
	}
	for _, f := range fixtures {
		encoded, err := json.Marshal(f.value)
		if err != nil {
			t.Fatal(err)
		}
		var decoded any
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}
		if got := jsonDepth(decoded); got != f.depth {
			t.Errorf("fixture for depth %d has JSON depth %d", f.depth, got)
		}
	}
}

func jsonDepth(value any) int {
	fields, ok := value.(map[string]any)
	if !ok {
		return 0
	}
	depth := 1
	for _, field := range fields {
		depth = max(depth, 1+jsonDepth(field))
	}
	return depth
}
