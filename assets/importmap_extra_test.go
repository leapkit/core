package assets_test

import (
	"encoding/json"
	"io"
	"os"
	"regexp"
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

	originalStdout := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	defer func() { os.Stdout = originalStdout }()

	out, importErr := m.ImportMap()
	os.Stdout = originalStdout

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	logged, readErr := io.ReadAll(reader)
	if importErr != nil {
		t.Fatalf("ImportMap failed: %v", importErr)
	}
	if readErr != nil {
		t.Fatalf("failed reading ImportMap logs: %v", readErr)
	}

	got := string(out)
	if !strings.Contains(string(logged), `/assets/missing.js`) {
		t.Errorf("expected unresolved path to be logged, got %q", logged)
	}

	jsonBody := strings.TrimPrefix(got, `<script type="importmap">`+"\n")
	jsonBody = strings.TrimSuffix(jsonBody, "</script>")

	var parsed struct {
		Imports map[string]string            `json:"imports"`
		Scopes  map[string]map[string]string `json:"scopes"`
	}
	if err := json.Unmarshal([]byte(jsonBody), &parsed); err != nil {
		t.Fatalf("import map is not valid JSON: %v\n%s", err, got)
	}

	// Unresolved imports are kept as-is, while unresolved scope entries are
	// omitted from the transformed scopes map.
	if got := parsed.Imports["missing"]; got != "/assets/missing.js" {
		t.Errorf("expected unresolved import to be kept, got %q", got)
	}
	if _, exists := parsed.Scopes["/assets/vendor/"]["missing"]; exists {
		t.Error("expected unresolved scope entry to be omitted")
	}

	fingerprint := regexp.MustCompile(`^/assets/main-[0-9a-f]{32}\.js$`)
	if got := parsed.Imports["present"]; !fingerprint.MatchString(got) {
		t.Errorf("expected fingerprinted import, got %q", got)
	}
	if got := parsed.Scopes["/assets/vendor/"]["present"]; got != parsed.Imports["present"] {
		t.Errorf("expected fingerprinted scope entry %q, got %q", parsed.Imports["present"], got)
	}
}
