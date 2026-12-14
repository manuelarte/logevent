package logevent

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestHandleWithLogEventFilters(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		results []FilterDecision
		want    []string
	}{
		"no filters": {
			want: []string{"handler", "log:updated", "info:updated"},
		},
		"accepted": {
			results: []FilterDecision{Emit},
			want:    []string{"handler", "filter", "log:updated", "info:updated"},
		},
		"rejected": {
			results: []FilterDecision{Skip},
			want:    []string{"handler", "filter"},
		},
		"zero value skips": {
			results: make([]FilterDecision, 1),
			want:    []string{"handler", "filter"},
		},
		"all accepted": {
			results: []FilterDecision{Emit, Emit},
			want:    []string{"handler", "filter", "filter", "log:updated", "info:updated"},
		},
		"second rejected": {
			results: []FilterDecision{Emit, Skip},
			want:    []string{"handler", "filter", "filter"},
		},
		"short circuit": {
			results: []FilterDecision{Skip, Emit},
			want:    []string{"handler", "filter"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var events []string

			opts := make([]Option[testLogEvent], 0, len(tt.results))
			for _, result := range tt.results {
				opts = append(opts, WithFilter(func(_ context.Context, e testLogEvent) FilterDecision {
					if e.value != "updated" {
						t.Errorf("filter value = %q, want updated", e.value)
					}

					events = append(events, "filter")

					return result
				}))
			}

			HandleWithLogEvent(t.Context(), testLogEvent{events: &events}, testLogInterface{entries: &events},
				func(ctx context.Context) {
					events = append(events, "handler")

					if err := UpdateLogEvent(ctx, func(e *testLogEvent) {
						e.value = "updated"
					}); err != nil {
						t.Fatalf("UpdateLogEvent() error = %v", err)
					}
				}, opts...)

			if !cmp.Equal(events, tt.want) {
				t.Fatalf("events = %v, want %v", events, tt.want)
			}
		})
	}
}

func TestFilterReceivesCanceledContext(t *testing.T) {
	t.Parallel()

	var events []string

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	HandleWithLogEvent(ctx, testLogEvent{events: &events}, testLogInterface{entries: &events},
		func(context.Context) {
			cancel()
		},
		WithFilter(func(ctx context.Context, _ testLogEvent) FilterDecision {
			if err := ctx.Err(); !errors.Is(err, context.Canceled) {
				t.Errorf("filter context error = %v, want context.Canceled", err)
			}

			return Skip
		}))
}

func TestBooleanFilterWithDecisionFilter(t *testing.T) {
	t.Parallel()

	for _, accepted := range []bool{true, false} {
		name := "rejected"
		if accepted {
			name = "accepted"
		}

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var events []string

			HandleWithLogEvent(t.Context(), testLogEvent{events: &events}, testLogInterface{entries: &events},
				func(ctx context.Context) {
					if err := UpdateLogEvent(ctx, func(e *testLogEvent) {
						e.value = "updated"
					}); err != nil {
						t.Fatalf("UpdateLogEvent() error = %v", err)
					}
				},
				WithFilter(func(_ context.Context, e testLogEvent) bool {
					if e.value != "updated" {
						t.Errorf("filter value = %q, want updated", e.value)
					}

					events = append(events, "bool-filter")

					return accepted
				}),
				WithFilter(func(_ context.Context, _ testLogEvent) FilterDecision {
					events = append(events, "decision-filter")

					return Emit
				}))

			want := []string{"bool-filter"}
			if accepted {
				want = append(want, "decision-filter", "log:updated", "info:updated")
			}

			if !cmp.Equal(events, want) {
				t.Fatalf("events = %v, want %v", events, want)
			}
		})
	}
}

func TestFilteredEventFinalizesOnce(t *testing.T) {
	t.Parallel()

	for _, decision := range []FilterDecision{Emit, Skip} {
		name := "rejected"
		if decision == Emit {
			name = "accepted"
		}

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var events []string

			calls := 0
			ctx, finish := AddLogEventToContext[testLogInterface](t.Context(), testLogEvent{events: &events},
				WithFilter(func(_ context.Context, _ testLogEvent) FilterDecision {
					calls++

					return decision
				}))

			var wg sync.WaitGroup

			const numCalls = 10

			for range numCalls {
				wg.Go(func() {
					finish(testLogInterface{entries: &events})
				})
			}

			wg.Wait()

			if calls != 1 {
				t.Fatalf("filter calls = %d, want 1", calls)
			}

			want := []string(nil)
			if decision == Emit {
				want = []string{"log:", "info:"}
			}

			if !cmp.Equal(events, want) {
				t.Fatalf("events = %v, want %v", events, want)
			}

			err := UpdateLogEvent(ctx, func(*testLogEvent) {
				t.Error("update callback called after finalization")
			})
			if !errors.Is(err, ErrUpdatingLoggedEvent) {
				t.Fatalf("UpdateLogEvent() error = %v, want %v", err, ErrUpdatingLoggedEvent)
			}
		})
	}
}

func TestHandleWithLogEventFiltersAfterPanic(t *testing.T) {
	t.Parallel()

	var events []string

	const panicValue = "handler panic"

	defer func() {
		if got := recover(); got != panicValue {
			t.Fatalf("recover() = %v, want %v", got, panicValue)
		}

		want := []string{"filter:updated"}
		if !cmp.Equal(events, want) {
			t.Fatalf("events = %v, want %v", events, want)
		}
	}()

	HandleWithLogEvent(t.Context(), testLogEvent{events: &events}, testLogInterface{entries: &events},
		func(ctx context.Context) {
			if err := UpdateLogEvent(ctx, func(e *testLogEvent) {
				e.value = "updated"
			}); err != nil {
				t.Fatalf("UpdateLogEvent() error = %v", err)
			}

			panic(panicValue)
		},
		WithFilter(func(_ context.Context, e testLogEvent) FilterDecision {
			events = append(events, "filter:"+e.value)

			return Skip
		}))
}

func TestFilterPanicFinalizesEvent(t *testing.T) {
	t.Parallel()

	var events []string

	const panicValue = "filter panic"

	calls := 0
	ctx, finish := AddLogEventToContext[testLogInterface](t.Context(), testLogEvent{events: &events},
		WithFilter(func(_ context.Context, _ testLogEvent) FilterDecision {
			calls++

			panic(panicValue)
		}))

	func() {
		defer func() {
			if got := recover(); got != panicValue {
				t.Fatalf("recover() = %v, want %v", got, panicValue)
			}
		}()

		finish(testLogInterface{entries: &events})
	}()

	finish(testLogInterface{entries: &events})

	if calls != 1 || len(events) != 0 {
		t.Fatalf("filter calls = %d, events = %v, want one call and no logs", calls, events)
	}

	if err := UpdateLogEvent(ctx, func(*testLogEvent) {}); !errors.Is(err, ErrUpdatingLoggedEvent) {
		t.Fatalf("UpdateLogEvent() error = %v, want %v", err, ErrUpdatingLoggedEvent)
	}
}

func TestWithFilterRejectsNil(t *testing.T) {
	t.Parallel()

	tests := map[string]func(){
		"decision": func() { WithFilter[testLogEvent, FilterDecision](nil) },
		"bool":     func() { WithFilter[testLogEvent, bool](nil) },
	}
	for name, call := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			defer func() {
				if recover() == nil {
					t.Fatal("WithFilter(nil) did not panic")
				}
			}()

			call()
		})
	}
}
