package session

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"net/http"
	"time"
)

const (
	// DefaultMaxAge is the default lifetime, in seconds, of a session cookie.
	DefaultMaxAge = 86400 * 30

	// DefaultFlashKey is the key used for flash messages when none is given.
	DefaultFlashKey = "_flash"

	// maxCookieLength is the maximum size in bytes of an encoded session
	// cookie. Browsers drop cookies larger than this.
	maxCookieLength = 4096

	timestampSize = 8
)

func init() {
	// Required so gob can decode flashes stored inside session.Values.
	gob.Register([]any{})
}

// ErrCookieTooLarge is returned when an encoded session exceeds the maximum
// cookie size.
var ErrCookieTooLarge = errors.New("session: cookie too large")

// ErrInvalidCookie is returned when a session cookie cannot be verified or
// decoded.
var ErrInvalidCookie = errors.New("session: invalid cookie")

// Options controls the attributes of the session cookie.
type Options struct {
	Path     string
	Domain   string
	MaxAge   int
	Secure   bool
	HttpOnly bool
	SameSite http.SameSite
}

// Store encodes session values into signed cookies and decodes them back.
//
// Values are signed with HMAC-SHA256 using the secret passed to
// NewCookieStore. They are not encrypted, so they are readable by the client
// and must not contain secrets.
type Store struct {
	Options *Options

	key []byte
}

// NewCookieStore returns a Store that signs cookies with secret.
func NewCookieStore(secret []byte) *Store {
	return &Store{
		key: secret,
		Options: &Options{
			Path:     "/",
			MaxAge:   DefaultMaxAge,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		},
	}
}

// Session holds the values stored in a cookie for a single request.
type Session struct {
	// Values contains the user data stored in the session.
	Values map[any]any
	// Options holds the cookie attributes for this session.
	Options *Options
	// IsNew is true when the session was created because no valid cookie
	// was present on the request.
	IsNew bool

	name  string
	store *Store
}

// Name returns the name of the session cookie.
func (s *Session) Name() string {
	return s.name
}

// AddFlash appends a flash message to the session under the optional key.
// If no key is given, DefaultFlashKey is used.
func (s *Session) AddFlash(value any, vars ...string) {
	key := DefaultFlashKey
	if len(vars) > 0 {
		key = vars[0]
	}

	flashes, _ := s.Values[key].([]any)
	s.Values[key] = append(flashes, value)
}

// Flashes consumes and returns the flash messages stored under the optional
// key. If no key is given, DefaultFlashKey is used.
func (s *Session) Flashes(vars ...string) []any {
	key := DefaultFlashKey
	if len(vars) > 0 {
		key = vars[0]
	}

	flashes, ok := s.Values[key].([]any)
	if !ok {
		return nil
	}

	delete(s.Values, key)
	return flashes
}

// Save writes the session cookie to w.
func (s *Session) Save(r *http.Request, w http.ResponseWriter) error {
	return s.store.Save(r, w, s)
}

// New returns a session for name, decoding any session cookie present on r.
// The returned session is always non-nil, even when a decode error is
// returned, in which case it is a fresh empty session.
func (s *Store) New(r *http.Request, name string) (*Session, error) {
	options := *s.Options
	sess := &Session{
		Values:  make(map[any]any),
		Options: &options,
		IsNew:   true,
		name:    name,
		store:   s,
	}

	cookie, err := r.Cookie(name)
	if err != nil {
		return sess, nil
	}

	values, err := s.decode(name, cookie.Value)
	if err != nil {
		return sess, err
	}

	sess.Values = values
	sess.IsNew = false
	return sess, nil
}

// Get returns a session for name, decoding any session cookie present on r.
//
// If r already carries a session from this store (for instance when a saved
// request context is reused), that same session is returned instead of
// decoding the cookie again.
func (s *Store) Get(r *http.Request, name string) (*Session, error) {
	if sess, ok := r.Context().Value(ctxKey).(*Session); ok && sess != nil && sess.name == name && sess.store == s {
		return sess, nil
	}

	return s.New(r, name)
}

// Save encodes the session values and sets the session cookie on w.
// A session with a negative MaxAge is written as an expired cookie.
func (s *Store) Save(r *http.Request, w http.ResponseWriter, sess *Session) error {
	if sess.Options == nil {
		options := *s.Options
		sess.Options = &options
	}

	if sess.Options.MaxAge < 0 {
		http.SetCookie(w, newCookie(sess.name, "", sess.Options))
		return nil
	}

	encoded, err := s.encode(sess.name, sess.Values)
	if err != nil {
		return err
	}

	if len(encoded) > maxCookieLength {
		return ErrCookieTooLarge
	}

	http.SetCookie(w, newCookie(sess.name, encoded, sess.Options))
	return nil
}

// encode serializes values and signs them with the store key.
//
// The cookie value is base64url(timestamp || gob(values) || hmac).
func (s *Store) encode(name string, values map[any]any) (string, error) {
	var buf bytes.Buffer

	if err := binary.Write(&buf, binary.BigEndian, uint64(time.Now().Unix())); err != nil {
		return "", err
	}

	if err := gob.NewEncoder(&buf).Encode(values); err != nil {
		return "", err
	}

	data := buf.Bytes()
	raw := make([]byte, 0, len(data)+sha256.Size)
	raw = append(raw, data...)
	raw = append(raw, s.mac(name, data)...)

	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// decode verifies and deserializes a cookie value produced by encode.
func (s *Store) decode(name, value string) (map[any]any, error) {
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(raw) <= timestampSize+sha256.Size {
		return nil, ErrInvalidCookie
	}

	data := raw[:len(raw)-sha256.Size]
	sig := raw[len(raw)-sha256.Size:]

	if !hmac.Equal(sig, s.mac(name, data)) {
		return nil, ErrInvalidCookie
	}

	timestamp := int64(binary.BigEndian.Uint64(data[:timestampSize]))
	if maxAge := s.Options.MaxAge; maxAge > 0 {
		if time.Now().Unix()-timestamp > int64(maxAge) {
			return nil, ErrInvalidCookie
		}
	}

	var values map[any]any
	if err := gob.NewDecoder(bytes.NewReader(data[timestampSize:])).Decode(&values); err != nil {
		return nil, ErrInvalidCookie
	}

	if values == nil {
		values = make(map[any]any)
	}

	return values, nil
}

func (s *Store) mac(name string, data []byte) []byte {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte(name))
	h.Write([]byte{0})
	h.Write(data)
	return h.Sum(nil)
}

// newCookie builds the http.Cookie described by options.
func newCookie(name, value string, options *Options) *http.Cookie {
	cookie := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     options.Path,
		Domain:   options.Domain,
		MaxAge:   options.MaxAge,
		Secure:   options.Secure,
		HttpOnly: options.HttpOnly,
		SameSite: options.SameSite,
	}

	switch {
	case options.MaxAge > 0:
		cookie.Expires = time.Now().Add(time.Duration(options.MaxAge) * time.Second)
	case options.MaxAge < 0:
		cookie.Expires = time.Unix(1, 0)
	}

	return cookie
}
