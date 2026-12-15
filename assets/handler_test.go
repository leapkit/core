package assets_test

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"go.leapkit.dev/core/assets"
)

func TestConcurrentAccess(t *testing.T) {
	t.Run("concurrent PathFor, Open, ReadFile, ImportMap, and Handler in development", func(t *testing.T) {
		t.Setenv("GO_ENV", "development")

		m := assets.NewManager(fstest.MapFS{
			"main.js":        {Data: []byte("console.log('main');")},
			"app.css":        {Data: []byte("body { color: black; }")},
			"importmap.json": {Data: []byte(`{"imports":{"application":"/assets/main.js"}}`)},
		}, "/assets")

		mainPath, err := m.PathFor("main.js")
		if err != nil {
			t.Fatalf("PathFor failed: %v", err)
		}
		hashedName := strings.TrimPrefix(mainPath, "/assets/")
		handler := m.Handler()

		const goroutines = 16
		const iterations = 50

		var wg sync.WaitGroup
		wg.Add(goroutines)
		for i := range goroutines {
			go func(id int) {
				defer wg.Done()
				for j := range iterations {
					switch (id + j) % 5 {
					case 0:
						_, _ = m.PathFor("main.js")
					case 1:
						_, _ = m.PathFor("app.css")
					case 2:
						if f, err := m.Open(hashedName); err == nil {
							_ = f.Close()
						}
					case 3:
						_, _ = m.ImportMap()
					case 4:
						req := httptest.NewRequest(http.MethodGet, mainPath, nil)
						req.Header.Set("Accept-Encoding", "gzip")
						rec := httptest.NewRecorder()
						handler.ServeHTTP(rec, req)
					}
				}
			}(i)
		}
		wg.Wait()
	})
}

func TestOpenHashedWithPrefix(t *testing.T) {
	m := assets.NewManager(fstest.MapFS{
		"main.js": {Data: []byte("console.log('prefixed');")},
	}, "/assets")

	hashedPath, err := m.PathFor("main.js")
	if err != nil {
		t.Fatalf("PathFor failed: %v", err)
	}

	data, err := m.ReadFile(hashedPath)
	if err != nil {
		t.Fatalf("ReadFile(%q) failed: %v", hashedPath, err)
	}
	if string(data) != "console.log('prefixed');" {
		t.Errorf("unexpected content: %q", string(data))
	}
}

func TestHandler(t *testing.T) {
	jsBody := strings.Repeat("console.log('hello leapkit');\n", 50)
	pngBody := []byte("\x89PNG\r\n\x1a\nfake-png-bytes")
	modTime := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)

	newTestManager := func(servingPath string) (*httptest.ResponseRecorder, http.Handler, string, string) {
		m := assets.NewManager(fstest.MapFS{
			"app.js":    {Data: []byte(jsBody), ModTime: modTime},
			"style.css": {Data: []byte("body { margin: 0; }"), ModTime: modTime},
			"empty.js":  {Data: []byte{}, ModTime: modTime},
			"logo.png":  {Data: pngBody, ModTime: modTime},
			"secret.go": {Data: []byte("package secret"), ModTime: modTime},
		}, servingPath)

		jsPath, err := m.PathFor("app.js")
		if err != nil {
			t.Fatalf("PathFor(app.js) failed: %v", err)
		}
		pngPath, err := m.PathFor("logo.png")
		if err != nil {
			t.Fatalf("PathFor(logo.png) failed: %v", err)
		}

		return httptest.NewRecorder(), m.Handler(), jsPath, pngPath
	}

	t.Run("serves fingerprinted JS with gzip and immutable cache in production", func(t *testing.T) {
		t.Setenv("GO_ENV", "production")
		rec, h, jsPath, _ := newTestManager("/assets")

		req := httptest.NewRequest(http.MethodGet, jsPath, nil)
		req.Header.Set("Accept-Encoding", "gzip, deflate, br")
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
			t.Errorf("expected Content-Encoding gzip, got %q", got)
		}
		if got := rec.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
			t.Errorf("expected Vary to contain Accept-Encoding, got %q", got)
		}
		if got := rec.Header().Get("Content-Length"); got != "" {
			t.Errorf("expected Content-Length to be stripped, got %q", got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
			t.Errorf("expected immutable Cache-Control, got %q", got)
		}

		gr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatalf("failed to create gzip reader: %v", err)
		}
		defer gr.Close()

		decoded, err := io.ReadAll(gr)
		if err != nil {
			t.Fatalf("failed to read gzip body: %v", err)
		}
		if string(decoded) != jsBody {
			t.Errorf("decoded body mismatch: got %d bytes, want %d bytes", len(decoded), len(jsBody))
		}
	})

	t.Run("serves uncompressed when client does not accept gzip", func(t *testing.T) {
		t.Setenv("GO_ENV", "production")
		rec, h, jsPath, _ := newTestManager("/assets")

		req := httptest.NewRequest(http.MethodGet, jsPath, nil)
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Errorf("expected no Content-Encoding, got %q", got)
		}
		if got := rec.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
			t.Errorf("expected Vary to contain Accept-Encoding, got %q", got)
		}
		if rec.Body.String() != jsBody {
			t.Errorf("body mismatch")
		}
	})

	t.Run("respects gzip;q=0", func(t *testing.T) {
		t.Setenv("GO_ENV", "production")
		rec, h, jsPath, _ := newTestManager("/assets")

		req := httptest.NewRequest(http.MethodGet, jsPath, nil)
		req.Header.Set("Accept-Encoding", "gzip;q=0, br")
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Errorf("expected no Content-Encoding for q=0, got %q", got)
		}
		if rec.Body.String() != jsBody {
			t.Errorf("body mismatch")
		}
	})

	t.Run("does not gzip binary formats like PNG", func(t *testing.T) {
		t.Setenv("GO_ENV", "production")
		rec, h, _, pngPath := newTestManager("/assets")

		req := httptest.NewRequest(http.MethodGet, pngPath, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Errorf("expected no Content-Encoding for PNG, got %q", got)
		}
		if got := rec.Header().Get("Vary"); got != "" {
			t.Errorf("expected no Vary for PNG, got %q", got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
			t.Errorf("expected immutable Cache-Control for PNG, got %q", got)
		}
		if string(rec.Body.Bytes()) != string(pngBody) {
			t.Errorf("PNG body mismatch")
		}
	})

	t.Run("handles empty compressible file with gzip", func(t *testing.T) {
		t.Setenv("GO_ENV", "production")
		rec, h, _, _ := newTestManager("/assets")

		req := httptest.NewRequest(http.MethodGet, "/assets/empty.js", nil)
		req.Header.Set("Accept-Encoding", "gzip")
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
			t.Errorf("expected Content-Encoding gzip, got %q", got)
		}
		gr, err := gzip.NewReader(rec.Body)
		if err != nil {
			t.Fatalf("expected valid empty gzip stream: %v", err)
		}
		defer gr.Close()
		decoded, err := io.ReadAll(gr)
		if err != nil {
			t.Fatalf("failed reading empty gzip stream: %v", err)
		}
		if len(decoded) != 0 {
			t.Errorf("expected empty body, got %q", string(decoded))
		}
	})

	t.Run("does not write gzip body on HEAD requests", func(t *testing.T) {
		t.Setenv("GO_ENV", "production")
		rec, h, jsPath, _ := newTestManager("/assets")

		req := httptest.NewRequest(http.MethodHead, jsPath, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Errorf("expected no Content-Encoding on HEAD, got %q", got)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("expected empty body on HEAD, got %d bytes", rec.Body.Len())
		}
	})

	t.Run("does not gzip Range requests", func(t *testing.T) {
		t.Setenv("GO_ENV", "production")
		rec, h, jsPath, _ := newTestManager("/assets")

		req := httptest.NewRequest(http.MethodGet, jsPath, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		req.Header.Set("Range", "bytes=0-10")
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusPartialContent {
			t.Fatalf("expected 206, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Errorf("expected no Content-Encoding on Range request, got %q", got)
		}
		if rec.Body.String() != jsBody[:11] {
			t.Errorf("expected %q, got %q", jsBody[:11], rec.Body.String())
		}
	})

	t.Run("does not set immutable cache or gzip on 404 or .go files", func(t *testing.T) {
		t.Setenv("GO_ENV", "production")

		for _, target := range []string{"/assets/missing.js", "/assets/secret.go"} {
			rec, h, _, _ := newTestManager("/assets")
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.Header.Set("Accept-Encoding", "gzip")
			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Errorf("%s: expected 404, got %d", target, rec.Code)
			}
			if got := rec.Header().Get("Cache-Control"); got != "" {
				t.Errorf("%s: expected no Cache-Control on 404, got %q", target, got)
			}
			if got := rec.Header().Get("Content-Encoding"); got != "" {
				t.Errorf("%s: expected no Content-Encoding on 404, got %q", target, got)
			}
		}
	})

	t.Run("does not set Cache-Control in development", func(t *testing.T) {
		t.Setenv("GO_ENV", "development")
		rec, h, jsPath, _ := newTestManager("/assets")

		req := httptest.NewRequest(http.MethodGet, jsPath, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "" {
			t.Errorf("expected no Cache-Control in development, got %q", got)
		}
	})

	t.Run("supports WithGzip(false) and WithCacheControl", func(t *testing.T) {
		t.Setenv("GO_ENV", "production")
		m := assets.NewManager(fstest.MapFS{
			"app.js": {Data: []byte(jsBody)},
		}, "/assets")
		jsPath, err := m.PathFor("app.js")
		if err != nil {
			t.Fatalf("PathFor failed: %v", err)
		}

		h := m.Handler(
			assets.WithGzip(false),
			assets.WithCacheControl("public, max-age=60"),
		)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, jsPath, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Errorf("expected no Content-Encoding when gzip disabled, got %q", got)
		}
		if got := rec.Header().Get("Vary"); got != "" {
			t.Errorf("expected no Vary when gzip disabled, got %q", got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=60" {
			t.Errorf("expected custom Cache-Control, got %q", got)
		}
	})

	t.Run("WithCacheControl empty string disables caching in production", func(t *testing.T) {
		t.Setenv("GO_ENV", "production")
		m := assets.NewManager(fstest.MapFS{
			"app.js": {Data: []byte(jsBody)},
		}, "/assets")

		h := m.Handler(assets.WithCacheControl(""))
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/assets/app.js", nil)
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "" {
			t.Errorf("expected empty Cache-Control, got %q", got)
		}
	})

	t.Run("works with root serving path", func(t *testing.T) {
		t.Setenv("GO_ENV", "production")
		rec, h, jsPath, _ := newTestManager("/")

		req := httptest.NewRequest(http.MethodGet, jsPath, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 for root serving path %q, got %d", jsPath, rec.Code)
		}
		if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
			t.Errorf("expected Content-Encoding gzip, got %q", got)
		}
	})
}
