package server

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// SchemaOption mutates an inferred JSON Schema before registering a tool.
type SchemaOption func(*jsonschema.Schema)

// InputSchemaFor infers a JSON Schema for In, strips "null" from required array
// fields (Go slices default to ["null", "array"]), and applies any SchemaOptions.
func InputSchemaFor[In any](opts ...SchemaOption) *jsonschema.Schema {
	s, err := jsonschema.For[In](nil)
	if err != nil {
		var zero In
		panic(fmt.Sprintf("mcpserver.InputSchemaFor[%T]: %v", zero, err))
	}

	stripNullOnRequiredArrays(s)

	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}

	return s
}

func stripNullOnRequiredArrays(s *jsonschema.Schema) {
	if s == nil {
		return
	}

	reqSet := make(map[string]bool, len(s.Required))
	for _, r := range s.Required {
		reqSet[r] = true
	}

	for name, prop := range s.Properties {
		if prop == nil {
			continue
		}

		if reqSet[name] && isNullableArray(prop) {
			prop.Type = "array"
			prop.Types = nil
		}

		stripNullOnRequiredArrays(prop)
	}

	if s.Items != nil {
		stripNullOnRequiredArrays(s.Items)
	}
}

func isNullableArray(s *jsonschema.Schema) bool {
	return len(s.Types) == 2 &&
		slices.Contains(s.Types, "null") &&
		slices.Contains(s.Types, "array")
}

// WalkPath navigates through object Properties (stepping through array Items automatically).
// Panics if any segment is missing so schema typos fail fast in unit tests.
func WalkPath(root *jsonschema.Schema, path ...string) *jsonschema.Schema {
	cur := root

	for _, seg := range path {
		if cur == nil {
			panic(fmt.Sprintf("mcpserver.WalkPath: nil schema before %q in %s", seg, strings.Join(path, ".")))
		}

		if (cur.Type == "array" || slices.Contains(cur.Types, "array")) && cur.Items != nil {
			cur = cur.Items
		}

		next, ok := cur.Properties[seg]
		if !ok || next == nil {
			panic(fmt.Sprintf("mcpserver.WalkPath: property %q not found in %s", seg, strings.Join(path, ".")))
		}

		cur = next
	}

	return cur
}

// SetEnum constrains a string property (or array-element property) to an explicit enum.
func SetEnum(path []string, vals ...string) SchemaOption {
	return func(root *jsonschema.Schema) {
		prop := WalkPath(root, path...)
		enum := make([]any, len(vals))

		for i, v := range vals {
			enum[i] = v
		}

		prop.Enum = enum
	}
}

// SetMin sets the JSON Schema minimum bound on a numeric property.
func SetMin(path []string, minVal float64) SchemaOption {
	return func(root *jsonschema.Schema) {
		prop := WalkPath(root, path...)
		v := minVal
		prop.Minimum = &v
	}
}

// SetIntBounds sets both minimum and maximum bounds on a numeric property.
func SetIntBounds(path []string, minVal, maxVal float64) SchemaOption {
	return func(root *jsonschema.Schema) {
		prop := WalkPath(root, path...)
		lo, hi := minVal, maxVal
		prop.Minimum = &lo
		prop.Maximum = &hi
	}
}
