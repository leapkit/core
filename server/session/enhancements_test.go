package session_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.leapkit.dev/core/server"
	"go.leapkit.dev/core/server/session"
)

func TestClearExpiresCookie(t *testing.T) {
	s := server.New(server.WithSession("secret-key", "app_session"))

	s.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		if err := session.Clear(r, w); err != nil {
			t.Fatalf("Clear failed: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	cookie, err := session.MintCookie("secret-key", "app_session", map[string]any{
		"user_id": "42",
	})
	if err != nil {
		t.Fatalf("MintCookie failed: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected Set-Cookie header expiring session")
	}

	var expired bool
	for _, c := range cookies {
		if c.Name == "app_session" && c.MaxAge < 0 {
			expired = true
			break
		}
	}
	if !expired {
		t.Errorf("expected app_session cookie with MaxAge < 0, got %+v", cookies)
	}
}

func TestTypedFlashHelpers(t *testing.T) {
	t.Run("AddFlash, Flash, and Flashes work with named and default keys", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req, _ = session.WithTestSession(req, nil)

		if err := session.AddFlash(req, "notice", "Saved!"); err != nil {
			t.Fatalf("AddFlash failed: %v", err)
		}
		if err := session.AddFlash(req, "notice", "Second!"); err != nil {
			t.Fatalf("AddFlash failed: %v", err)
		}
		if err := session.AddFlash(req, "", "Default message"); err != nil {
			t.Fatalf("AddFlash default failed: %v", err)
		}

		all := session.Flashes(req, "notice")
		if len(all) != 2 || all[0] != "Saved!" || all[1] != "Second!" {
			t.Fatalf("unexpected flashes: %v", all)
		}

		// Consumed after read
		if got := session.Flash(req, "notice"); got != "" {
			t.Errorf("expected empty after consume, got %q", got)
		}

		if got := session.Flash(req, ""); got != "Default message" {
			t.Errorf("expected Default message, got %q", got)
		}
	})

	t.Run("nil-safe when session or request is missing", func(t *testing.T) {
		if got := session.Flash(nil, "notice"); got != "" {
			t.Errorf("expected empty string for nil req, got %q", got)
		}
		if got := session.Flashes(nil, "notice"); got != nil {
			t.Errorf("expected nil slice for nil req, got %v", got)
		}

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if got := session.Flash(req, "notice"); got != "" {
			t.Errorf("expected empty string when session missing, got %q", got)
		}
		if err := session.AddFlash(req, "notice", "hi"); !errors.Is(err, session.ErrSessionNotFound) {
			t.Errorf("expected ErrSessionNotFound, got %v", err)
		}
	})

	t.Run("ignores non-string flashes without panicking", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req, sess := session.WithTestSession(req, nil)
		sess.AddFlash(12345, "mixed")
		sess.AddFlash("valid-string", "mixed")

		if got := session.Flash(req, "mixed"); got != "valid-string" {
			t.Errorf("expected valid-string, got %q", got)
		}
	})
}

func TestTimeoutMiddleware(t *testing.T) {
	t.Run("throttles activity updates and expires after duration", func(t *testing.T) {
		expiredCalled := false
		handlerCalled := 0

		s := server.New(server.WithSession("secret-key", "app_session"))
		s.Use(session.Timeout(80*time.Millisecond, 30*time.Millisecond, func(w http.ResponseWriter, r *http.Request) {
			expiredCalled = true
			http.Redirect(w, r, "/login", http.StatusSeeOther)
		}))
		s.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) {
			handlerCalled++
			_, _ = w.Write([]byte("pong"))
		})

		// Helper to run request carrying cookies across calls
		var currentCookie *http.Cookie
		doReq := func() *httptest.ResponseRecorder {
			req := httptest.NewRequest(http.MethodGet, "/ping", nil)
			if currentCookie != nil {
				req.AddCookie(currentCookie)
			}
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, req)
			for _, c := range rec.Result().Cookies() {
				if c.Name == "app_session" {
					currentCookie = c
				}
			}
			return rec
		}

		// 1st request: initializes last activity
		rec := doReq()
		if rec.Code != http.StatusOK || handlerCalled != 1 {
			t.Fatalf("1st request failed: code=%d called=%d", rec.Code, handlerCalled)
		}

		// 2nd request within throttle window (should succeed without expiring)
		rec = doReq()
		if rec.Code != http.StatusOK || handlerCalled != 2 {
			t.Fatalf("2nd request failed: code=%d called=%d", rec.Code, handlerCalled)
		}

		// Sleep past throttle (40ms) but before duration (80ms) -> refreshes sliding window
		time.Sleep(45 * time.Millisecond)
		rec = doReq()
		if rec.Code != http.StatusOK || handlerCalled != 3 {
			t.Fatalf("3rd request should slide window: code=%d called=%d", rec.Code, handlerCalled)
		}

		// Sleep another 45ms (total 90ms since 1st request, but only 45ms since 3rd) -> still alive!
		time.Sleep(45 * time.Millisecond)
		rec = doReq()
		if rec.Code != http.StatusOK || handlerCalled != 4 {
			t.Fatalf("4th request should still be alive due to sliding refresh: code=%d called=%d", rec.Code, handlerCalled)
		}

		// Sleep past duration (95ms > 80ms) -> expires!
		time.Sleep(95 * time.Millisecond)
		rec = doReq()
		if !expiredCalled {
			t.Fatal("expected onExpire to be called")
		}
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("expected 303 redirect from onExpire, got %d", rec.Code)
		}
		if handlerCalled != 4 {
			t.Errorf("expected next handler not to run after expiration, called=%d", handlerCalled)
		}
		if currentCookie == nil || currentCookie.MaxAge >= 0 {
			t.Errorf("expected expired cookie on timeout, got %+v", currentCookie)
		}
	})

	t.Run("default onExpire returns 401 Unauthorized", func(t *testing.T) {
		s := server.New(server.WithSession("secret-key", "app_session"))
		s.Use(session.Timeout(40*time.Millisecond, 0, nil))
		s.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("pong"))
		})

		req1 := httptest.NewRequest(http.MethodGet, "/ping", nil)
		rec1 := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec1, req1)

		var cookie *http.Cookie
		for _, c := range rec1.Result().Cookies() {
			if c.Name == "app_session" {
				cookie = c
			}
		}
		if cookie == nil {
			t.Fatal("expected session cookie")
		}

		time.Sleep(55 * time.Millisecond)

		req2 := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req2.AddCookie(cookie)
		rec2 := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec2, req2)

		if rec2.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec2.Code)
		}
	})

	t.Run("passes through when duration <= 0 or session missing", func(t *testing.T) {
		called := false
		mw := session.Timeout(0, 0, nil)
		h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if !called || rec.Code != http.StatusOK {
			t.Fatalf("expected pass-through for duration <= 0")
		}

		called = false
		mw2 := session.Timeout(time.Minute, time.Second, nil)
		h2 := mw2(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			w.WriteHeader(http.StatusOK)
		}))
		rec2 := httptest.NewRecorder()
		h2.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/", nil))
		if !called || rec2.Code != http.StatusOK {
			t.Fatalf("expected pass-through when session missing")
		}
	})
}

func TestMintCookie(t *testing.T) {
	cookie, err := session.MintCookie(
		"super-secret",
		"my_app_session",
		map[string]any{
			"user_id": "u-123",
			"role":    "admin",
		},
		session.WithMaxAge(3600),
		session.WithPath("/app"),
	)
	if err != nil {
		t.Fatalf("MintCookie failed: %v", err)
	}
	if cookie.Name != "my_app_session" {
		t.Errorf("expected cookie name my_app_session, got %q", cookie.Name)
	}
	if cookie.MaxAge != 3600 {
		t.Errorf("expected MaxAge 3600, got %d", cookie.MaxAge)
	}
	if cookie.Path != "/app" {
		t.Errorf("expected Path /app, got %q", cookie.Path)
	}

	// Verify the minted cookie is accepted by server.WithSession
	s := server.New(server.WithSession("super-secret", "my_app_session"))
	s.HandleFunc("GET /me", func(w http.ResponseWriter, r *http.Request) {
		uid, ok, err := session.Get(r, "user_id")
		if err != nil || !ok {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		role, _, _ := session.Get(r, "role")
		_, _ = w.Write([]byte(uid.(string) + ":" + role.(string)))
	})

	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	if rec.Body.String() != "u-123:admin" {
		t.Errorf("expected u-123:admin, got %q", rec.Body.String())
	}
}

func TestWithTestSession(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/dashboard", nil)
	req, sess := session.WithTestSession(req, map[string]any{
		"user_id": "99",
	})

	if sess == nil {
		t.Fatal("expected non-nil session")
	}

	val, ok, err := session.Get(req, "user_id")
	if err != nil || !ok || val != "99" {
		t.Fatalf("expected ('99', true, nil), got (%v, %v, %v)", val, ok, err)
	}

	if session.FromCtx(req.Context()) != sess {
		t.Error("expected FromCtx to return the attached session")
	}

	rec := httptest.NewRecorder()
	if err := session.Clear(req, rec); err != nil {
		t.Fatalf("Clear on test session failed: %v", err)
	}
	if _, exists, _ := session.Get(req, "user_id"); exists {
		t.Error("expected user_id to be cleared")
	}
}
