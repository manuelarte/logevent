package logevent

import "context"

// FilterDecision determines whether a completed log event is emitted.
// Its zero value is Skip.
type FilterDecision bool

const (
	// Skip prevents the event from being logged.
	Skip FilterDecision = false
	// Emit allows the event to be logged if all other filters also return Emit.
	Emit FilterDecision = true
)

// Option configures the lifecycle of a log event of type T.
type Option[T any] func(*options[T])

type options[T any] struct {
	filters []func(context.Context, T) FilterDecision
}

// WithFilter adds a predicate evaluated against the completed event before logging.
// Filters can return bool or FilterDecision: true or Emit allows logging, while
// false or Skip skips it. If multiple filters are provided, all must allow logging,
// and evaluation stops at the first rejection.
// Without filters, events are always logged.
//
// Filters run once per event under its lock, including when the handler panics.
// They must not update the same event via UpdateLogEvent or retain or mutate
// reference-backed fields in the event. Shared filter state must be concurrency-safe.
// A skipped event is finalized and cannot be updated or logged later.
//
// WithFilter panics if filter is nil.
func WithFilter[T any, D bool | FilterDecision](filter func(context.Context, T) D) Option[T] {
	if filter == nil {
		panic("logevent: filter must not be nil")
	}

	return func(o *options[T]) {
		o.filters = append(o.filters, func(ctx context.Context, event T) FilterDecision {
			return FilterDecision(filter(ctx, event))
		})
	}
}
