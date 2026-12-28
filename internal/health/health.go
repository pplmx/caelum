// Package health defines dependency readiness checks shared between transports
// and infrastructure adapters.
package health

import "context"

// Checker reports whether a dependency is ready to serve traffic.
type Checker interface {
	Check(context.Context) error
}

// CheckerFunc adapts a function to Checker.
type CheckerFunc func(context.Context) error

// Check invokes the wrapped function.
func (f CheckerFunc) Check(ctx context.Context) error {
	return f(ctx)
}
