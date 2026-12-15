package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.leapkit.dev/core/server"
)

func TestRouterWith(t *testing.T) {
	appendHeader := func(value string) server.Middleware {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Add("X-Trace", value)
				next.ServeHTTP(w, r)
			})
		}
	}

	t.Run("scopes middleware inline without affecting sibling routes", func(t *testing.T) {
		s := server.New()
		s.Group("/spaces", func(r server.Router) {
			r.Use(appendHeader("group"))

			r.HandleFunc("GET /list", func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("list"))
			})
			r.With(appendHeader("admin")).HandleFunc("DELETE /delete", func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("deleted"))
			})
			r.HandleFunc("GET /show", func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("show"))
			})
		})

		// Sibling before With
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/spaces/list", nil))
		if got := strings.Join(rec.Header().Values("X-Trace"), ","); got != "group" {
			t.Errorf("/spaces/list: expected trace 'group', got %q", got)
		}

		// Route with inline With middleware
		rec = httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/spaces/delete", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "deleted" {
			t.Fatalf("/spaces/delete: unexpected status=%d body=%q", rec.Code, rec.Body.String())
		}
		if got := strings.Join(rec.Header().Values("X-Trace"), ","); got != "group,admin" {
			t.Errorf("/spaces/delete: expected trace 'group,admin', got %q", got)
		}

		// Sibling after With must NOT inherit admin middleware
		rec = httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/spaces/show", nil))
		if got := strings.Join(rec.Header().Values("X-Trace"), ","); got != "group" {
			t.Errorf("/spaces/show: expected trace 'group', got %q", got)
		}
	})

	t.Run("chains multiple With calls and preserves order", func(t *testing.T) {
		s := server.New()
		s.With(appendHeader("first")).With(appendHeader("second"), appendHeader("third")).HandleFunc("GET /chained", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("ok"))
		})

		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/chained", nil))
		if got := strings.Join(rec.Header().Values("X-Trace"), ","); got != "first,second,third" {
			t.Errorf("expected 'first,second,third', got %q", got)
		}
	})

	t.Run("root route registered via With does not conflict with Handler catch-all", func(t *testing.T) {
		s := server.New()
		s.With(appendHeader("root-mw")).HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("root"))
		})

		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "root" {
			t.Fatalf("expected 200 'root', got %d %q", rec.Code, rec.Body.String())
		}
		if got := strings.Join(rec.Header().Values("X-Trace"), ","); got != "root-mw" {
			t.Errorf("expected 'root-mw', got %q", got)
		}
	})
}
