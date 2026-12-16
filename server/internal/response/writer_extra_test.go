package response_test

import (
	"bufio"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.leapkit.dev/core/server/internal/response"
)

type plainResponseWriter struct {
	header http.Header
	code   int
	body   strings.Builder
}

func (w *plainResponseWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *plainResponseWriter) WriteHeader(code int) { w.code = code }
func (w *plainResponseWriter) Write(b []byte) (int, error) {
	return w.body.Write(b)
}

type hijackableResponseWriter struct {
	*httptest.ResponseRecorder
	hijacked bool
}

func (w *hijackableResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.hijacked = true
	return nil, nil, nil
}

func TestWriterDelegation(t *testing.T) {
	t.Run("Unwrap returns the underlying writer", func(t *testing.T) {
		underlying := httptest.NewRecorder()
		w := &response.Writer{ResponseWriter: underlying}

		if got := w.Unwrap(); got != underlying {
			t.Errorf("expected underlying writer, got %v", got)
		}
	})

	t.Run("WriteHeader records status and delegates", func(t *testing.T) {
		underlying := httptest.NewRecorder()
		w := &response.Writer{ResponseWriter: underlying}

		w.WriteHeader(http.StatusCreated)

		if w.Status != http.StatusCreated {
			t.Errorf("expected Status 201, got %d", w.Status)
		}
		if underlying.Code != http.StatusCreated {
			t.Errorf("expected underlying code 201, got %d", underlying.Code)
		}
	})

	t.Run("Flush is a no-op when underlying writer cannot flush", func(t *testing.T) {
		underlying := &plainResponseWriter{}
		w := &response.Writer{ResponseWriter: underlying}

		w.Flush()
	})

	t.Run("Flush delegates to flusher", func(t *testing.T) {
		underlying := httptest.NewRecorder()
		w := &response.Writer{ResponseWriter: underlying}

		w.Flush()

		if !underlying.Flushed {
			t.Error("expected underlying writer to be flushed")
		}
	})

	t.Run("Hijack returns error when underlying writer cannot hijack", func(t *testing.T) {
		w := &response.Writer{ResponseWriter: httptest.NewRecorder()}

		_, _, err := w.Hijack()
		if err == nil || !strings.Contains(err.Error(), "Hijack not supported") {
			t.Fatalf("expected hijack unsupported error, got %v", err)
		}
	})

	t.Run("Hijack delegates to hijacker", func(t *testing.T) {
		underlying := &hijackableResponseWriter{ResponseRecorder: httptest.NewRecorder()}
		w := &response.Writer{ResponseWriter: underlying}

		if _, _, err := w.Hijack(); err != nil {
			t.Fatalf("unexpected hijack error: %v", err)
		}
		if !underlying.hijacked {
			t.Error("expected underlying hijacker to be called")
		}
	})
}
