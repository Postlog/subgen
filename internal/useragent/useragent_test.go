package useragent

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeHeader(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "ClashMi/1.0", SanitizeHeader("  ClashMi/1.0\r\n\x00\u202e ", MaxUserAgentBytes))
	assert.Len(t, SanitizeHeader(strings.Repeat("a", 500), MaxUserAgentBytes), MaxUserAgentBytes)
	assert.Len(t, SanitizeHeader(strings.Repeat("b", 500), MaxHWIDBytes), MaxHWIDBytes)
}

func TestLabel(t *testing.T) {
	t.Parallel()

	label, plat := Label("ClashMi/1.0.15 platform/ios")
	assert.Equal(t, "Clash Mi 1.0.15", label)
	assert.Equal(t, "iOS", plat)
}
