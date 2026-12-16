package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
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

func TestErrorUsesDefaultMessageForPlainWriter(t *testing.T) {
	rec := httptest.NewRecorder()

	Error(rec, errors.New("plain writer error"), http.StatusNotFound)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "Something went wrong") {
		t.Errorf("expected default 404 page, got %q", body)
	}
	if body := rec.Body.String(); strings.Contains(body, "plain writer error") {
		t.Errorf("expected default message instead of raw error, got %q", body)
	}
}
