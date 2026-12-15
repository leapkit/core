package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"go.leapkit.dev/core/server"
)

type testUserService interface {
	FindName(id string) string
}

type stubUserService struct {
	prefix string
}

func (s stubUserService) FindName(id string) string {
	return s.prefix + id
}

func TestKey(t *testing.T) {
	t.Run("With and Get store and retrieve typed values", func(t *testing.T) {
		userKey := server.NewKey[testUserService]()
		svc := stubUserService{prefix: "user:"}

		ctx := userKey.With(context.Background(), svc)
		got, ok := userKey.Get(ctx)
		if !ok {
			t.Fatal("expected key to be present")
		}
		if got.FindName("42") != "user:42" {
			t.Errorf("expected user:42, got %q", got.FindName("42"))
		}
	})

	t.Run("distinct keys of the same type do not collide", func(t *testing.T) {
		primaryKey := server.NewKey[string]()
		secondaryKey := server.NewKey[string]()

		ctx := primaryKey.With(context.Background(), "primary")
		ctx = secondaryKey.With(ctx, "secondary")

		if got, ok := primaryKey.Get(ctx); !ok || got != "primary" {
			t.Errorf("expected primary, got %q (ok=%v)", got, ok)
		}
		if got, ok := secondaryKey.Get(ctx); !ok || got != "secondary" {
			t.Errorf("expected secondary, got %q (ok=%v)", got, ok)
		}
	})

	t.Run("missing key and nil context return zero value and false", func(t *testing.T) {
		key := server.NewKey[int]()

		if got, ok := key.Get(context.Background()); ok || got != 0 {
			t.Errorf("expected (0, false), got (%d, %v)", got, ok)
		}
		if got, ok := key.Get(nil); ok || got != 0 {
			t.Errorf("expected (0, false) for nil ctx, got (%d, %v)", got, ok)
		}

		ctx := key.With(nil, 7)
		if got, ok := key.Get(ctx); !ok || got != 7 {
			t.Errorf("expected (7, true), got (%d, %v)", got, ok)
		}
	})

	t.Run("MustGet returns value or panics when missing", func(t *testing.T) {
		key := server.NewKey[string]()
		ctx := key.With(context.Background(), "hello")
		if got := key.MustGet(ctx); got != "hello" {
			t.Errorf("expected hello, got %q", got)
		}

		defer func() {
			if r := recover(); r == nil {
				t.Error("expected MustGet to panic when key is missing")
			}
		}()
		_ = key.MustGet(context.Background())
	})

	t.Run("Middleware attaches typed value to request context", func(t *testing.T) {
		userKey := server.NewKey[testUserService]()
		svc := stubUserService{prefix: "mw:"}

		s := server.New()
		s.Use(userKey.Middleware(svc))
		s.HandleFunc("GET /user", func(w http.ResponseWriter, r *http.Request) {
			u, ok := userKey.Get(r.Context())
			if !ok {
				http.Error(w, "missing service", http.StatusInternalServerError)
				return
			}
			_, _ = w.Write([]byte(u.FindName("7")))
		})

		req := httptest.NewRequest(http.MethodGet, "/user", nil)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if rec.Body.String() != "mw:7" {
			t.Errorf("expected mw:7, got %q", rec.Body.String())
		}
	})
}

func TestServices(t *testing.T) {
	t.Run("attaches shared services to both Router and plain context", func(t *testing.T) {
		usersKey := server.NewKey[testUserService]()
		envKey := server.NewKey[string]()

		services := server.NewServices(
			usersKey.Bind(stubUserService{prefix: "shared:"}),
			nil, // nil bindings are safely ignored
		)
		services.Add(envKey.Bind("production"))

		// 1. Plain context (cron, CLI, background worker, tests)
		ctx := services.WithContext(context.Background())
		if u, ok := usersKey.Get(ctx); !ok || u.FindName("1") != "shared:1" {
			t.Fatalf("expected shared:1 in plain ctx, got %v (ok=%v)", u, ok)
		}
		if env, ok := envKey.Get(ctx); !ok || env != "production" {
			t.Fatalf("expected production in plain ctx, got %q (ok=%v)", env, ok)
		}

		// nil context defaults to context.Background()
		nilCtx := services.WithContext(nil)
		if env, ok := envKey.Get(nilCtx); !ok || env != "production" {
			t.Fatalf("expected production from WithContext(nil), got %q (ok=%v)", env, ok)
		}

		// 2. HTTP Router via WithServices option
		s := server.New(server.WithServices(services))
		s.HandleFunc("GET /check", func(w http.ResponseWriter, r *http.Request) {
			u := usersKey.MustGet(r.Context())
			env := envKey.MustGet(r.Context())
			_, _ = w.Write([]byte(u.FindName("9") + "@" + env))
		})

		req := httptest.NewRequest(http.MethodGet, "/check", nil)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if rec.Body.String() != "shared:9@production" {
			t.Errorf("expected shared:9@production, got %q", rec.Body.String())
		}
	})

	t.Run("Attach works on router groups and handles nil router", func(t *testing.T) {
		roleKey := server.NewKey[string]()
		services := server.NewServices(roleKey.Bind("admin"))

		// Should not panic on nil router
		services.Attach(nil)

		s := server.New()
		s.Group("/admin", func(r server.Router) {
			services.Attach(r)
			r.HandleFunc("GET /panel", func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(roleKey.MustGet(r.Context())))
			})
		})

		req := httptest.NewRequest(http.MethodGet, "/admin/panel", nil)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if rec.Body.String() != "admin" {
			t.Errorf("expected admin, got %q", rec.Body.String())
		}
	})

	t.Run("concurrent Add and WithContext are race-free", func(t *testing.T) {
		key := server.NewKey[int]()
		services := server.NewServices(key.Bind(1))

		var wg sync.WaitGroup
		for i := range 16 {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				for j := range 50 {
					if j%5 == 0 {
						services.Add(key.Bind(id + j))
					} else {
						ctx := services.WithContext(context.Background())
						if _, ok := key.Get(ctx); !ok {
							t.Errorf("expected key to be present")
						}
					}
				}
			}(i)
		}
		wg.Wait()
	})
}
