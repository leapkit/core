package server

import (
	"context"
	"maps"
	"net/http"
	"sync"
)

const (
	valuerContextKey = "valuer"
)

// RequestValuer provides request-scoped key/value storage shared across
// middlewares and rendering engines.
type RequestValuer interface {
	Value(key string) any
	Values() map[string]any
	Set(key string, value any)
}

// Valuer returns the RequestValuer stored in ctx, or nil if none is present.
func Valuer(ctx context.Context) RequestValuer {
	if ctx == nil {
		return nil
	}

	vlr, ok := ctx.Value(valuerContextKey).(RequestValuer)
	if !ok {
		return nil
	}

	return vlr
}

// values is a map where we can store values for the request context
// these values will then be available for other components such as
// the render engine.
type valuer struct {
	data map[string]any
	moot sync.RWMutex
}

// Value returns the value for the key specified.
func (v *valuer) Value(key string) any {
	v.moot.RLock()
	defer v.moot.RUnlock()

	return v.data[key]
}

// Values returns a shallow copy of the values stored in the valuer.
func (v *valuer) Values() map[string]any {
	v.moot.RLock()
	defer v.moot.RUnlock()

	return maps.Clone(v.data)
}

// Set sets the value for the key specified.
func (v *valuer) Set(key string, value any) {
	v.moot.Lock()
	defer v.moot.Unlock()

	v.data[key] = value
}

// For each of the requests we want to have a valuer instance so
// that we can store values in the context that can be used by
// other components.
func setValuer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vlr := &valuer{
			data: map[string]any{
				// Adding base values that are useful for the handlers.
				"request":    r,
				"currentURL": r.URL.String(),
			},
		}

		r = r.WithContext(context.WithValue(r.Context(), valuerContextKey, vlr))
		next.ServeHTTP(w, r)
	})
}
