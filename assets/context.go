package assets

import (
	"context"
	"html/template"
)

type contextKey struct{}

// WithContext returns a copy of ctx carrying the asset Manager.
func WithContext(ctx context.Context, m *Manager) context.Context {
	return context.WithValue(ctx, contextKey{}, m)
}

// FromCtx returns the asset Manager stored in ctx, or nil if none is present.
func FromCtx(ctx context.Context) *Manager {
	if ctx == nil {
		return nil
	}

	m, _ := ctx.Value(contextKey{}).(*Manager)
	return m
}

// Path returns the fingerprinted path for name using the Manager in ctx.
// If no Manager is present in ctx or fingerprinting fails, it returns name.
func Path(ctx context.Context, name string) string {
	m := FromCtx(ctx)
	if m == nil {
		return name
	}

	return m.Path(name)
}

// PathFor returns the fingerprinted path for name using the Manager in ctx.
// If no Manager is present in ctx, it returns name and a nil error.
func PathFor(ctx context.Context, name string) (string, error) {
	m := FromCtx(ctx)
	if m == nil {
		return name, nil
	}

	return m.PathFor(name)
}

// ImportMap returns the rendered import map script tag using the Manager in ctx.
// If no Manager is present in ctx, it returns an empty string and a nil error.
func ImportMap(ctx context.Context) (template.HTML, error) {
	m := FromCtx(ctx)
	if m == nil {
		return "", nil
	}

	return m.ImportMap()
}
