// The filter example retains errors and slow tasks while skipping fast successes.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/manuelarte/logevent"
	"github.com/manuelarte/logevent/examples"
)

const (
	slowThreshold     = 200 * time.Millisecond
	fastDuration      = 50 * time.Millisecond
	slowDuration      = 300 * time.Millisecond
	fastErrorDuration = 10 * time.Millisecond
)

// It uses simulated durations and logs `slow-success`, `threshold-success`, and
// `fast-error`, while skipping `fast-success`. The filter accepts the event by value
// and keeps every error or task taking at least 200 milliseconds.
func main() {
	ctx := context.Background()
	logger := slog.Default()

	if err := run(ctx, logger); err != nil {
		logger.ErrorContext(ctx, "example failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	// Simulated completion data makes the filtering behavior reproducible.
	tasks := []examples.MyLogEvent{
		{TaskID: "fast-success", Elapsed: fastDuration},
		{TaskID: "slow-success", Elapsed: slowDuration},
		{TaskID: "threshold-success", Elapsed: slowThreshold},
		{TaskID: "fast-error", Elapsed: fastErrorDuration, Err: errors.New("simulated processing error")},
	}

	for _, task := range tasks {
		if err := processTask(ctx, logger, task); err != nil {
			return fmt.Errorf("process task %s: %w", task.TaskID, err)
		}
	}

	return nil
}

func processTask(ctx context.Context, logger *slog.Logger, task examples.MyLogEvent) error {
	ctx, finish := logevent.AddLogEventToContext[*slog.Logger](
		ctx,
		examples.MyLogEvent{TaskID: task.TaskID},
		logevent.WithFilter(func(_ context.Context, e examples.MyLogEvent) logevent.FilterDecision {
			return e.Err != nil || e.Elapsed >= slowThreshold
		}),
	)
	defer finish(logger)

	return logevent.UpdateLogEvent(ctx, func(e *examples.MyLogEvent) {
		e.Elapsed = task.Elapsed
		e.Err = task.Err
	})
}
