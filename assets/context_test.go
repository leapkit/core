package assets_test

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"go.leapkit.dev/core/assets"
)

func TestContextHelpers(t *testing.T) {
	fsys := fstest.MapFS{
		"application.css": {Data: []byte("body { color: red; }")},
		"application.js":  {Data: []byte("console.log('hi');")},
		"importmap.json":  {Data: []byte(`{"imports":{"application":"application.js"}}`)},
	}

	mgr := assets.NewManager(fsys, "/public")

	t.Run("with manager in context", func(t *testing.T) {
		ctx := assets.WithContext(context.Background(), mgr)

		if got := assets.FromCtx(ctx); got != mgr {
			t.Fatalf("expected manager from context, got %v", got)
		}

		p := assets.Path(ctx, "application.css")
		if !strings.HasPrefix(p, "/public/application-") || !strings.HasSuffix(p, ".css") {
			t.Errorf("expected fingerprinted path, got %q", p)
		}

		pf, err := assets.PathFor(ctx, "application.css")
		if err != nil {
			t.Fatalf("unexpected error from PathFor: %v", err)
		}
		if pf != p {
			t.Errorf("expected PathFor %q to match Path %q", pf, p)
		}

		im, err := assets.ImportMap(ctx)
		if err != nil {
			t.Fatalf("unexpected error from ImportMap: %v", err)
		}
		if !strings.Contains(string(im), `<script type="importmap">`) {
			t.Errorf("expected importmap script tag, got %q", im)
		}
	})

	t.Run("without manager in context", func(t *testing.T) {
		ctx := context.Background()

		if got := assets.FromCtx(ctx); got != nil {
			t.Errorf("expected nil manager, got %v", got)
		}

		if got := assets.FromCtx(nil); got != nil {
			t.Errorf("expected nil manager for nil ctx, got %v", got)
		}

		if got := assets.Path(ctx, "application.css"); got != "application.css" {
			t.Errorf("expected fallback name, got %q", got)
		}

		pf, err := assets.PathFor(ctx, "application.css")
		if err != nil || pf != "application.css" {
			t.Errorf("expected fallback name with nil error, got (%q, %v)", pf, err)
		}

		im, err := assets.ImportMap(ctx)
		if err != nil || im != "" {
			t.Errorf("expected empty importmap with nil error, got (%q, %v)", im, err)
		}
	})
}
