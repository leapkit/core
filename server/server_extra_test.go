package server_test

import (
	"context"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go.leapkit.dev/core/server"
)

func TestDefaultCatchAllRoot(t *testing.T) {
	s := server.New()

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for root catch-all, got %d", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("expected empty root body, got %q", rec.Body.String())
	}
}

func TestRouterAccessAndServeHTTP(t *testing.T) {
	t.Run("Router returns the router used for registration", func(t *testing.T) {
		s := server.New()
		s.Router().HandleFunc("GET /from-router", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("router route"))
		})

		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/from-router", nil))

		if rec.Code != http.StatusOK || rec.Body.String() != "router route" {
			t.Fatalf("unexpected response: %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("Router implements http.Handler", func(t *testing.T) {
		s := server.New()
		s.Router().HandleFunc("GET /direct", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("direct"))
		})

		handler, ok := s.Router().(http.Handler)
		if !ok {
			t.Fatal("expected router to implement http.Handler")
		}

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/direct", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "direct" {
			t.Fatalf("unexpected response: %d %q", rec.Code, rec.Body.String())
		}
	})
}

func TestFolder(t *testing.T) {
	fsys := fstest.MapFS{
		"hello.txt": {Data: []byte("hello from folder")},
	}

	s := server.New()
	s.Folder("/static", fsys)

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/hello.txt", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Body.String() != "hello from folder" {
		t.Errorf("unexpected body: %q", rec.Body.String())
	}
}

func TestWithAssets(t *testing.T) {
	t.Setenv("GO_ENV", "test")

	fsys := fstest.MapFS{
		"app.js":         {Data: []byte("console.log('assets');")},
		"importmap.json": {Data: []byte(`{"imports":{"application":"/assets/app.js"}}`)},
	}

	s := server.New(server.WithAssets(fsys, "/assets"))

	var (
		hasManager bool
		assetPath  string
		imported   string
	)
	s.HandleFunc("GET /info", func(w http.ResponseWriter, r *http.Request) {
		vlr := server.Valuer(r.Context())
		if vlr == nil {
			t.Error("expected valuer in context")
			return
		}

		hasManager = vlr.Value("assetManager") != nil

		pathFn, ok := vlr.Value("assetPath").(func(string) (string, error))
		if !ok {
			t.Errorf("expected assetPath function, got %T", vlr.Value("assetPath"))
		} else if p, err := pathFn("app.js"); err == nil {
			assetPath = p
		} else {
			t.Errorf("assetPath failed: %v", err)
		}

		importFn, ok := vlr.Value("importMap").(func() (template.HTML, error))
		if !ok {
			t.Errorf("expected importMap function, got %T", vlr.Value("importMap"))
		} else if m, err := importFn(); err == nil {
			imported = string(m)
		} else {
			t.Errorf("importMap failed: %v", err)
		}
		_, _ = w.Write([]byte("ok"))
	})

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/info", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if !hasManager {
		t.Error("expected assetManager to be set")
	}
	if !strings.HasPrefix(assetPath, "/assets/app-") || !strings.HasSuffix(assetPath, ".js") {
		t.Errorf("unexpected asset path: %q", assetPath)
	}
	if !strings.Contains(imported, "<script type=\"importmap\">") || !strings.Contains(imported, assetPath) {
		t.Errorf("unexpected import map: %q", imported)
	}

	assetRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(assetRec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if assetRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for asset, got %d", assetRec.Code)
	}
	if assetRec.Body.String() != "console.log('assets');" {
		t.Errorf("unexpected asset body: %q", assetRec.Body.String())
	}
}

func TestWithErrorMessageIsPerServer(t *testing.T) {
	custom := server.New(
		server.WithErrorMessage(http.StatusNotFound, "custom not found"),
	)
	standard := server.New()

	rec := httptest.NewRecorder()
	custom.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 from custom server, got %d", rec.Code)
	}
	if rec.Body.String() != "custom not found" {
		t.Errorf("unexpected custom server body: %q", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	standard.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 from standard server, got %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Something went wrong") {
		t.Errorf("expected default error page, got %q", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "custom not found") {
		t.Errorf("custom error message leaked into another server: %q", rec.Body.String())
	}
}

func TestValuer(t *testing.T) {
	if got := server.Valuer(context.Background()); got != nil {
		t.Fatalf("expected nil valuer outside request, got %v", got)
	}

	s := server.New()
	var (
		currentURL string
		requestVal any
		missing    any
		values     map[string]any
	)
	s.HandleFunc("GET /info", func(w http.ResponseWriter, r *http.Request) {
		vlr := server.Valuer(r.Context())
		if vlr == nil {
			t.Fatal("expected valuer in request context")
		}

		currentURL, _ = vlr.Value("currentURL").(string)
		requestVal = vlr.Value("request")
		missing = vlr.Value("unknown")
		if withValues, ok := vlr.(interface{ Values() map[string]any }); ok {
			values = withValues.Values()
		}

		_, _ = w.Write([]byte("ok"))
	})

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/info?x=1", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if currentURL != "/info?x=1" {
		t.Errorf("expected currentURL /info?x=1, got %q", currentURL)
	}
	if req, ok := requestVal.(*http.Request); !ok || req.URL.Path != "/info" {
		t.Errorf("expected request value for /info, got %#v", requestVal)
	}
	if missing != nil {
		t.Errorf("expected nil for missing valuer key, got %v", missing)
	}
	if values == nil || values["request"] == nil || values["currentURL"] != "/info?x=1" {
		t.Errorf("unexpected valuer values: %#v", values)
	}
}

func TestServeNilContext(t *testing.T) {
	s := server.New()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- s.Serve(nil, ln)
	}()

	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-serveErr:
		if err == nil {
			t.Fatal("expected error serving on closed listener")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Serve to return after listener close")
	}
}

func TestServeDefaultShutdownTimeout(t *testing.T) {
	s := server.New()
	s.HandleFunc("GET /ok", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- s.Serve(ctx, ln)
	}()

	resp, err := http.Get("http://" + ln.Addr().String() + "/ok")
	if err != nil {
		cancel()
		t.Fatalf("GET /ok failed: %v", err)
	}
	_, _ = io.ReadAll(resp.Body)
	resp.Body.Close()

	cancel()

	select {
	case err := <-serveErr:
		if err != nil {
			t.Fatalf("expected clean shutdown, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for server shutdown")
	}
}

func TestServeShutdownTimeoutExceeded(t *testing.T) {
	s := server.New(server.WithShutdownTimeout(30 * time.Millisecond))

	started := make(chan struct{})
	release := make(chan struct{})
	s.HandleFunc("GET /slow", func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		_, _ = w.Write([]byte("done"))
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- s.Serve(ctx, ln)
	}()

	requestDone := make(chan struct{})
	go func() {
		defer close(requestDone)
		resp, err := http.Get("http://" + ln.Addr().String() + "/slow")
		if err == nil {
			_, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
		}
	}()

	<-started
	cancel()

	select {
	case err := <-serveErr:
		if err == nil {
			t.Fatal("expected shutdown timeout error")
		}
		if !strings.Contains(err.Error(), "context deadline exceeded") {
			t.Errorf("unexpected shutdown error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Serve to return")
	}

	close(release)
	select {
	case <-requestDone:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for slow request to finish")
	}
}

func TestListenAndServeWithCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	s := server.New(
		server.WithHost("127.0.0.1"),
		server.WithPort("0"),
	)

	if err := s.ListenAndServe(ctx); err != nil {
		t.Fatalf("expected clean shutdown on cancelled context, got %v", err)
	}
}
