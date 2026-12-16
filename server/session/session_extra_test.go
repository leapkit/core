package session_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.leapkit.dev/core/server/session"
)

type recordingValuer struct {
	values map[string]any
}

func (v *recordingValuer) Set(key string, value any) {
	v.values[key] = value
}

func TestStoreNewAndName(t *testing.T) {
	store := session.NewCookieStore([]byte("secret"))

	t.Run("new request produces a fresh session with defaults", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		sess, err := store.New(req, "my_session")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sess == nil {
			t.Fatal("expected non-nil session")
		}
		if sess.Name() != "my_session" {
			t.Errorf("expected session name my_session, got %q", sess.Name())
		}
		if !sess.IsNew {
			t.Error("expected new session to be marked IsNew")
		}
		if len(sess.Values) != 0 {
			t.Errorf("expected empty values, got %v", sess.Values)
		}
		if sess.Options == nil || sess.Options.Path != "/" || !sess.Options.HttpOnly || sess.Options.MaxAge != session.DefaultMaxAge {
			t.Errorf("unexpected default options: %+v", sess.Options)
		}
	})

	t.Run("invalid cookie yields fresh session and error", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{Name: "my_session", Value: "not-a-valid-cookie"})

		sess, err := store.New(req, "my_session")
		if !errors.Is(err, session.ErrInvalidCookie) {
			t.Fatalf("expected ErrInvalidCookie, got %v", err)
		}
		if sess == nil {
			t.Fatal("expected non-nil session even on decode error")
		}
		if !sess.IsNew || len(sess.Values) != 0 {
			t.Errorf("expected fresh session, got IsNew=%v values=%v", sess.IsNew, sess.Values)
		}
	})
}

func TestStoreSave(t *testing.T) {
	store := session.NewCookieStore([]byte("secret"))

	t.Run("defaults nil session options on save", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		sess, err := store.New(req, "app_session")
		if err != nil {
			t.Fatal(err)
		}
		sess.Options = nil
		sess.Values["user"] = "42"

		rec := httptest.NewRecorder()
		if err := sess.Save(req, rec); err != nil {
			t.Fatalf("Save failed: %v", err)
		}

		if sess.Options == nil || sess.Options.Path != "/" || !sess.Options.HttpOnly {
			t.Errorf("expected default options restored, got %+v", sess.Options)
		}

		cookies := rec.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("expected 1 cookie, got %d", len(cookies))
		}
		if cookies[0].Name != "app_session" || cookies[0].Value == "" {
			t.Errorf("unexpected cookie: %+v", cookies[0])
		}
	})

	t.Run("returns encode error for unencodable values", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		sess, err := store.New(req, "app_session")
		if err != nil {
			t.Fatal(err)
		}
		sess.Values["bad"] = func() {}

		rec := httptest.NewRecorder()
		if err := sess.Save(req, rec); err == nil {
			t.Fatal("expected error encoding unencodable value")
		}
		if len(rec.Result().Cookies()) != 0 {
			t.Error("expected no cookie to be written on encode error")
		}
	})
}

func TestWithTestSessionPopulatesValuer(t *testing.T) {
	valuer := &recordingValuer{values: map[string]any{}}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(context.WithValue(req.Context(), "valuer", valuer))

	req, sess := session.WithTestSession(req, map[string]any{"role": "admin"})

	flashFn, ok := valuer.values["flash"].(func(string) string)
	if !ok {
		t.Fatalf("expected flash helper in valuer, got %T", valuer.values["flash"])
	}
	if got := flashFn("missing"); got != "" {
		t.Errorf("expected empty flash message, got %q", got)
	}
	sessionFn, ok := valuer.values["session"].(func() *session.Session)
	if !ok {
		t.Fatalf("expected session helper in valuer, got %T", valuer.values["session"])
	}
	if sessionFn() != sess {
		t.Error("expected session helper to return attached session")
	}
	if sess.Values["role"] != "admin" {
		t.Errorf("expected role admin, got %v", sess.Values["role"])
	}
}

func TestMintCookieErrorsAndEmptyValues(t *testing.T) {
	t.Run("returns ErrCookieTooLarge for oversized values", func(t *testing.T) {
		_, err := session.MintCookie("secret", "app", map[string]any{
			"blob": strings.Repeat("x", 5000),
		})
		if !errors.Is(err, session.ErrCookieTooLarge) {
			t.Fatalf("expected ErrCookieTooLarge, got %v", err)
		}
	})

	t.Run("returns encode error for unencodable values", func(t *testing.T) {
		_, err := session.MintCookie("secret", "app", map[string]any{
			"bad": func() {},
		})
		if err == nil {
			t.Fatal("expected encode error")
		}
	})

	t.Run("mints usable cookie with nil values", func(t *testing.T) {
		cookie, err := session.MintCookie("secret", "app", nil)
		if err != nil {
			t.Fatalf("MintCookie failed: %v", err)
		}

		store := session.NewCookieStore([]byte("secret"))
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(cookie)

		sess, err := store.New(req, "app")
		if err != nil {
			t.Fatalf("New failed: %v", err)
		}
		if sess.IsNew || len(sess.Values) != 0 {
			t.Errorf("expected existing session with no values, got IsNew=%v values=%v", sess.IsNew, sess.Values)
		}
	})
}

func TestClearEdgeCases(t *testing.T) {
	t.Run("nil request returns ErrSessionNotFound", func(t *testing.T) {
		rec := httptest.NewRecorder()
		if err := session.Clear(nil, rec); !errors.Is(err, session.ErrSessionNotFound) {
			t.Fatalf("expected ErrSessionNotFound, got %v", err)
		}
	})

	t.Run("nil writer clears values and marks session expired without writing", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req, sess := session.WithTestSession(req, map[string]any{"user": "1"})
		sess.Options = nil

		if err := session.Clear(req, nil); err != nil {
			t.Fatalf("Clear failed: %v", err)
		}
		if len(sess.Values) != 0 {
			t.Errorf("expected values cleared, got %v", sess.Values)
		}
		if sess.Options == nil || sess.Options.MaxAge != -1 {
			t.Errorf("expected expired options, got %+v", sess.Options)
		}
	})

	t.Run("AddFlash with nil request returns ErrSessionNotFound", func(t *testing.T) {
		if err := session.AddFlash(nil, "key", "msg"); !errors.Is(err, session.ErrSessionNotFound) {
			t.Fatalf("expected ErrSessionNotFound, got %v", err)
		}
	})
}
