package render_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.leapkit.dev/core/render"
)

func TestHTML(t *testing.T) {
	t.Run("renders node with status and default content type", func(t *testing.T) {
		rec := httptest.NewRecorder()
		node := render.NodeFunc(func(w io.Writer) error {
			_, err := io.WriteString(w, "<h1>Hello</h1>")
			return err
		})

		err := render.HTML(rec, http.StatusCreated, node)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if rec.Code != http.StatusCreated {
			t.Errorf("expected status %d, got %d", http.StatusCreated, rec.Code)
		}

		if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Errorf("expected default Content-Type, got %q", got)
		}

		if got := rec.Body.String(); got != "<h1>Hello</h1>" {
			t.Errorf("expected body %q, got %q", "<h1>Hello</h1>", got)
		}
	})

	t.Run("preserves existing content type", func(t *testing.T) {
		rec := httptest.NewRecorder()
		rec.Header().Set("Content-Type", "application/xhtml+xml")

		err := render.OK(rec, render.NodeFunc(func(w io.Writer) error {
			_, err := io.WriteString(w, "<p>ok</p>")
			return err
		}))
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if got := rec.Header().Get("Content-Type"); got != "application/xhtml+xml" {
			t.Errorf("expected preserved Content-Type, got %q", got)
		}

		if rec.Code != http.StatusOK {
			t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
		}
	})

	t.Run("does not write partial output when node render fails", func(t *testing.T) {
		rec := httptest.NewRecorder()
		renderErr := errors.New("boom")

		node := render.NodeFunc(func(w io.Writer) error {
			_, _ = io.WriteString(w, "partial")
			return renderErr
		})

		err := render.HTML(rec, http.StatusOK, node)
		if !errors.Is(err, renderErr) {
			t.Fatalf("expected wrapped error %v, got %v", renderErr, err)
		}

		if rec.Body.Len() != 0 {
			t.Errorf("expected empty body on render error, got %q", rec.Body.String())
		}

		if got := rec.Header().Get("Content-Type"); got != "" {
			t.Errorf("expected no Content-Type header written on error, got %q", got)
		}
	})

	t.Run("returns error for nil node", func(t *testing.T) {
		rec := httptest.NewRecorder()

		err := render.HTML(rec, http.StatusOK, nil)
		if err == nil {
			t.Fatal("expected error for nil node, got nil")
		}

		if rec.Body.Len() != 0 {
			t.Errorf("expected empty body for nil node, got %q", rec.Body.String())
		}
	})
}
