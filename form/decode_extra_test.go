package form_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.leapkit.dev/core/form"
)

func TestDecodeRequestErrors(t *testing.T) {
	t.Run("invalid URL query returns ParseForm error", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		req.URL.RawQuery = "name=%zz"
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		var dst struct {
			Name string
		}
		if err := form.Decode(req, &dst); err == nil {
			t.Fatal("expected error parsing malformed form query")
		}
	})

	t.Run("invalid multipart form returns ParseMultipartForm error", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=")

		var dst struct {
			Name string
		}
		if err := form.Decode(req, &dst); err == nil {
			t.Fatal("expected error parsing malformed multipart form")
		}
	})
}

func TestDecodeTimeValues(t *testing.T) {
	t.Run("accepts multiple default layouts", func(t *testing.T) {
		expected := time.Date(2024, 3, 5, 14, 30, 0, 0, time.UTC)

		for _, value := range []string{
			expected.Format(time.RFC3339),
			expected.Format(time.DateTime),
			expected.Format(time.DateOnly),
		} {
			t.Run(value, func(t *testing.T) {
				data := url.Values{"When": {value}}
				req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(data.Encode()))
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

				var dst struct {
					When time.Time
				}
				if err := form.Decode(req, &dst); err != nil {
					t.Fatalf("Decode failed: %v", err)
				}
				if dst.When.IsZero() {
					t.Error("expected decoded time to be set")
				}
			})
		}
	})

	t.Run("rejects unknown time format", func(t *testing.T) {
		data := url.Values{"When": {"not-a-time"}}
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(data.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		var dst struct {
			When time.Time
		}
		err := form.Decode(req, &dst)
		if err == nil || !strings.Contains(err.Error(), "invalid time value") {
			t.Fatalf("expected invalid time value error, got %v", err)
		}
	})
}
