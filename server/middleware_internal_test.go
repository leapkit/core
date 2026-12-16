package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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

func TestLoggerProductionJSONOutput(t *testing.T) {
	t.Setenv("GO_ENV", "production")

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	originalStdout := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = originalStdout }()

	h := logger(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/prod", nil))
	os.Stdout = originalStdout

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	out, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(out), `"status":201`) || !strings.Contains(string(out), `"url":"/prod"`) {
		t.Fatalf("expected JSON log entry, got %q", string(out))
	}
}
