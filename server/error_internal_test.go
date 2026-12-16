package server

import (
	"strings"
	"testing"
)

func TestErrorTemplateFallbacks(t *testing.T) {
	original := htmlTemplate
	t.Cleanup(func() { htmlTemplate = original })

	t.Run("returns parse error", func(t *testing.T) {
		htmlTemplate = "{{"

		got := errorTemplate(500, "title", "description")
		if got == "" || !strings.Contains(got, "template") {
			t.Fatalf("expected template parse error, got %q", got)
		}
	})

	t.Run("returns execute error", func(t *testing.T) {
		htmlTemplate = `{{ call .status }}`

		got := errorTemplate(500, "title", "description")
		if got == "" || !strings.Contains(got, "executing") {
			t.Fatalf("expected template execute error, got %q", got)
		}
	})
}
