package server

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"go.leapkit.dev/core/server/internal/response"
)

// baseMiddleware is a list that holds the middleware list that will be executed
// at the beginning of a client request.
var baseMiddleware = []Middleware{
	setValuer,
	requestID,
	logger,
	recoverer,
}

// Middleware is a function that receives a http.Handler and returns a http.Handler
// that can be used to wrap the original handler with some functionality.
type Middleware func(http.Handler) http.Handler

func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.WithContext(context.WithValue(r.Context(), "requestID", time.Now().UnixNano()))
		next.ServeHTTP(w, r)
	})
}

// logger is a middleware that logs the request method and URL
// and the time it took to process the request.
func logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		lw, ok := w.(*response.Writer)
		if !ok {
			lw = &response.Writer{ResponseWriter: w}
		}

		defer func() {
			status := cmp.Or(lw.Status, http.StatusOK)
			logLevel := slog.LevelInfo

			if status >= http.StatusInternalServerError {
				logLevel = slog.LevelError
			}

			findLogger(lw).Log(r.Context(), logLevel, "", "method", r.Method, "status", status, "url", r.URL.Path, "took", time.Since(start))
		}()

		next.ServeHTTP(lw, r)
	})
}

// recoverer is a middleware that recovers from panics and logs the error.
// The error stack trace is printed only when the application is in 'development' mode.
func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				findLogger(w).ErrorContext(r.Context(), "panic", "error", err, "method", r.Method, "url", r.URL.Path)

				if cmp.Or(os.Getenv("GO_ENV"), "development") == "development" {
					fmt.Fprintln(os.Stderr, err)
					os.Stderr.Write(debug.Stack())
				}

				Error(w, fmt.Errorf("%v", err), http.StatusInternalServerError)
			}
		}()

		next.ServeHTTP(w, r)
	})
}

func findLogger(w http.ResponseWriter) *slog.Logger {
	for cur := w; cur != nil; {
		if rw, ok := cur.(*response.Writer); ok && rw.Logger != nil {
			return rw.Logger
		}

		u, ok := cur.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		cur = u.Unwrap()
	}

	return slog.Default()
}
