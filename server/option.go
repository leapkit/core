package server

import (
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"time"

	"go.leapkit.dev/core/assets"
	"go.leapkit.dev/core/server/session"
)

// Option for the server
type Option func(*mux)

// WithHost allows to specify the host to run the server at
// if not specified it defaults to 0.0.0.0
func WithHost(host string) Option {
	return func(s *mux) {
		s.host = host
	}
}

// WithPort allows to specify the port to run the server at
// when not specified it defaults to 3000
func WithPort(port string) Option {
	return func(s *mux) {
		s.port = port
	}
}

// WithSession allows to set the session within the application.
func WithSession(secret, name string, options ...session.Option) Option {
	sw := session.New(secret, name, options...)
	return func(m *mux) {
		m.Use(func(h http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w, r = sw.Register(w, r)

				h.ServeHTTP(w, r)
			})
		})
	}
}

// WithAssets allows to serve embedded assets from a given
// embedded filesystem at a specified serving path. It sets up
// three context values: "assetManager", "assetPath", and "importMap".
// These values can be used by other components to manage and serve
// assets efficiently.
func WithAssets(embedded fs.FS, servingPath string) Option {
	manager := assets.NewManager(embedded, servingPath)
	return func(m *mux) {
		m.Use(func(h http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// retrieving the valuer from the context
				vlr, ok := r.Context().Value(valuerContextKey).(interface {
					Set(string, any)
				})

				// setting values in the context valuer
				if ok {
					vlr.Set("assetManager", manager)
					vlr.Set("assetPath", manager.PathFor)
					vlr.Set("importMap", manager.ImportMap)
				}

				r = r.WithContext(assets.WithContext(r.Context(), manager))
				h.ServeHTTP(w, r)
			})
		})

		m.mux.Handle(
			fmt.Sprintf("GET %s/", path.Join(m.prefix, manager.HandlerPattern())),
			manager.Handler(),
		)
	}
}

func WithErrorMessage(status int, message string) Option {
	return func(m *mux) {
		m.errorMessages[status] = message
	}
}

// WithErrorHandler configures a custom error handler invoked by server.Error
// and server.Errorf for requests served by this server.
func WithErrorHandler(fn ErrorHandler) Option {
	return func(m *mux) {
		m.errorHandler = fn
	}
}

// WithTimeouts configures ReadTimeout, WriteTimeout, and IdleTimeout on the
// underlying http.Server used by ListenAndServe and Serve.
func WithTimeouts(read, write, idle time.Duration) Option {
	return func(m *mux) {
		m.readTimeout = read
		m.writeTimeout = write
		m.idleTimeout = idle
		m.timeoutsSet = true
	}
}

// WithShutdownTimeout configures the maximum duration ListenAndServe and Serve
// wait for active connections to drain when ctx is cancelled.
func WithShutdownTimeout(d time.Duration) Option {
	return func(m *mux) {
		m.shutdownTimeout = d
	}
}

// WithServices attaches the given Services container to the server's router
// so all registered services are available on every request context.
func WithServices(s *Services) Option {
	return func(m *mux) {
		if s != nil {
			s.Attach(m.router)
		}
	}
}

// WithLogger configures the logger used by the server's request logger,
// panic recoverer, and server.Error. When not set, slog.Default() is used.
func WithLogger(l *slog.Logger) Option {
	return func(m *mux) {
		m.logger = l
	}
}
