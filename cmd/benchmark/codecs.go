package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"time"

	"github.com/beastixq/marketplace/internal/model"
	gojson "github.com/goccy/go-json"
	"github.com/shopspring/decimal"
)

type codec struct {
	name      string
	marshal   func(any) ([]byte, error)
	unmarshal func([]byte, any) error
}

var codecs = [...]codec{
	{name: "encoding/json", marshal: json.Marshal, unmarshal: json.Unmarshal},
	{name: "go-json", marshal: gojson.Marshal, unmarshal: gojson.Unmarshal},
}

func product() model.Product {
	description := "Листовой чай, упаковка 100 г <сорт & происхождение>"
	rating := float32(4.5)
	return model.Product{
		ID:               1,
		SellerID:         2,
		Name:             "Чёрный чай",
		Description:      &description,
		Price:            decimal.RequireFromString("1590.25"),
		StockQuantity:    40,
		ReservedQuantity: 3,
		Rating:           &rating,
		CreatedAt:        time.Date(2026, 1, 1, 12, 34, 56, 789000000, time.UTC),
	}
}

var operationsByDepth = map[int]int{
	1:   4_000,
	10:  2_500,
	100: 500,
}

type productNode struct {
	Child   *productNode   `json:"child,omitempty"`
	Product *model.Product `json:"product,omitempty"`
}

func nestedProduct(depth int) productNode {
	item := product()
	node := &productNode{Product: &item}
	for level := 2; level < depth; level++ {
		node = &productNode{Child: node}
	}
	return *node
}

func verifyCodecs() error {
	ordinary := product()
	absent := ordinary
	absent.Description = nil
	absent.Rating = nil
	explicitZero := ordinary
	empty := ""
	zero := float32(0)
	deletedAt := ordinary.CreatedAt.Add(time.Hour)
	explicitZero.Description = &empty
	explicitZero.Rating = &zero
	explicitZero.DeletedAt = &deletedAt

	for _, input := range []model.Product{ordinary, absent, explicitZero} {
		if err := verifyProduct(input); err != nil {
			return err
		}
	}
	for _, depth := range []int{10, 100} {
		if err := verifyProduct(nestedProduct(depth)); err != nil {
			return fmt.Errorf("depth %d: %w", depth, err)
		}
	}
	return nil
}

func verifyProduct[T any](input T) error {
	want, err := json.Marshal(input)
	if err != nil {
		return err
	}
	for _, c := range codecs {
		encoded, err := c.marshal(input)
		if err != nil {
			return fmt.Errorf("%s encodes product: %w", c.name, err)
		}
		if !bytes.Equal(encoded, want) {
			return fmt.Errorf("%s produced different JSON: %s", c.name, encoded)
		}

		var decoded T
		if err := c.unmarshal(want, &decoded); err != nil {
			return fmt.Errorf("%s decodes product: %w", c.name, err)
		}
		if !reflect.DeepEqual(decoded, input) {
			return fmt.Errorf("%s decoded a different product", c.name)
		}
	}
	return nil
}

type benchmarkCase struct {
	depth     int
	scenario  string
	library   string
	operation func() error
}

func benchmarkCases(depth int) ([]benchmarkCase, error) {
	if depth == 1 {
		return productCases(product(), depth)
	}
	return productCases(nestedProduct(depth), depth)
}

func productCases[T any](input T, depth int) ([]benchmarkCase, error) {
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	var cases []benchmarkCase
	for _, scenario := range []string{"encode", "decode", "round_trip"} {
		for _, c := range codecs {
			cases = append(cases, benchmarkCase{
				depth:     depth,
				scenario:  scenario,
				library:   c.name,
				operation: productOperation(scenario, c, input, encoded),
			})
		}
	}
	return append(cases, benchmarkCase{
		scenario: "overhead", library: "noop", operation: func() error { return nil },
	}), nil
}

func productOperation[T any](scenario string, c codec, input T, encoded []byte) func() error {
	switch scenario {
	case "encode":
		return func() error {
			_, err := c.marshal(input)
			return err
		}
	case "decode":
		return func() error {
			var output T
			return c.unmarshal(encoded, &output)
		}
	case "round_trip":
		return func() error {
			data, err := c.marshal(input)
			if err != nil {
				return err
			}
			var output T
			return c.unmarshal(data, &output)
		}
	default:
		panic("unknown product scenario: " + scenario)
	}
}
