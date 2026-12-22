// Package apidocs reads the embedded OpenAPI file: it renders the reference page of the stable operations and lists
// their contract line by line, so that a test notices when something outsiders rely on changes.
package apidocs

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	i18nfiles "github.com/kittithon-p/dream-social/apps/web/i18n"
)

type object = map[string]any

// Param is one parameter of an operation.
type Param struct {
	Name, In, Type string
	Required       bool
}

// Field is one value of a request or response body.
type Field struct {
	Path, Type string
	Required   bool
}

// Response is one possible answer.
type Response struct {
	Status, Description string
	Fields              []Field
}

// Operation is one stable operation.
type Operation struct {
	Method, Path, ID, Summary, Permission, Tag string
	Params                                     []Param
	Request                                    []Field
	Responses                                  []Response
}

// Spec is the parsed document.
type Spec struct {
	Title, Version, Description string
	Operations                  []Operation // stable only, ordered by path and method
}

var methods = []string{"get", "post", "put", "patch", "delete"}

func str(v any) string { s, _ := v.(string); return s }
func obj(v any) object { m, _ := v.(object); return m }
func list(v any) []any { l, _ := v.([]any); return l }
func keys(m object) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

type reader struct{ doc object }

// deref follows $ref chains; seen stops a schema that contains itself.
func (r reader) deref(node object, seen []string) (object, []string) {
	for {
		ref := str(node["$ref"])
		if ref == "" {
			return node, seen
		}
		if slices.Contains(seen, ref) {
			return object{}, seen
		}
		seen = append(seen, ref)
		next := r.doc
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			next = obj(next[part])
		}
		node = next
	}
}

func kind(s object) string {
	t := str(s["type"])
	if l := list(s["type"]); l != nil {
		parts := make([]string, len(l))
		for i, v := range l {
			parts[i] = fmt.Sprint(v)
		}
		t = strings.Join(parts, "|")
	}
	if f := str(s["format"]); f != "" {
		t += " (" + f + ")"
	}
	if e := list(s["enum"]); e != nil {
		parts := make([]string, len(e))
		for i, v := range e {
			parts[i] = fmt.Sprint(v)
		}
		t += " [" + strings.Join(parts, ", ") + "]"
	}
	if d, ok := s["default"]; ok {
		t += fmt.Sprintf(" default %v", d)
	}
	return strings.TrimSpace(t)
}

// fields flattens a schema into dotted paths.
func (r reader) fields(schema object, path string, required bool, seen []string, out *[]Field) {
	schema, seen = r.deref(schema, seen)
	if path != "" {
		*out = append(*out, Field{Path: path, Type: kind(schema), Required: required})
	}
	if len(seen) > 8 || strings.Count(path, ".") > 6 {
		return
	}
	for _, combined := range []string{"allOf", "oneOf", "anyOf"} {
		for _, part := range list(schema[combined]) {
			r.fields(obj(part), path, required, seen, out)
		}
	}
	props := obj(schema["properties"])
	need := list(schema["required"])
	for _, name := range keys(props) {
		child := name
		if path != "" {
			child = path + "." + name
		}
		r.fields(obj(props[name]), child, slices.Contains(need, any(name)), seen, out)
	}
	if items := obj(schema["items"]); items != nil {
		r.fields(items, path+"[]", false, seen, out)
	}
}

func (r reader) body(holder object) []Field {
	holder, seen := r.deref(holder, nil)
	content := obj(holder["content"])
	var out []Field
	for _, media := range keys(content) {
		r.fields(obj(obj(content[media])["schema"]), "", false, seen, &out)
		break
	}
	return out
}

// Parse reads an OpenAPI document and keeps the operations marked x-stability: stable.
func Parse(raw []byte) (*Spec, error) {
	var doc object
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("apidocs: %w", err)
	}
	r := reader{doc}
	info := obj(doc["info"])
	spec := &Spec{Title: str(info["title"]), Version: str(info["version"]), Description: str(info["description"])}
	paths := obj(doc["paths"])
	for _, path := range keys(paths) {
		item := obj(paths[path])
		for _, method := range methods {
			op := obj(item[method])
			if str(op["x-stability"]) != "stable" {
				continue
			}
			o := Operation{Method: strings.ToUpper(method), Path: path, ID: str(op["operationId"]), Summary: str(op["summary"]),
				Permission: str(op["x-permission"])}
			if tags := list(op["tags"]); len(tags) > 0 {
				o.Tag = str(tags[0])
			}
			for _, p := range append(slices.Clone(list(item["parameters"])), list(op["parameters"])...) {
				param, seen := r.deref(obj(p), nil)
				schema, _ := r.deref(obj(param["schema"]), seen)
				required, _ := param["required"].(bool)
				o.Params = append(o.Params, Param{Name: str(param["name"]), In: str(param["in"]), Type: kind(schema), Required: required})
			}
			o.Request = r.body(obj(op["requestBody"]))
			responses := obj(op["responses"])
			for _, status := range keys(responses) {
				res, _ := r.deref(obj(responses[status]), nil)
				o.Responses = append(o.Responses, Response{Status: status, Description: str(res["description"]), Fields: r.body(res)})
			}
			spec.Operations = append(spec.Operations, o)
		}
	}
	return spec, nil
}

// Contract lists what an outside program can rely on, one fact per line: the stable operations with their
// parameters, fields, types and answers, and the error codes. Lines starting with "require" are things a caller must
// send; a new one breaks existing callers, and so does any other line that disappears.
func (s *Spec) Contract() ([]string, error) {
	var out []string
	for _, o := range s.Operations {
		op := o.Method + " " + o.Path
		out = append(out, "operation "+op)
		if o.Permission != "" {
			out = append(out, "scope "+op+" "+o.Permission)
		}
		for _, p := range o.Params {
			out = append(out, fmt.Sprintf("param %s %s %s %s", op, p.In, p.Name, p.Type))
			if p.Required {
				out = append(out, fmt.Sprintf("require %s %s %s", op, p.In, p.Name))
			}
		}
		for _, f := range o.Request {
			out = append(out, fmt.Sprintf("request %s %s %s", op, f.Path, f.Type))
			if f.Required {
				out = append(out, fmt.Sprintf("require %s body %s", op, f.Path))
			}
		}
		for _, res := range o.Responses {
			out = append(out, fmt.Sprintf("response %s %s", op, res.Status))
			for _, f := range res.Fields {
				out = append(out, fmt.Sprintf("response %s %s %s %s", op, res.Status, f.Path, f.Type))
			}
		}
	}
	raw, err := i18nfiles.FS.ReadFile("messages/en.json")
	if err != nil {
		return nil, err
	}
	var dictionary struct {
		Errors struct {
			Codes map[string]string `json:"codes"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &dictionary); err != nil {
		return nil, err
	}
	for code := range dictionary.Errors.Codes {
		out = append(out, "error "+code)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}
