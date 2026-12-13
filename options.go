package logevent

import "context"

// Option configures the lifecycle of a log event of type T.
type Option[T any] func(*options[T])

type options[T any] struct {
	filters []func(context.Context, T) bool
}

// WithFilter adds a predicate evaluated against the completed event before logging.
// Returning true allows logging; returning false skips it. If multiple filters are
// provided, all must return true, and evaluation stops at the first false result.
// Without filters, events are always logged.
//
// Filters run once per event under its lock, including when the handler panics.
// They must not update the same event via UpdateLogEvent or retain or mutate
// reference-backed fields in the event. Shared filter state must be concurrency-safe.
// A skipped event is finalized and cannot be updated or logged later.
//
// WithFilter panics if filter is nil.
func WithFilter[T any](filter func(context.Context, T) bool) Option[T] {
	if filter == nil {
		panic("logevent: filter must not be nil")
	}

	return func(o *options[T]) {
		o.filters = append(o.filters, filter)
	}
}
