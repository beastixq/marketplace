package v2

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"mime"
	"net/http"
	"net/mail"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/beastixq/marketplace/api"
	dto "github.com/beastixq/marketplace/internal/api/v2"
	"gopkg.in/yaml.v3"
)

type operation struct {
	path, method string
	schema       map[string]any
	parameters   []map[string]any
	public       bool
	optionalAuth bool
	media        string
}

var document map[string]any
var operations map[string]operation

func init() {
	if err := yaml.Unmarshal(api.Specification, &document); err != nil {
		panic(err)
	}
	operations = map[string]operation{}
	paths := asMap(document["paths"])
	for path, p := range paths {
		pm := asMap(p)
		for method, m := range pm {
			op := asMap(m)
			id, _ := op["operationId"].(string)
			if id == "" {
				continue
			}
			o := operation{path: path, method: strings.ToUpper(method)}
			for _, src := range []any{pm["parameters"], op["parameters"]} {
				for _, v := range asSlice(src) {
					o.parameters = append(o.parameters, resolve(asMap(v)))
				}
			}
			if security, ok := op["security"]; ok {
				for _, v := range asSlice(security) {
					if len(asMap(v)) == 0 {
						o.public = true
					}
				}
				if len(asSlice(security)) == 0 {
					o.public = true
				}
			}
			rb := resolve(asMap(op["requestBody"]))
			for media, v := range asMap(rb["content"]) {
				o.media = media
				o.schema = asMap(asMap(v)["schema"])
			}
			if o.public && len(asSlice(op["security"])) > 1 {
				o.optionalAuth = true
			}
			operations[id] = o
		}
	}
}
func asMap(v any) map[string]any { m, _ := v.(map[string]any); return m }
func asSlice(v any) []any        { s, _ := v.([]any); return s }
func resolve(s map[string]any) map[string]any {
	if ref, ok := s["$ref"].(string); ok {
		var v any = document
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			v = asMap(v)[part]
		}
		return asMap(v)
	}
	return s
}
func number(v any) (*big.Rat, bool) {
	raw := fmt.Sprint(v)
	if i := strings.IndexAny(raw, "eE"); i >= 0 {
		exponent, err := strconv.ParseInt(raw[i+1:], 10, 32)
		if err != nil || exponent < -1000 || exponent > 1000 {
			return nil, false
		}
	}
	n, ok := new(big.Rat).SetString(raw)
	return n, ok
}
func schemaError(schema map[string]any, v any, path string) error {
	s := resolve(schema)
	for _, key := range []string{"oneOf", "anyOf"} {
		if alts := asSlice(s[key]); len(alts) > 0 {
			for _, alt := range alts {
				if schemaError(asMap(alt), v, path) == nil {
					return nil
				}
			}
			return fmt.Errorf("%s: value does not match an allowed representation", path)
		}
	}
	if all := asSlice(s["allOf"]); len(all) > 0 {
		for _, part := range all {
			if err := schemaError(asMap(part), v, path); err != nil {
				return err
			}
		}
	}
	types := []string{}
	switch t := s["type"].(type) {
	case string:
		types = []string{t}
	case []any:
		for _, t := range t {
			types = append(types, fmt.Sprint(t))
		}
	}
	matches := len(types) == 0
	for _, t := range types {
		switch t {
		case "null":
			matches = matches || v == nil
		case "object":
			_, ok := v.(map[string]any)
			matches = matches || ok
		case "array":
			_, ok := v.([]any)
			matches = matches || ok
		case "string":
			_, ok := v.(string)
			matches = matches || ok
		case "boolean":
			_, ok := v.(bool)
			matches = matches || ok
		case "number", "integer":
			if n, ok := v.(json.Number); ok {
				r, valid := number(n)
				matches = matches || (valid && (t == "number" || r.IsInt()))
			}
		}
	}
	if !matches {
		return fmt.Errorf("%s: incorrect type", path)
	}
	if v == nil {
		return nil
	}
	if c, ok := s["const"]; ok && !reflect.DeepEqual(c, v) {
		return fmt.Errorf("%s: invalid constant", path)
	}
	if enums := asSlice(s["enum"]); len(enums) > 0 {
		ok := false
		for _, e := range enums {
			if fmt.Sprint(e) == fmt.Sprint(v) {
				ok = true
			}
		}
		if !ok {
			return fmt.Errorf("%s: unsupported value", path)
		}
	}
	switch value := v.(type) {
	case map[string]any:
		if minimum, ok := s["minProperties"]; ok && len(value) < intValue(minimum) {
			return fmt.Errorf("%s: empty patch", path)
		}
		for _, required := range asSlice(s["required"]) {
			if _, ok := value[fmt.Sprint(required)]; !ok {
				return fmt.Errorf("%s/%s: required", path, required)
			}
		}
		props := asMap(s["properties"])
		for name, item := range value {
			prop, ok := props[name]
			if !ok {
				if s["additionalProperties"] == false {
					return fmt.Errorf("%s/%s: unknown field", path, name)
				}
				continue
			}
			if err := schemaError(asMap(prop), item, path+"/"+name); err != nil {
				return err
			}
		}
	case []any:
		if min, ok := s["minItems"]; ok && len(value) < intValue(min) {
			return fmt.Errorf("%s: too few items", path)
		}
		seen := map[string]bool{}
		for i, item := range value {
			b, _ := json.Marshal(item)
			if s["uniqueItems"] == true && seen[string(b)] {
				return fmt.Errorf("%s: duplicate item", path)
			}
			seen[string(b)] = true
			if err := schemaError(asMap(s["items"]), item, path+"/"+strconv.Itoa(i)); err != nil {
				return err
			}
		}
	case string:
		length := utf8.RuneCountInString(value)
		if min, ok := s["minLength"]; ok && length < intValue(min) {
			return fmt.Errorf("%s: too short", path)
		}
		if max, ok := s["maxLength"]; ok && length > intValue(max) {
			return fmt.Errorf("%s: too long", path)
		}
		if pattern, ok := s["pattern"].(string); ok {
			if strings.Contains(pattern, "(?!0") {
				if !regexp.MustCompile(`^(0|[1-9][0-9]{0,9})\.[0-9]{2}$`).MatchString(value) || value == "0.00" {
					return fmt.Errorf("%s: invalid price", path)
				}
			} else {
				re, err := regexp.Compile(pattern)
				if err != nil {
					return fmt.Errorf("%s: unsupported pattern", path)
				}
				if !re.MatchString(value) {
					return fmt.Errorf("%s: invalid format", path)
				}
			}
		}
		switch s["format"] {
		case "email":
			a, e := mail.ParseAddress(value)
			if e != nil || a.Address != value || !strings.Contains(value, "@") {
				return fmt.Errorf("%s: invalid email", path)
			}
		case "date-time":
			if _, e := time.Parse(time.RFC3339, value); e != nil {
				return fmt.Errorf("%s: invalid timestamp", path)
			}
		}
	case json.Number:
		n, ok := number(value)
		if !ok {
			return fmt.Errorf("%s: invalid number", path)
		}
		for _, key := range []string{"minimum", "maximum"} {
			if bound, ok := s[key]; ok {
				b, _ := number(bound)
				if b != nil && ((key == "minimum" && n.Cmp(b) < 0) || (key == "maximum" && n.Cmp(b) > 0)) {
					return fmt.Errorf("%s: out of range", path)
				}
			}
		}
	}
	return nil
}
func intValue(v any) int { i, _ := strconv.Atoi(fmt.Sprint(v)); return i }
func strictJSON(raw []byte) (any, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("invalid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	v, err := uniqueValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err = dec.Token(); err != io.EOF {
		return nil, errors.New("expected one JSON document")
	}
	return v, nil
}
func uniqueValue(d *json.Decoder) (any, error) {
	t, e := d.Token()
	if e != nil {
		return nil, e
	}
	if delim, ok := t.(json.Delim); ok {
		switch delim {
		case '{':
			m := map[string]any{}
			for d.More() {
				key, e := d.Token()
				if e != nil {
					return nil, e
				}
				name, ok := key.(string)
				if !ok {
					return nil, errors.New("invalid key")
				}
				if _, ok := m[name]; ok {
					return nil, errors.New("duplicate JSON member")
				}
				v, e := uniqueValue(d)
				if e != nil {
					return nil, e
				}
				m[name] = v
			}
			_, e = d.Token()
			return m, e
		case '[':
			a := []any{}
			for d.More() {
				v, e := uniqueValue(d)
				if e != nil {
					return nil, e
				}
				a = append(a, v)
			}
			_, e = d.Token()
			return a, e
		}
		return nil, errors.New("unexpected delimiter")
	}
	return t, nil
}
func decodeBody(w http.ResponseWriter, r *http.Request, op operation, target any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != op.media {
		problem(w, r, http.StatusUnsupportedMediaType, "unsupported_media_type", "Unsupported content type")
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		problem(w, r, http.StatusBadRequest, "invalid_request", "Cannot read request body")
		return false
	}
	v, err := strictJSON(raw)
	if err != nil {
		problem(w, r, http.StatusBadRequest, "invalid_request", "Malformed JSON")
		return false
	}
	if err = schemaError(op.schema, v, ""); err != nil {
		writeProblem(w, r, http.StatusUnprocessableEntity, "validation_failed", err.Error(), []dto.Violation{{Field: "", Code: "invalid", Message: err.Error()}})
		return false
	}
	if err = json.Unmarshal(raw, target); err != nil {
		problem(w, r, http.StatusUnprocessableEntity, "validation_failed", "Invalid request value")
		return false
	}
	return true
}
func validateQuery(r *http.Request, op operation) error {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return err
	}
	allowed := map[string]map[string]any{}
	for _, p := range op.parameters {
		if p["in"] == "query" {
			allowed[fmt.Sprint(p["name"])] = p
		}
	}
	for name, values := range q {
		p, ok := allowed[name]
		if !ok {
			return fmt.Errorf("unknown query parameter %s", name)
		}
		if len(values) != 1 {
			return fmt.Errorf("duplicate query parameter %s", name)
		}
		s := resolve(asMap(p["schema"]))
		var v any = values[0]
		if !utf8.ValidString(name) || !utf8.ValidString(values[0]) {
			return errors.New("invalid UTF-8 query")
		}
		if name == "parent" && values[0] != "root" {
			if _, err := strconv.ParseInt(values[0], 10, 64); err != nil {
				return fmt.Errorf("invalid integer %s", name)
			}
			v = json.Number(values[0])
		}
		switch s["type"] {
		case "integer", "number":
			if _, err := strconv.ParseInt(values[0], 10, 64); err != nil {
				return fmt.Errorf("invalid integer %s", name)
			}
			v = json.Number(values[0])
		case "boolean":
			if values[0] != "true" && values[0] != "false" {
				return fmt.Errorf("invalid boolean %s", name)
			}
			v = values[0] == "true"
		case "array":
			items := []any{}
			for _, part := range strings.Split(values[0], ",") {
				if _, err := strconv.ParseInt(part, 10, 64); err != nil {
					return fmt.Errorf("invalid integer %s", name)
				}
				items = append(items, json.Number(part))
			}
			v = items
		}
		if err := schemaError(s, v, "/"+name); err != nil {
			return err
		}
	}
	for name, p := range allowed {
		if p["required"] == true {
			if _, ok := q[name]; !ok {
				return fmt.Errorf("missing query parameter %s", name)
			}
		}
	}
	return nil
}
