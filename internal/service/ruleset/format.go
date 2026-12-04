package ruleset

import (
	"bufio"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// matchesFormat applies the same checks to an admin probe and a staged mirror.
func matchesFormat(r io.Reader, format string) bool {
	switch strings.ToLower(format) {
	case "mrs":
		var header [4]byte

		_, err := io.ReadFull(r, header[:])

		return err == nil && header == [4]byte{0x28, 0xB5, 0x2F, 0xFD} // zstd frame
	case "yaml":
		var doc map[string]any
		if err := yaml.NewDecoder(r).Decode(&doc); err != nil {
			return false
		}

		_, ok := doc["payload"].([]any)

		return ok
	default:
		return isRuleText(r)
	}
}

// isRuleText checks UTF-8 through EOF, skips comment lines and rejects HTML/XML.
func isRuleText(r io.Reader) bool {
	reader := bufio.NewReader(r)
	firstContent, lineStart, hasRule := true, true, false

	for {
		ch, size, err := reader.ReadRune()
		if err != nil {
			return err == io.EOF && hasRule
		}

		if ch == utf8.RuneError && size == 1 {
			return false
		}

		if ch == '\n' {
			lineStart = true
			continue
		}

		if !lineStart || unicode.IsSpace(ch) {
			continue
		}

		if firstContent && ch == '<' {
			return false
		}

		if ch != '#' {
			hasRule = true
		}

		firstContent, lineStart = false, false
	}
}
