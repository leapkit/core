package form

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// RegisterUUID registers a custom form decoder for any UUID type T using parse
// (for example uuid.FromString or uuid.Parse). Empty or whitespace-only values
// decode to the zero value of T without error.
func RegisterUUID[T any](parse func(string) (T, error)) {
	RegisterCustomTypeFunc(func(s string) (T, error) {
		var zero T
		s = strings.TrimSpace(s)
		if s == "" {
			return zero, nil
		}

		return parse(s)
	})
}

// RegisterDateLayouts registers a custom time.Time decoder that tries the given
// layouts in order before falling back to Go's standard time layouts. Empty or
// whitespace-only values decode to the zero time.Time without error.
func RegisterDateLayouts(layouts ...string) {
	all := make([]string, 0, len(layouts)+len(defaultTimeLayouts))
	all = append(all, layouts...)
	all = append(all, defaultTimeLayouts...)

	RegisterCustomTypeFunc(func(s string) (time.Time, error) {
		s = strings.TrimSpace(s)
		if s == "" {
			return time.Time{}, nil
		}

		for _, layout := range all {
			if t, err := time.Parse(layout, s); err == nil {
				return t, nil
			}
		}

		return time.Time{}, fmt.Errorf("invalid time value: %q", s)
	})
}

// RegisterCommaInt registers a custom int decoder that strips thousands
// separators (",") before parsing (for example "1,234" -> 1234). Empty or
// whitespace-only values decode to 0 without error.
func RegisterCommaInt() {
	RegisterCustomTypeFunc(func(s string) (int, error) {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, nil
		}

		s = strings.ReplaceAll(s, ",", "")
		n, err := strconv.Atoi(s)
		if err != nil {
			return 0, fmt.Errorf("invalid int value: %q", s)
		}

		return n, nil
	})
}
