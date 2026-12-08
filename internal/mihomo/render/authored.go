package render

import (
	"strings"

	"github.com/postlog/subgen/internal/mihomo"
)

// RenderAuthoredProvider renders an authored rule-provider's matcher tree as classical
// text (one matcher per line, no routing target). Supported IP matchers append
// ",no-resolve" when enabled at any depth; logical matchers render
// "TYPE,((child1),(child2),...)".
func RenderAuthoredProvider(matchers []mihomo.RoutingRule) []byte {
	if len(matchers) == 0 {
		return []byte{}
	}

	lines := make([]string, 0, len(matchers))
	for _, m := range matchers {
		lines = append(lines, renderAuthoredMatcher(m))
	}

	return []byte(strings.Join(lines, "\n") + "\n")
}

func renderAuthoredMatcher(m mihomo.RoutingRule) string {
	if m.Type.IsLogical() {
		parts := make([]string, 0, len(m.Children))
		for _, c := range m.Children {
			parts = append(parts, "("+renderAuthoredMatcher(c)+")")
		}

		return m.Type.String() + ",(" + strings.Join(parts, ",") + ")"
	}

	line := m.Type.String()
	if m.Value != nil {
		line += "," + *m.Value
	}

	if m.NoResolve != nil && *m.NoResolve {
		line += ",no-resolve"
	}

	return line
}
