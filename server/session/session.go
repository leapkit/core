package session

import (
	"context"
	"net/http"

	"go.leapkit.dev/core/server/internal/response"
)

// ctxKey is the value used to store the session
// into the http.Request context.
var ctxKey contextKey = "session"

// contextKey is the key type used to store the session
// into the http.Request context.
type contextKey string

func New(secret, name string, options ...Option) *session {
	store := NewCookieStore([]byte(secret))

	// Default options.
	store.Options.HttpOnly = true

	// TODO: Review these 2 options for production.
	store.Options.Secure = false
	store.Options.SameSite = http.SameSiteLaxMode

	// Run the options on the store
	for _, option := range options {
		option(store)
	}

	return &session{
		name:  name,
		store: store,
	}
}

type session struct {
	name  string
	store *Store
}

// Register returns an *http.Request with the session set in its context and also
// a custom http.ResponseWriter implementation that will save the session after each HTTP call.
func (s *session) Register(w http.ResponseWriter, r *http.Request) (http.ResponseWriter, *http.Request) {
	// A cookie that cannot be verified yields a fresh session, so the error
	// is safe to ignore here: the handler always gets a usable session.
	sess, _ := s.store.Get(r, s.name)

	// Look for a valuer in the context and set the values for flash
	// and session so that they can be used in other components of the request.
	vlr, ok := r.Context().Value("valuer").(interface{ Set(string, any) })
	if ok {
		vlr.Set("flash", flashHelper(sess))
		vlr.Set("session", func() *Session { return sess })
	}

	r = r.WithContext(context.WithValue(r.Context(), ctxKey, sess))

	w = &saver{
		Writer: &response.Writer{ResponseWriter: w},
		req:    r,
		store:  sess,
	}

	return w, r
}
