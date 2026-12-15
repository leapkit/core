package session

import (
	"net/http"

	"github.com/gorilla/sessions"
)

// AddFlash appends a string flash message to the session under key.
// If key is empty, gorilla/sessions' default flash key is used.
// Returns ErrSessionNotFound if no session is present on r.
func AddFlash(r *http.Request, key, msg string) error {
	if r == nil {
		return ErrSessionNotFound
	}

	sess, ok := r.Context().Value(ctxKey).(*sessions.Session)
	if !ok || sess == nil {
		return ErrSessionNotFound
	}

	if key == "" {
		sess.AddFlash(msg)
	} else {
		sess.AddFlash(msg, key)
	}

	return nil
}

// Flash consumes and returns the first string flash message for key from the
// session. If key is empty, gorilla/sessions' default flash key is used.
// It is nil-safe and returns "" if the request, session, or flash is missing.
func Flash(r *http.Request, key string) string {
	flashes := Flashes(r, key)
	if len(flashes) == 0 {
		return ""
	}

	return flashes[0]
}

// Flashes consumes and returns all string flash messages for key from the
// session. If key is empty, gorilla/sessions' default flash key is used.
// It is nil-safe and returns nil if the request, session, or flash is missing.
func Flashes(r *http.Request, key string) []string {
	if r == nil {
		return nil
	}

	sess, ok := r.Context().Value(ctxKey).(*sessions.Session)
	if !ok || sess == nil {
		return nil
	}

	var raw []any
	if key == "" {
		raw = sess.Flashes()
	} else {
		raw = sess.Flashes(key)
	}

	if len(raw) == 0 {
		return nil
	}

	msgs := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok {
			msgs = append(msgs, s)
		}
	}

	return msgs
}
