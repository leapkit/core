package server

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
)

type keyID uint64

var nextKeyID atomic.Uint64

// Key is a type-safe context key for values of type T.
// Keys should be created with NewKey so each key is distinct, even for the same type T.
type Key[T any] struct {
	id keyID
}

// NewKey returns a new, unique typed context key for values of type T.
func NewKey[T any]() Key[T] {
	return Key[T]{id: keyID(nextKeyID.Add(1))}
}

// With returns a copy of ctx with value associated with k.
// If ctx is nil, context.Background() is used.
func (k Key[T]) With(ctx context.Context, value T) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}

	return context.WithValue(ctx, k.id, value)
}

// Get retrieves the value associated with k from ctx.
// If the key is not present or ctx is nil, it returns the zero value of T and false.
func (k Key[T]) Get(ctx context.Context) (T, bool) {
	var zero T
	if ctx == nil {
		return zero, false
	}

	v, ok := ctx.Value(k.id).(T)
	return v, ok
}

// MustGet retrieves the value associated with k from ctx, panicking if not present.
func (k Key[T]) MustGet(ctx context.Context) T {
	v, ok := k.Get(ctx)
	if !ok {
		panic(fmt.Sprintf("server: context value of type %T not found", v))
	}

	return v
}

// Middleware returns an HTTP middleware that attaches value to each request's context under k.
func (k Key[T]) Middleware(value T) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(k.With(r.Context(), value)))
		})
	}
}

// Bind creates a Binding that attaches value under k to a context.
// Bindings can be grouped into Services and attached to both HTTP routers and
// plain contexts (for background workers, cron jobs, CLIs, and tests).
func (k Key[T]) Bind(value T) Binding {
	return func(ctx context.Context) context.Context {
		return k.With(ctx, value)
	}
}

// Binding attaches a single service or value to a context.
type Binding func(context.Context) context.Context

// Services holds a collection of context bindings that can be attached both to
// an HTTP Router (via middleware) and to a plain context.Context (for cron jobs,
// background workers, CLIs, and tests).
type Services struct {
	mu       sync.RWMutex
	bindings []Binding
}

// NewServices creates a new Services container with the given bindings.
func NewServices(bindings ...Binding) *Services {
	s := &Services{}
	s.Add(bindings...)
	return s
}

// Add appends one or more bindings to the container.
func (s *Services) Add(bindings ...Binding) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, b := range bindings {
		if b != nil {
			s.bindings = append(s.bindings, b)
		}
	}
}

// WithContext attaches all registered services to ctx and returns the resulting context.
// If ctx is nil, context.Background() is used.
func (s *Services) WithContext(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, b := range s.bindings {
		ctx = b(ctx)
	}

	return ctx
}

// Middleware returns a Middleware that attaches all registered services to each
// incoming request's context.
func (s *Services) Middleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(s.WithContext(r.Context())))
		})
	}
}

// Attach registers the services middleware on the given Router.
func (s *Services) Attach(r Router) {
	if r == nil {
		return
	}

	r.Use(s.Middleware())
}
