// Package server provides HTTP server functionality with routing capabilities,
// middleware support, and session management built on top of standard Go net/http.
// It offers a simple API for building web applications with clean routing,
// middleware chains, and error handling.
package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"slices"
	"time"

	"go.leapkit.dev/core/server/internal/response"
)

const (
	defaultReadHeaderTimeout = 10 * time.Second
	defaultReadTimeout       = 30 * time.Second
	defaultWriteTimeout      = 30 * time.Second
	defaultIdleTimeout       = 120 * time.Second
	defaultShutdownTimeout   = 10 * time.Second
)

// defaultCatchAllHandler to log and return a 404 for all routes except the root route.
var defaultCatchAllHandler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/" {
		return
	}

	Error(w, fmt.Errorf("404 page not found"), http.StatusNotFound)
})

// Server is the root HTTP server that embeds a router group with middleware,
// host/port configuration, and lifecycle management.
type Server struct {
	*router

	host string
	port string

	errorHandler    ErrorHandler
	errorMessages   map[int]string
	logger          *slog.Logger
	timeoutsSet     bool
	readTimeout     time.Duration
	writeTimeout    time.Duration
	idleTimeout     time.Duration
	shutdownTimeout time.Duration
}

// New creates a new Server with the given options and default middleware.
func New(options ...Option) *Server {
	ss := &Server{
		router: &router{
			prefix:     "",
			mux:        http.NewServeMux(),
			middleware: slices.Clone(baseMiddleware),
			rootSet:    new(bool),
		},

		host:          "0.0.0.0",
		port:          "3000",
		errorMessages: maps.Clone(errorMessageMap),
	}

	for _, option := range options {
		option(ss)
	}

	return ss
}

func (s *Server) Router() Router {
	return s.router
}

func (s *Server) Handler() http.Handler {
	// if no catch-all or root route has been set
	// we use the default one
	if s.rootSet == nil || !*s.rootSet {
		s.Handle("/", defaultCatchAllHandler)
	}

	return s
}

func (s *Server) Addr() string {
	return s.host + ":" + s.port
}

// ServeHTTP wraps the response writer with request/error-handler metadata and
// dispatches the request to the underlying ServeMux.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	rw := &response.Writer{
		ResponseWriter: w,
		Request:        r,
		OnError:        s.errorHandler,
		ErrorMessages:  s.errorMessages,
		Logger:         s.logger,
	}

	s.router.mux.ServeHTTP(rw, r)
}

// HTTPServer builds an *http.Server configured with the server's address,
// handler, and timeouts.
func (s *Server) HTTPServer() *http.Server {
	readTimeout := defaultReadTimeout
	writeTimeout := defaultWriteTimeout
	idleTimeout := defaultIdleTimeout
	if s.timeoutsSet {
		readTimeout = s.readTimeout
		writeTimeout = s.writeTimeout
		idleTimeout = s.idleTimeout
	}

	return &http.Server{
		Addr:              s.Addr(),
		Handler:           s.Handler(),
		ReadHeaderTimeout: defaultReadHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// ListenAndServe listens on s.Addr() and serves HTTP requests until ctx is
// cancelled or the server encounters an error. When ctx is cancelled, it
// performs a graceful shutdown waiting up to the configured shutdown timeout
// and returns nil on clean shutdown.
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.Addr())
	if err != nil {
		return err
	}

	return s.Serve(ctx, ln)
}

// Serve accepts incoming connections on ln and serves HTTP requests until ctx
// is cancelled or the server encounters an error. When ctx is cancelled, it
// performs a graceful shutdown and returns nil on clean shutdown.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	if ctx == nil {
		ctx = context.Background()
	}

	srv := s.HTTPServer()
	errCh := make(chan error, 1)
	go func() {
		err := srv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		timeout := s.shutdownTimeout
		if timeout <= 0 {
			timeout = defaultShutdownTimeout
		}

		shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}

		return <-errCh
	}
}
