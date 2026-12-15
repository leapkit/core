package session

import (
	"context"
	"errors"
	"net/http"

	"github.com/gorilla/sessions"
)

// MintCookie creates a signed session cookie containing values using the same
// cookie store configuration as New. This allows CLI tools and integration
// tests to mint valid session cookies without constructing a
// gorilla/sessions.CookieStore directly.
func MintCookie(secret, name string, values map[string]any, options ...Option) (*http.Cookie, error) {
	sw := New(secret, name, options...)

	req, err := http.NewRequest(http.MethodGet, "/", nil)
	if err != nil {
		return nil, err
	}

	sess, err := sw.store.Get(req, name)
	if err != nil {
		return nil, err
	}

	for k, v := range values {
		sess.Values[k] = v
	}

	rec := &cookieRecorder{header: make(http.Header)}
	if err := sess.Save(req, rec); err != nil {
		return nil, err
	}

	resp := http.Response{Header: rec.header}
	cookies := resp.Cookies()
	if len(cookies) == 0 {
		return nil, errors.New("session: failed to mint session cookie")
	}

	return cookies[0], nil
}

// WithTestSession attaches a new session pre-populated with values to r's
// context and returns the updated request and session. It removes the need to
// repeat session.New + Register + FromCtx boilerplate in unit tests.
func WithTestSession(r *http.Request, values map[string]any) (*http.Request, *sessions.Session) {
	sw := New("test-secret", "test-session")
	sess, _ := sw.store.Get(r, sw.name)

	for k, v := range values {
		sess.Values[k] = v
	}

	if vlr, ok := r.Context().Value("valuer").(interface{ Set(string, any) }); ok {
		vlr.Set("flash", flashHelper(sess))
		vlr.Set("session", func() *sessions.Session { return sess })
	}

	r = r.WithContext(context.WithValue(r.Context(), ctxKey, sess))
	return r, sess
}

type cookieRecorder struct {
	header http.Header
}

func (c *cookieRecorder) Header() http.Header         { return c.header }
func (c *cookieRecorder) Write(b []byte) (int, error) { return len(b), nil }
func (c *cookieRecorder) WriteHeader(int)             {}
