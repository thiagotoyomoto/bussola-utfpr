package graph_events

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const maxPersonNameLength = 200

func NormalizePersonName(value string) string {
	return normalizePersonName(value)
}

func normalizePersonName(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))

	decomposed := norm.NFD.String(value)
	pendingSpace := false

	for _, r := range decomposed {
		switch {
		case unicode.Is(unicode.Mn, r):

		case unicode.IsSpace(r):

			pendingSpace = true
		case unicode.IsControl(r):

		default:
			if pendingSpace && builder.Len() > 0 {
				builder.WriteByte(' ')
			}
			pendingSpace = false
			builder.WriteRune(unicode.ToLower(r))
		}
	}

	return truncateRunes(builder.String(), maxPersonNameLength)
}

func truncateRunes(value string, limit int) string {
	if limit < 0 {
		return ""
	}

	count := 0
	for index := range value {
		if count == limit {
			return strings.TrimSpace(value[:index])
		}
		count++
	}
	return strings.TrimSpace(value)
}
