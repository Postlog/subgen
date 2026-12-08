package server

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInputSchemaFor(t *testing.T) {
	t.Parallel()

	type nested struct {
		Kind string `json:"kind" jsonschema:"Nested kind."`
		Port int    `json:"port" jsonschema:"Port number."`
	}

	type sample struct {
		RequiredSlice []nested `json:"items" jsonschema:"Required nested items."`
		OptionalSlice []string `json:"tags,omitempty" jsonschema:"Optional tags."`
		Page          int      `json:"page,omitempty" jsonschema:"Page number."`
	}

	s := InputSchemaFor[sample](
		SetEnum([]string{"items", "kind"}, "vless", "hysteria2"),
		SetIntBounds([]string{"items", "port"}, 1, 65535),
		SetMin([]string{"page"}, 1),
	)

	itemsProp := s.Properties["items"]
	require.NotNil(t, itemsProp)
	assert.Equal(t, "array", itemsProp.Type)
	assert.Empty(t, itemsProp.Types)
	assert.Equal(t, "Required nested items.", itemsProp.Description)

	kindProp := WalkPath(s, "items", "kind")
	assert.Equal(t, []any{"vless", "hysteria2"}, kindProp.Enum)
	assert.Equal(t, "Nested kind.", kindProp.Description)

	portProp := WalkPath(s, "items", "port")
	require.NotNil(t, portProp.Minimum)
	require.NotNil(t, portProp.Maximum)
	assert.InDelta(t, 1.0, *portProp.Minimum, 0.001)
	assert.InDelta(t, 65535.0, *portProp.Maximum, 0.001)

	pageProp := WalkPath(s, "page")
	require.NotNil(t, pageProp.Minimum)
	assert.InDelta(t, 1.0, *pageProp.Minimum, 0.001)

	tagsProp := s.Properties["tags"]
	require.NotNil(t, tagsProp)
	assert.Equal(t, []string{"null", "array"}, tagsProp.Types)
}
