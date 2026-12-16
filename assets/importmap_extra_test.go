package assets_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"go.leapkit.dev/core/assets"
)

func TestImportMapSkipsUnresolvedEntries(t *testing.T) {
	m := assets.NewManager(fstest.MapFS{
		"main.js": {Data: []byte("console.log('main');")},
		"importmap.json": {Data: []byte(`{
			"imports": {
				"present": "/assets/main.js",
				"missing": "/assets/missing.js"
			},
			"scopes": {
				"vendor/": {
					"present": "/assets/main.js",
					"missing": "/assets/missing.js"
				}
			}
		}`)},
	}, "/assets")

	out, err := m.ImportMap()
	if err != nil {
		t.Fatalf("ImportMap failed: %v", err)
	}

	got := string(out)
	if !strings.Contains(got, `/assets/missing.js`) {
		t.Errorf("expected unresolved import to be kept, got %s", got)
	}
	if !strings.Contains(got, `/assets/vendor/`) {
		t.Errorf("expected transformed scope key, got %s", got)
	}
	if !strings.Contains(got, `app-`) && !strings.Contains(got, `main-`) {
		t.Errorf("expected fingerprinted asset path in import map, got %s", got)
	}
}
