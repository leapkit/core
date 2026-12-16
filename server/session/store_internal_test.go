package session

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestStoreRoundTrip(t *testing.T) {
	store := NewCookieStore([]byte("secret"))
	store.Options.MaxAge = 60

	encoded, err := store.encode("app", map[any]any{"user": "123", "admin": true})
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := store.decode("app", encoded)
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}

	if decoded["user"] != "123" || decoded["admin"] != true {
		t.Fatalf("unexpected decoded values: %v", decoded)
	}
}

func TestStoreRejectsTamperedCookie(t *testing.T) {
	store := NewCookieStore([]byte("secret"))
	store.Options.MaxAge = 60

	encoded, err := store.encode("app", map[any]any{"user": "123"})
	if err != nil {
		t.Fatal(err)
	}

	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("modified payload", func(t *testing.T) {
		modified := append([]byte{}, raw...)
		modified[0] ^= 0xff

		if _, err := store.decode("app", base64.RawURLEncoding.EncodeToString(modified)); !errors.Is(err, ErrInvalidCookie) {
			t.Fatalf("expected ErrInvalidCookie, got %v", err)
		}
	})

	t.Run("modified signature", func(t *testing.T) {
		modified := append([]byte{}, raw...)
		modified[len(modified)-1] ^= 0xff

		if _, err := store.decode("app", base64.RawURLEncoding.EncodeToString(modified)); !errors.Is(err, ErrInvalidCookie) {
			t.Fatalf("expected ErrInvalidCookie, got %v", err)
		}
	})

	t.Run("different secret", func(t *testing.T) {
		other := NewCookieStore([]byte("other-secret"))
		other.Options.MaxAge = 60

		if _, err := other.decode("app", encoded); !errors.Is(err, ErrInvalidCookie) {
			t.Fatalf("expected ErrInvalidCookie, got %v", err)
		}
	})

	t.Run("different session name", func(t *testing.T) {
		if _, err := store.decode("other", encoded); !errors.Is(err, ErrInvalidCookie) {
			t.Fatalf("expected ErrInvalidCookie, got %v", err)
		}
	})

	t.Run("garbage", func(t *testing.T) {
		if _, err := store.decode("app", "not-a-cookie"); !errors.Is(err, ErrInvalidCookie) {
			t.Fatalf("expected ErrInvalidCookie, got %v", err)
		}
	})
}

func TestStoreRejectsExpiredCookie(t *testing.T) {
	store := NewCookieStore([]byte("secret"))
	store.Options.MaxAge = 60

	old := signedCookie(t, store, "app", time.Now().Add(-time.Hour).Unix(), map[any]any{"user": "123"})

	if _, err := store.decode("app", old); !errors.Is(err, ErrInvalidCookie) {
		t.Fatalf("expected ErrInvalidCookie for expired cookie, got %v", err)
	}
}

func TestStoreRejectsOversizedCookie(t *testing.T) {
	store := NewCookieStore([]byte("secret"))

	sess := &Session{
		Values: map[any]any{"big": string(bytes.Repeat([]byte("a"), maxCookieLength))},
		store:  store,
		name:   "app",
	}

	rec := httptest.NewRecorder()
	if err := sess.Save(httptest.NewRequest(http.MethodGet, "/", nil), rec); !errors.Is(err, ErrCookieTooLarge) {
		t.Fatalf("expected ErrCookieTooLarge, got %v", err)
	}
}

func TestStoreExpiredSessionWritesExpiredCookie(t *testing.T) {
	store := NewCookieStore([]byte("secret"))

	sess := &Session{
		Values:  map[any]any{"user": "123"},
		Options: &Options{Path: "/", MaxAge: -1},
		store:   store,
		name:    "app",
	}

	rec := httptest.NewRecorder()
	if err := sess.Save(httptest.NewRequest(http.MethodGet, "/", nil), rec); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}

	if cookies[0].MaxAge >= 0 || cookies[0].Value != "" {
		t.Fatalf("expected expired empty cookie, got %+v", cookies[0])
	}
}

func signedCookie(t *testing.T, store *Store, name string, timestamp int64, values map[any]any) string {
	t.Helper()

	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.BigEndian, uint64(timestamp)); err != nil {
		t.Fatal(err)
	}

	if err := gob.NewEncoder(&buf).Encode(values); err != nil {
		t.Fatal(err)
	}

	data := buf.Bytes()
	raw := append(append([]byte{}, data...), store.mac(name, data)...)

	return base64.RawURLEncoding.EncodeToString(raw)
}
