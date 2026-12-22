package server_test

// The OpenAPI document as the QA round reads it: operations, a generator of valid values and a validator for answers.

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"github.com/kittithon-p/dream-social/api"
)

type obj = map[string]any

type qaOp struct {
	method, path string
	raw          obj
	params       []obj
	body         obj    // request schema, nil without a body
	bodyType     string // content type of the body
	permission   string
	sessionOnly  bool
	public       bool // security: []
}

func (o qaOp) name() string { return o.method + " " + o.path }

type qaSpec struct {
	doc obj
	ops []qaOp
}

func loadSpec(t *testing.T) *qaSpec {
	t.Helper()
	s := &qaSpec{}
	if err := yaml.Unmarshal(api.OpenAPI, &s.doc); err != nil {
		t.Fatal(err)
	}
	for path, item := range s.doc["paths"].(obj) {
		shared := list(item.(obj)["parameters"])
		for method, raw := range item.(obj) {
			if method == "parameters" {
				continue
			}
			o := qaOp{method: strings.ToUpper(method), path: path, raw: raw.(obj)}
			for _, p := range append(slices.Clone(shared), list(o.raw["parameters"])...) {
				o.params = append(o.params, s.deref(p.(obj)))
			}
			if rb, ok := o.raw["requestBody"].(obj); ok {
				content := s.deref(rb)["content"].(obj)
				// One content type per operation, always the same: JSON where there is a choice.
				types := slices.Sorted(maps.Keys(content))
				if slices.Contains(types, "application/json") {
					types = []string{"application/json"}
				}
				for _, ct := range types[:1] {
					c := content[ct]
					o.bodyType = ct
					o.body, _ = c.(obj)["schema"].(obj)
					if o.body != nil {
						o.body = s.deref(o.body)
					}
				}
			}
			o.permission, _ = o.raw["x-permission"].(string)
			o.sessionOnly, _ = o.raw["x-session-only"].(bool)
			sec, has := o.raw["security"].([]any)
			// An empty requirement ({}) makes the credentials optional.
			o.public = has && (len(sec) == 0 || slices.ContainsFunc(sec, func(v any) bool { return len(v.(obj)) == 0 }))
			s.ops = append(s.ops, o)
		}
	}
	// Reads first, deletions last, so that the fixtures live as long as possible.
	rank := map[string]int{"GET": 0, "POST": 1, "PUT": 2, "PATCH": 3, "DELETE": 4}
	slices.SortFunc(s.ops, func(a, b qaOp) int {
		if d := rank[a.method] - rank[b.method]; d != 0 {
			return d
		}
		if a.method == "DELETE" { // what hangs under something goes before it
			if d := strings.Count(b.path, "/") - strings.Count(a.path, "/"); d != 0 {
				return d
			}
		}
		return strings.Compare(a.path, b.path)
	})
	return s
}

func list(v any) []any { l, _ := v.([]any); return l }

// deref follows $ref.
func (s *qaSpec) deref(m obj) obj {
	for {
		ref, ok := m["$ref"].(string)
		if !ok {
			return m
		}
		var cur any = s.doc
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			cur = cur.(obj)[part]
		}
		m = cur.(obj)
	}
}

func types(m obj) []string {
	switch t := m["type"].(type) {
	case string:
		return []string{t}
	case []any:
		var out []string
		for _, v := range t {
			out = append(out, fmt.Sprint(v))
		}
		return out
	}
	return nil
}

// sample is a plausible value for a schema; ids gives values for properties by name.
func (s *qaSpec) sample(m obj, name string, ids map[string]any, depth int) any {
	m = s.deref(m)
	if v, ok := ids[name]; ok {
		return v
	}
	if e := list(m["enum"]); len(e) > 0 {
		return e[0]
	}
	for _, k := range []string{"oneOf", "anyOf", "allOf"} {
		if alts := list(m[k]); len(alts) > 0 {
			return s.sample(alts[0].(obj), name, ids, depth)
		}
	}
	t := ""
	if ts := types(m); len(ts) > 0 {
		t = ts[0]
	}
	if _, ok := m["properties"]; ok && t == "" {
		t = "object"
	}
	switch t {
	case "object":
		out := obj{}
		if depth > 3 {
			return out
		}
		required := list(m["required"])
		props, _ := m["properties"].(obj)
		for k, p := range props {
			// Required properties and the top level: optional nested objects are left out.
			if depth == 0 || slices.Contains(required, any(k)) {
				out[k] = s.sample(p.(obj), k, ids, depth+1)
			}
		}
		return out
	case "array":
		item, _ := m["items"].(obj)
		if item == nil || depth > 3 {
			return []any{}
		}
		return []any{s.sample(item, strings.TrimSuffix(name, "s"), ids, depth+1)}
	case "integer", "number":
		if v, ok := m["minimum"].(int); ok {
			return v + 1
		}
		return 1
	case "boolean":
		return false
	}
	switch m["format"] {
	case "uuid":
		return uuid.NewString()
	case "date-time":
		return time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	case "date":
		return time.Now().Add(48 * time.Hour).Format(time.DateOnly)
	case "email":
		return "qa-" + uuid.NewString()[:8] + "@example.com"
	case "uri", "url":
		return "https://qa.invalid/x"
	}
	return "qa " + name
}

var reUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// validate returns the first way value does not match the schema, or "".
func (s *qaSpec) validate(m obj, value any, at string, depth int) string {
	m = s.deref(m)
	if depth > 20 {
		return ""
	}
	for _, alt := range list(m["allOf"]) {
		if msg := s.validate(alt.(obj), value, at, depth+1); msg != "" {
			return msg
		}
	}
	for _, k := range []string{"oneOf", "anyOf"} {
		if alts := list(m[k]); len(alts) > 0 {
			var first string
			for _, alt := range alts {
				msg := s.validate(alt.(obj), value, at, depth+1)
				if msg == "" {
					return ""
				}
				first = cmpOr(first, msg)
			}
			return first
		}
	}
	ts := types(m)
	if len(ts) > 0 {
		ok := false
		for _, t := range ts {
			switch v := value.(type) {
			case nil:
				ok = ok || t == "null"
			case bool:
				ok = ok || t == "boolean"
			case float64:
				ok = ok || t == "number" || t == "integer" && v == math.Trunc(v)
			case string:
				ok = ok || t == "string"
			case []any:
				ok = ok || t == "array"
			case obj:
				ok = ok || t == "object"
			}
		}
		if !ok {
			return fmt.Sprintf("%s: %s, documented as %s", at, kindOf(value), strings.Join(ts, "|"))
		}
	}
	switch v := value.(type) {
	case string:
		if e := list(m["enum"]); len(e) > 0 && !slices.Contains(e, any(v)) {
			return fmt.Sprintf("%s: %q is not in the documented values", at, v)
		}
		if m["format"] == "uuid" && !reUUID.MatchString(v) {
			return at + ": not a uuid"
		}
		if m["format"] == "date-time" {
			if _, err := time.Parse(time.RFC3339, v); err != nil {
				return at + ": not an RFC 3339 time"
			}
		}
	case []any:
		if item, ok := m["items"].(obj); ok {
			for _, x := range v {
				if msg := s.validate(item, x, at+"[]", depth+1); msg != "" {
					return msg
				}
			}
		}
	case obj:
		for _, r := range list(m["required"]) {
			if _, ok := v[fmt.Sprint(r)]; !ok {
				return fmt.Sprintf("%s.%s: required but missing", at, r)
			}
		}
		props, _ := m["properties"].(obj)
		for k, x := range v {
			p, ok := props[k].(obj)
			if !ok {
				if m["additionalProperties"] == false {
					return fmt.Sprintf("%s.%s: not documented", at, k)
				}
				continue
			}
			if msg := s.validate(p, x, at+"."+k, depth+1); msg != "" {
				return msg
			}
		}
	}
	return ""
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func kindOf(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	}
	return "object"
}
