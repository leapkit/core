package server_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.leapkit.dev/core/server"
)

func TestWithErrorHandler(t *testing.T) {
	t.Run("invokes custom error handler with request, status, and error", func(t *testing.T) {
		var gotMethod, gotPath, gotHX string
		var gotStatus int
		var gotErr error

		s := server.New(
			server.WithSession("secret", "test_session"),
			server.WithErrorHandler(func(w http.ResponseWriter, r *http.Request, status int, err error) {
				gotMethod = r.Method
				gotPath = r.URL.Path
				gotHX = r.Header.Get("HX-Request")
				gotStatus = status
				gotErr = err

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(`{"error":"handled"}`))
			}),
		)

		s.HandleFunc("POST /boom", func(w http.ResponseWriter, r *http.Request) {
			server.Errorf(w, http.StatusUnprocessableEntity, "bad field: %s", "email")
		})

		req := httptest.NewRequest(http.MethodPost, "/boom", nil)
		req.Header.Set("HX-Request", "true")
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d", rec.Code)
		}
		if rec.Body.String() != `{"error":"handled"}` {
			t.Errorf("unexpected body: %q", rec.Body.String())
		}
		if gotMethod != http.MethodPost || gotPath != "/boom" || gotHX != "true" {
			t.Errorf("unexpected request metadata: method=%q path=%q hx=%q", gotMethod, gotPath, gotHX)
		}
		if gotStatus != http.StatusUnprocessableEntity {
			t.Errorf("expected status 422, got %d", gotStatus)
		}
		if gotErr == nil || gotErr.Error() != "bad field: email" {
			t.Errorf("unexpected error: %v", gotErr)
		}
	})

	t.Run("handles 404 catch-all and nil error safely", func(t *testing.T) {
		var called int
		s := server.New(
			server.WithErrorHandler(func(w http.ResponseWriter, r *http.Request, status int, err error) {
				called++
				w.WriteHeader(status)
				_, _ = w.Write([]byte(err.Error()))
			}),
		)
		s.HandleFunc("GET /nilerr", func(w http.ResponseWriter, r *http.Request) {
			server.Error(w, nil, http.StatusInternalServerError)
		})

		// Catch-all 404
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
		if rec.Code != http.StatusNotFound || called != 1 {
			t.Fatalf("expected 404 handled once, got code=%d called=%d", rec.Code, called)
		}

		// Nil error
		rec = httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nilerr", nil))
		if rec.Code != http.StatusInternalServerError || rec.Body.String() != "Internal Server Error" {
			t.Fatalf("expected 500 Internal Server Error, got %d %q", rec.Code, rec.Body.String())
		}
	})
}

func TestHTTPServerTimeouts(t *testing.T) {
	t.Run("sets safe default timeouts", func(t *testing.T) {
		s := server.New()
		srv := s.HTTPServer()

		if srv.ReadHeaderTimeout != 10*time.Second {
			t.Errorf("expected ReadHeaderTimeout 10s, got %v", srv.ReadHeaderTimeout)
		}
		if srv.ReadTimeout != 30*time.Second {
			t.Errorf("expected ReadTimeout 30s, got %v", srv.ReadTimeout)
		}
		if srv.WriteTimeout != 30*time.Second {
			t.Errorf("expected WriteTimeout 30s, got %v", srv.WriteTimeout)
		}
		if srv.IdleTimeout != 120*time.Second {
			t.Errorf("expected IdleTimeout 120s, got %v", srv.IdleTimeout)
		}
	})

	t.Run("WithTimeouts overrides defaults including zero", func(t *testing.T) {
		s := server.New(
			server.WithTimeouts(5*time.Second, 0, 60*time.Second),
		)
		srv := s.HTTPServer()

		if srv.ReadTimeout != 5*time.Second {
			t.Errorf("expected ReadTimeout 5s, got %v", srv.ReadTimeout)
		}
		if srv.WriteTimeout != 0 {
			t.Errorf("expected WriteTimeout 0, got %v", srv.WriteTimeout)
		}
		if srv.IdleTimeout != 60*time.Second {
			t.Errorf("expected IdleTimeout 60s, got %v", srv.IdleTimeout)
		}
	})
}

func TestServeGracefulShutdown(t *testing.T) {
	s := server.New(
		server.WithShutdownTimeout(2 * time.Second),
	)

	inFlightStarted := make(chan struct{})
	releaseInFlight := make(chan struct{})

	s.HandleFunc("GET /ok", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("hello"))
	})
	s.HandleFunc("GET /slow", func(w http.ResponseWriter, r *http.Request) {
		close(inFlightStarted)
		<-releaseInFlight
		_, _ = w.Write([]byte("drained"))
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- s.Serve(ctx, ln)
	}()

	baseURL := "http://" + ln.Addr().String()

	// Normal request succeeds
	resp, err := http.Get(baseURL + "/ok")
	if err != nil {
		t.Fatalf("GET /ok failed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "hello" {
		t.Fatalf("unexpected /ok response: %d %q", resp.StatusCode, string(body))
	}

	// Start an in-flight request, cancel ctx, then release it to verify graceful drain
	slowResult := make(chan string, 1)
	go func() {
		r, err := http.Get(baseURL + "/slow")
		if err != nil {
			slowResult <- "err:" + err.Error()
			return
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		slowResult <- string(b)
	}()

	<-inFlightStarted
	cancel()
	close(releaseInFlight)

	if got := <-slowResult; got != "drained" {
		t.Errorf("expected in-flight request to drain cleanly, got %q", got)
	}

	if err := <-serveErr; err != nil {
		t.Errorf("expected nil error on graceful shutdown, got %v", err)
	}
}

func TestListenAndServeInvalidAddr(t *testing.T) {
	s := server.New(
		server.WithHost("127.0.0.1"),
		server.WithPort("999999"),
	)

	err := s.ListenAndServe(context.Background())
	if err == nil || errors.Is(err, http.ErrServerClosed) {
		t.Fatalf("expected listen error for invalid port, got %v", err)
	}
}
