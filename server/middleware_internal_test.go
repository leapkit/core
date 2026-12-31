package server

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoggerWrapsPlainResponseWriter(t *testing.T) {
	called := false
	h := logger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/plain", nil))

	if !called {
		t.Fatal("expected handler to be called")
	}
	if rec.Code != http.StatusNoContent {
		t.Errorf("expected 204, got %d", rec.Code)
	}
}

func TestLoggerUsesSlogDefaultInProduction(t *testing.T) {
	t.Setenv("GO_ENV", "production")

	var buf bytes.Buffer
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })

	// Wrap handler before changing slog.Default to ensure it resolves dynamically.
	h := logger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/prod", nil))

	out := buf.String()
	if !strings.Contains(out, `"status":201`) || !strings.Contains(out, `"url":"/prod"`) {
		t.Fatalf("expected JSON log entry from slog.Default, got %q", out)
	}
}

func TestWithLogger(t *testing.T) {
	t.Setenv("GO_ENV", "production")

	var buf bytes.Buffer
	custom := slog.New(slog.NewJSONHandler(&buf, nil))

	s := New(WithLogger(custom))
	s.HandleFunc("GET /ok", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	s.HandleFunc("GET /err", func(w http.ResponseWriter, r *http.Request) {
		Error(w, errors.New("boom"), http.StatusBadRequest)
	})
	s.HandleFunc("GET /panic", func(w http.ResponseWriter, r *http.Request) {
		panic("kaboom")
	})

	h := s.Handler()

	t.Run("request logger", func(t *testing.T) {
		buf.Reset()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ok", nil))

		out := buf.String()
		if !strings.Contains(out, `"url":"/ok"`) || !strings.Contains(out, `"status":200`) {
			t.Fatalf("expected request log in custom logger, got %q", out)
		}
	})

	t.Run("server.Error", func(t *testing.T) {
		buf.Reset()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/err", nil))

		out := buf.String()
		if !strings.Contains(out, `"msg":"boom"`) || !strings.Contains(out, `"status":400`) {
			t.Fatalf("expected error log in custom logger, got %q", out)
		}
	})

	t.Run("recoverer", func(t *testing.T) {
		buf.Reset()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", nil))

		out := buf.String()
		if !strings.Contains(out, `"msg":"panic"`) || !strings.Contains(out, `"error":"kaboom"`) {
			t.Fatalf("expected panic log in custom logger, got %q", out)
		}
	})
}
