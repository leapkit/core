package assets

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAcceptsGzip(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   bool
	}{
		{"empty", "", false},
		{"non gzip only", "br", false},
		{"gzip after other encodings", "br, gzip", true},
		{"case insensitive", "GZIP", true},
		{"zero quality", "gzip;q=0", false},
		{"zero float quality", "gzip;q=0.000", false},
		{"non zero quality", "gzip;q=0.5", true},
		{"zero quality after others", "deflate, gzip;q=0", false},
		{"invalid quality is treated as accepted", "gzip;q=abc", true},
		{"non quality param is ignored", "gzip;level=1", true},
		{"empty entries ignored", ", , gzip", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				req.Header.Set("Accept-Encoding", tt.header)
			}

			if got := acceptsGzip(req); got != tt.want {
				t.Errorf("acceptsGzip(%q) = %v, want %v", tt.header, got, tt.want)
			}
		})
	}
}

func TestHasZeroQuality(t *testing.T) {
	tests := []struct {
		params string
		want   bool
	}{
		{"", false},
		{"q=0", true},
		{"q=0.0", true},
		{" Q = 0 ", true},
		{"q=1", false},
		{"level=0", false},
		{"garbage", false},
		{"q=abc", false},
	}

	for _, tt := range tests {
		if got := hasZeroQuality(tt.params); got != tt.want {
			t.Errorf("hasZeroQuality(%q) = %v, want %v", tt.params, got, tt.want)
		}
	}
}

func TestAddVaryHeader(t *testing.T) {
	t.Run("adds when missing", func(t *testing.T) {
		h := make(http.Header)
		addVaryHeader(h, "Accept-Encoding")

		if got := h.Values("Vary"); len(got) != 1 || got[0] != "Accept-Encoding" {
			t.Errorf("unexpected Vary values: %v", got)
		}
	})

	t.Run("does not duplicate case-insensitive match", func(t *testing.T) {
		h := make(http.Header)
		h.Set("Vary", "Origin, accept-encoding")
		addVaryHeader(h, "Accept-Encoding")

		if got := h.Values("Vary"); len(got) != 1 || got[0] != "Origin, accept-encoding" {
			t.Errorf("unexpected Vary values: %v", got)
		}
	})

	t.Run("appends when existing values differ", func(t *testing.T) {
		h := make(http.Header)
		h.Set("Vary", "Origin")
		addVaryHeader(h, "Accept-Encoding")

		if got := h.Values("Vary"); len(got) != 2 || got[0] != "Origin" || got[1] != "Accept-Encoding" {
			t.Errorf("unexpected Vary values: %v", got)
		}
	})
}

func TestAssetResponseWriter(t *testing.T) {
	t.Run("implicit Write sets content type and status", func(t *testing.T) {
		rec := httptest.NewRecorder()
		a := &assetResponseWriter{w: rec}

		if _, err := a.Write([]byte("<html>hello</html>")); err != nil {
			t.Fatal(err)
		}

		if rec.Code != http.StatusOK {
			t.Errorf("expected 200, got %d", rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Errorf("unexpected content type: %q", got)
		}
		if rec.Body.String() != "<html>hello</html>" {
			t.Errorf("unexpected body: %q", rec.Body.String())
		}
	})

	t.Run("ignores duplicate WriteHeader calls", func(t *testing.T) {
		rec := httptest.NewRecorder()
		a := &assetResponseWriter{
			w:            rec,
			cacheControl: "public, max-age=60",
		}

		a.WriteHeader(http.StatusCreated)
		a.WriteHeader(http.StatusInternalServerError)

		if rec.Code != http.StatusCreated {
			t.Errorf("expected first status 201, got %d", rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=60" {
			t.Errorf("unexpected Cache-Control: %q", got)
		}
	})

	t.Run("does not add cache header to error statuses", func(t *testing.T) {
		rec := httptest.NewRecorder()
		a := &assetResponseWriter{
			w:            rec,
			cacheControl: "public, max-age=60",
			compressible: true,
		}

		a.WriteHeader(http.StatusNotFound)

		if got := rec.Header().Get("Cache-Control"); got != "" {
			t.Errorf("expected no Cache-Control on 404, got %q", got)
		}
		if got := rec.Header().Get("Vary"); got != "" {
			t.Errorf("expected no Vary on 404, got %q", got)
		}
	})

	t.Run("preserves existing Cache-Control", func(t *testing.T) {
		rec := httptest.NewRecorder()
		rec.Header().Set("Cache-Control", "private")
		a := &assetResponseWriter{
			w:            rec,
			cacheControl: "public, max-age=60",
		}

		a.WriteHeader(http.StatusOK)

		if got := rec.Header().Get("Cache-Control"); got != "private" {
			t.Errorf("expected existing Cache-Control preserved, got %q", got)
		}
	})

	t.Run("does not override existing Content-Encoding", func(t *testing.T) {
		rec := httptest.NewRecorder()
		rec.Header().Set("Content-Encoding", "br")
		a := &assetResponseWriter{
			w:            rec,
			cacheControl: "public, max-age=60",
			compressible: true,
			canGzip:      true,
		}

		if _, err := a.Write([]byte("already encoded")); err != nil {
			t.Fatal(err)
		}

		if got := rec.Header().Get("Content-Encoding"); got != "br" {
			t.Errorf("expected br encoding preserved, got %q", got)
		}
		if rec.Body.String() != "already encoded" {
			t.Errorf("unexpected body: %q", rec.Body.String())
		}
	})

	t.Run("not modified compressible response varies but is not gzipped", func(t *testing.T) {
		rec := httptest.NewRecorder()
		a := &assetResponseWriter{
			w:            rec,
			compressible: true,
			canGzip:      true,
		}

		a.WriteHeader(http.StatusNotModified)

		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Errorf("expected no gzip on 304, got %q", got)
		}
		if got := rec.Header().Get("Vary"); got != "Accept-Encoding" {
			t.Errorf("expected Vary Accept-Encoding on 304, got %q", got)
		}
	})

	t.Run("close on gzipped response without body writes empty gzip stream", func(t *testing.T) {
		rec := httptest.NewRecorder()
		a := &assetResponseWriter{
			w:            rec,
			compressible: true,
			canGzip:      true,
		}

		a.WriteHeader(http.StatusOK)
		a.close()

		if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
			t.Errorf("expected gzip encoding, got %q", got)
		}

		zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Fatalf("expected a valid gzip stream: %v", err)
		}
		defer zr.Close()

		body, err := io.ReadAll(zr)
		if err != nil {
			t.Fatalf("failed reading gzip stream: %v", err)
		}
		if len(body) != 0 {
			t.Errorf("expected empty response body, got %q", body)
		}
	})

	t.Run("Unwrap returns underlying writer", func(t *testing.T) {
		rec := httptest.NewRecorder()
		a := &assetResponseWriter{w: rec}

		if got := a.Unwrap(); got != rec {
			t.Errorf("expected underlying recorder, got %v", got)
		}
	})
}
