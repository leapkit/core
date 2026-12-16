package form

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

// defaultTimeDecoder captures the package's built-in time.Time decoder before
// other tests can replace it through RegisterDateLayouts.
var defaultTimeDecoder = customDecoders[reflect.TypeFor[time.Time]()]

func TestDefaultBuiltInIntDecoder(t *testing.T) {
	dec := builtInDecoders[reflect.Int]

	got, err := dec("42")
	if err != nil || got != 42 {
		t.Fatalf("expected 42, got %v (err=%v)", got, err)
	}

	if _, err := dec("not-an-int"); err == nil || !strings.Contains(err.Error(), "invalid int value") {
		t.Fatalf("expected invalid int error, got %v", err)
	}
}

func TestDefaultTimeDecoder(t *testing.T) {
	timeType := reflect.TypeFor[time.Time]()

	mu.Lock()
	previous := customDecoders[timeType]
	customDecoders[timeType] = defaultTimeDecoder
	mu.Unlock()

	t.Cleanup(func() {
		mu.Lock()
		customDecoders[timeType] = previous
		mu.Unlock()
	})

	decodeTime := func(value string) (time.Time, error) {
		vals := url.Values{"When": {value}}
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(vals.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		var dst struct {
			When time.Time
		}
		err := Decode(req, &dst)
		return dst.When, err
	}

	got, err := decodeTime("2024-03-05T14:30:00Z")
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}
	if !got.Equal(time.Date(2024, 3, 5, 14, 30, 0, 0, time.UTC)) {
		t.Errorf("unexpected decoded time: %v", got)
	}

	if _, err := decodeTime("not-a-time"); err == nil || !strings.Contains(err.Error(), "invalid time value") {
		t.Fatalf("expected invalid time error, got %v", err)
	}
}
