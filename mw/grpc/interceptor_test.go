package grpc

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/grpc"

	"github.com/manuelarte/logevent"
)

type testLogInterface struct {
	entries *[]string
}

func (l testLogInterface) Info(msg string, _ ...any) {
	*l.entries = append(*l.entries, "info:"+msg)
}

type testLogEvent struct {
	events *[]string
	value  string
}

func (e *testLogEvent) Log(_ context.Context, li testLogInterface) {
	*e.events = append(*e.events, "log:"+e.value)
	li.Info(e.value)
}

func TestUnaryServerInterceptorLogsAfterHandler(t *testing.T) {
	t.Parallel()

	got := make([]string, 0)
	li := testLogInterface{entries: &got}

	interceptor := UnaryServerInterceptor(testLogEvent{events: &got}, li)

	handler := func(ctx context.Context, req any) (any, error) {
		got = append(got, "handler")

		if err := logevent.UpdateLogEvent(ctx, func(e *testLogEvent) {
			e.value = "updated"
		}); err != nil {
			t.Fatalf("UpdateLogEvent() error = %v", err)
		}

		return "response", nil
	}

	_, err := interceptor(t.Context(), nil, &grpc.UnaryServerInfo{FullMethod: "/test"}, handler)
	if err != nil {
		t.Fatalf("interceptor() error = %v", err)
	}

	want := []string{"handler", "log:updated", "info:updated"}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d: %v", len(got), len(want), got)
	}

	for i, entry := range got {
		if entry != want[i] {
			t.Fatalf("got entry[%d]=%s, want %s", i, entry, want[i])
		}
	}
}

func TestUnaryServerInterceptorLogsAfterHandlerError(t *testing.T) {
	t.Parallel()

	events := make([]string, 0)
	li := testLogInterface{entries: &events}
	expectedErr := errors.New("handler error")

	interceptor := UnaryServerInterceptor(testLogEvent{events: &events}, li)

	handler := func(ctx context.Context, req any) (any, error) {
		events = append(events, "handler")

		if err := logevent.UpdateLogEvent(ctx, func(e *testLogEvent) {
			e.value = "error-update"
		}); err != nil {
			t.Fatalf("UpdateLogEvent() error = %v", err)
		}

		return nil, expectedErr
	}

	_, err := interceptor(t.Context(), nil, &grpc.UnaryServerInfo{FullMethod: "/test"}, handler)
	if !errors.Is(err, expectedErr) {
		t.Fatalf("interceptor() error = %v, want %v", err, expectedErr)
	}

	want := []string{"handler", "log:error-update", "info:error-update"}
	if len(events) != len(want) {
		t.Fatalf("got %d entries, want %d: %v", len(events), len(want), events)
	}

	for i, entry := range events {
		if entry != want[i] {
			t.Fatalf("got entry[%d]=%s, want %s", i, entry, want[i])
		}
	}
}

func TestUpdateLogEventReturnsErrorWithoutInterceptor(t *testing.T) {
	t.Parallel()

	err := logevent.UpdateLogEvent(t.Context(), func(*testLogEvent) {})

	if !errors.Is(err, logevent.ErrLogEventNotInitialized) {
		t.Fatalf("UpdateLogEvent() error = %v, want %v", err, logevent.ErrLogEventNotInitialized)
	}
}

func TestUnaryServerInterceptorFilters(t *testing.T) {
	t.Parallel()

	var events []string

	expectedErr := errors.New("handler error")
	interceptor := UnaryServerInterceptor(testLogEvent{events: &events}, testLogInterface{entries: &events},
		logevent.WithFilter(func(_ context.Context, e testLogEvent) logevent.FilterDecision {
			events = append(events, "filter:"+e.value)

			return e.value == "keep"
		}))

	for _, value := range []string{"skip", "keep"} {
		resp, err := interceptor(t.Context(), nil, &grpc.UnaryServerInfo{FullMethod: "/test"},
			func(ctx context.Context, _ any) (any, error) {
				if err := logevent.UpdateLogEvent(ctx, func(e *testLogEvent) {
					e.value = value
				}); err != nil {
					t.Fatalf("UpdateLogEvent() error = %v", err)
				}

				return "response", expectedErr
			})

		if resp != "response" || !errors.Is(err, expectedErr) {
			t.Fatalf("interceptor() = (%v, %v), want (response, %v)", resp, err, expectedErr)
		}
	}

	want := []string{"filter:skip", "filter:keep", "log:keep", "info:keep"}
	if !cmp.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

func TestUnaryServerInterceptorEachRequestGetsFreshInstance(t *testing.T) {
	t.Parallel()

	entries := make([]string, 0)
	li := testLogInterface{entries: &entries}
	pointers := make([]string, 0, 2)

	interceptor := UnaryServerInterceptor(testLogEvent{events: &entries}, li)

	handler := func(ctx context.Context, req any) (any, error) {
		if err := logevent.UpdateLogEvent(ctx, func(e *testLogEvent) {
			pointers = append(pointers, fmt.Sprintf("%p", e))
		}); err != nil {
			t.Fatalf("UpdateLogEvent() error = %v", err)
		}

		return "response", nil
	}

	interceptor(t.Context(), nil, &grpc.UnaryServerInfo{FullMethod: "/test1"}, handler)
	interceptor(t.Context(), nil, &grpc.UnaryServerInfo{FullMethod: "/test2"}, handler)

	if len(pointers) != 2 {
		t.Fatalf("captured pointers = %d, want 2", len(pointers))
	}

	if pointers[0] == pointers[1] {
		t.Fatalf("captured pointers should differ (fresh instance per request): first=%s second=%s", pointers[0], pointers[1])
	}
}
