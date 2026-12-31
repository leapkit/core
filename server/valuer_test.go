package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"go.leapkit.dev/core/assets"
	"go.leapkit.dev/core/server"
)

func TestValuerAndAssetsContext(t *testing.T) {
	fsys := fstest.MapFS{
		"app.css": {Data: []byte("body { margin: 0; }")},
	}

	s := server.New(
		server.WithAssets(fsys, "/public"),
	)

	var (
		gotAssetPath string
		gotManager   *assets.Manager
		gotValues    map[string]any
	)

	s.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		gotManager = assets.FromCtx(r.Context())
		gotAssetPath = assets.Path(r.Context(), "app.css")

		vlr := server.Valuer(r.Context())
		vlr.Set("custom", "value")
		gotValues = vlr.Values()

		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)

	if gotManager == nil {
		t.Fatal("expected assets.Manager in request context")
	}

	if !strings.HasPrefix(gotAssetPath, "/public/app-") || !strings.HasSuffix(gotAssetPath, ".css") {
		t.Errorf("expected fingerprinted asset path, got %q", gotAssetPath)
	}

	if gotValues["custom"] != "value" {
		t.Errorf("expected custom value in valuer, got %v", gotValues["custom"])
	}

	if gotValues["assetPath"] == nil || gotValues["importMap"] == nil || gotValues["assetManager"] == nil {
		t.Errorf("expected asset helpers in valuer values, got %v", gotValues)
	}
}
