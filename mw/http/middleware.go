// Package http provides HTTP middleware for the logevent package.
package http

import (
	"context"
	"net/http"

	"github.com/manuelarte/logevent"
)

// AddLogEventMiddleware returns a middleware that adds a request-scoped logger to the context.
//
// Parameters:
//   - t: The log event struct template that will be copied for each request and logged
//     after the request is served. Must be a type whose pointer implements logevent.LogEvent.
//   - logger: The logger instance used when emitting the final log entry.
//
// The middleware wraps each request, creates a per-request copy of the log event, stores it
// in the context, and logs it after the handler completes. Handlers can update the log event
// using UpdateLogEvent during request processing.
// Options such as logevent.WithFilter control whether the completed event is emitted.
//
// Example:
//
//	type RequestLog struct {
//		Method   string
//		Path     string
//		Status   int
//		Duration time.Duration
//	}
//
//	func (l RequestLog) Log(ctx context.Context, li *slog.Logger) {
//		li.InfoContext(ctx, "request completed", slog.String("method", l.Method), slog.Int("status", l.Status))
//	}
//
//	handler := AddLogEventMiddleware(RequestLog{}, slog.Default())(nextHandler)
func AddLogEventMiddleware[L logevent.Logger, T any, PT logevent.PtrLogEvent[L, T]](
	t T,
	logger L,
	opts ...logevent.Option[T],
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			logevent.HandleWithLogEvent[L, T, PT](r.Context(), t, logger, func(ctx context.Context) {
				r = r.WithContext(ctx)
				next.ServeHTTP(w, r)
			}, opts...)
		})
	}
}
