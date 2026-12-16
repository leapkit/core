package session

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"net/http"
	"testing"
	"time"
)

func TestDecodeCorruptSignedPayload(t *testing.T) {
	store := NewCookieStore([]byte("secret"))

	var buf bytes.Buffer
	if err := binary.Write(&buf, binary.BigEndian, uint64(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}
	buf.WriteString("not valid gob data")

	data := buf.Bytes()
	raw := append(append([]byte{}, data...), store.mac("app", data)...)
	encoded := base64.RawURLEncoding.EncodeToString(raw)

	if _, err := store.decode("app", encoded); !errors.Is(err, ErrInvalidCookie) {
		t.Fatalf("expected ErrInvalidCookie for corrupt gob payload, got %v", err)
	}
}

func TestDecodeNilValuesMapBecomesEmpty(t *testing.T) {
	store := NewCookieStore([]byte("secret"))

	var payload bytes.Buffer
	if err := binary.Write(&payload, binary.BigEndian, uint64(time.Now().Unix())); err != nil {
		t.Fatal(err)
	}

	var nilValues map[any]any
	if err := gob.NewEncoder(&payload).Encode(nilValues); err != nil {
		t.Fatalf("gob encode nil map failed: %v", err)
	}

	data := payload.Bytes()
	raw := append(append([]byte{}, data...), store.mac("app", data)...)
	encoded := base64.RawURLEncoding.EncodeToString(raw)

	values, err := store.decode("app", encoded)
	if err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if values == nil {
		t.Fatal("expected nil map to decode to an empty non-nil map")
	}
	if len(values) != 0 {
		t.Errorf("expected empty map, got %v", values)
	}
}

func TestFlashHelperNilSession(t *testing.T) {
	helper := flashHelper(nil)
	if got := helper("_flash"); got != "" {
		t.Errorf("expected empty flash for nil session, got %q", got)
	}
}

func TestCookieRecorder(t *testing.T) {
	rec := &cookieRecorder{header: make(http.Header)}
	if rec.Header() == nil {
		t.Fatal("expected non-nil header map")
	}

	rec.WriteHeader(http.StatusInternalServerError)

	n, err := rec.Write([]byte("abc"))
	if err != nil || n != 3 {
		t.Fatalf("expected 3 bytes and no error, got n=%d err=%v", n, err)
	}
}
