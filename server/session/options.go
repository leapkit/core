package session

import "net/http"

// Option for the session middleware
type Option func(*Store)

// Set the domain for the application session
// This is useful when you want to share the session
// between subdomains.
func WithDomain(domain string) Option {
	return func(store *Store) {
		store.Options.Domain = domain
	}
}

// WithSecure value for the Secure flag on the session cookie.
func WithSecure(secure bool) Option {
	return func(store *Store) {
		store.Options.Secure = secure
	}
}

// WithSameSite value for the SameSite option on the session cookie.
func WithSameSite(sameSite http.SameSite) Option {
	return func(store *Store) {
		store.Options.SameSite = sameSite
	}
}

func WithPath(path string) Option {
	return func(store *Store) {
		store.Options.Path = path
	}
}

// WithMaxAge sets the maximum age for the session cookie.
// A negative value means that the cookie is deleted when the browser is closed.
func WithMaxAge(maxAge int) Option {
	return func(store *Store) {
		store.Options.MaxAge = maxAge
	}
}

// WithHTTPOnly sets the HttpOnly flag on the session cookie.
func WithHTTPOnly(httpOnly bool) Option {
	return func(store *Store) {
		store.Options.HttpOnly = httpOnly
	}
}

// WithSecureFlag sets the Secure flag on the session cookie.
//
// Deprecated: use WithSecure instead.
func WithSecureFlag(secure bool) Option {
	return WithSecure(secure)
}
