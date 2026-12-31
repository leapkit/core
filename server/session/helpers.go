package session

import "net/http"

// AddHelpers stores session and flash helpers in the request valuer if one is
// present in the request context.
func AddHelpers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session := FromCtx(r.Context())

		if vlr, ok := r.Context().Value("valuer").(interface{ Set(string, any) }); ok {
			vlr.Set("flash", flashHelper(session))
			vlr.Set("session", func() *Session { return session })
		}

		next.ServeHTTP(w, r)
	})
}
