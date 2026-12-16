package session

import "context"

// FromCtx returns the session from the context.
func FromCtx(ctx context.Context) *Session {
	return ctx.Value(ctxKey).(*Session)
}
