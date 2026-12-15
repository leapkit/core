package session

import (
	"net/http"
	"time"

	"github.com/gorilla/sessions"
)

const lastActivityKey = "_leapkit_last_activity"

// Timeout returns an HTTP middleware that enforces a sliding inactivity timeout
// on the current session.
//
// If the session's recorded last activity is older than duration, the session
// is cleared (values wiped, MaxAge set to -1, and saved) and onExpire is called
// if non-nil (otherwise a 401 Unauthorized response is written).
//
// To avoid rewriting the session cookie on every rapid or HTMX request, the
// last-activity timestamp is only refreshed once at least throttle has elapsed
// since the previous update. If throttle <= 0, the timestamp is updated on
// every request.
//
// If duration <= 0, Timeout returns a pass-through middleware.
func Timeout(duration, throttle time.Duration, onExpire http.HandlerFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if duration <= 0 {
			return next
		}

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sess, ok := r.Context().Value(ctxKey).(*sessions.Session)
			if !ok || sess == nil {
				next.ServeHTTP(w, r)
				return
			}

			now := time.Now().UnixNano()
			if last, ok := sess.Values[lastActivityKey].(int64); ok {
				elapsed := time.Duration(now - last)
				if elapsed >= duration {
					_ = Clear(r, w)
					if onExpire != nil {
						onExpire(w, r)
						return
					}

					http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
					return
				}

				if throttle <= 0 || elapsed >= throttle {
					sess.Values[lastActivityKey] = now
				}
			} else {
				sess.Values[lastActivityKey] = now
			}

			next.ServeHTTP(w, r)
		})
	}
}
