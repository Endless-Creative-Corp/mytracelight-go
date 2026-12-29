package mytracelighttest

import (
	"context"
	"testing"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/stretchr/testify/assert"
)

type contextKey struct{}

func TestNewMyTraceLightFixture_Isolated(t *testing.T) {
	t.Parallel()

	f := NewFixture(t)

	assert.NotNil(t, f.Hub, "hub should not be nil")
	assert.NotNil(t, f.Client, "client should not be nil")
	assert.NotNil(t, f.Transport, "transport should not be nil")
	assert.NotSame(t, mytracelight.CurrentHub(), f.Hub, "isolated fixture hub should not be the global hub")
}

func TestNewMyTraceLightFixture_Global(t *testing.T) {
	f := NewFixture(t, WithGlobal())

	assert.Same(t, mytracelight.CurrentHub(), f.Hub, "global fixture hub should be the current hub")
	assert.NotNil(t, f.Client, "client should not be nil")
}

func TestNewMyTraceLightFixture_WithClientOptions_Tracing(t *testing.T) {
	t.Parallel()

	f := NewFixture(t, WithClientOptions(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
	}))

	span := mytracelight.StartTransaction(
		mytracelight.SetHubOnContext(t.Context(), f.Hub),
		"test-transaction",
	)
	span.Finish()
	f.Flush()

	events := f.Events()
	assert.Len(t, events, 1, "event count")
	assert.Equal(t, "transaction", events[0].Type, "event type")
}

func TestNewMyTraceLightFixture_WithClientOptions(t *testing.T) {
	t.Parallel()

	f := NewFixture(t,
		WithClientOptions(mytracelight.ClientOptions{
			Environment: "test-env",
		}),
	)

	f.Hub.CaptureMessage("hello")
	f.Flush()

	events := f.Events()
	assert.Len(t, events, 1, "event count")
	assert.Equal(t, "test-env", events[0].Environment, "environment")
}

func TestFixture_NewContext(t *testing.T) {
	t.Parallel()

	f := NewFixture(t)
	parent := context.WithValue(context.Background(), contextKey{}, "value")

	ctx := f.NewContext(parent)

	assert.Equal(t, "value", ctx.Value(contextKey{}), "context value")
	assert.Same(t, f.Hub, mytracelight.GetHubFromContext(ctx), "context hub")
}

func TestNewContext(t *testing.T) {
	t.Parallel()

	parent := context.WithValue(context.Background(), contextKey{}, "value")
	ctx := NewContext(parent, t)

	assert.Equal(t, "value", ctx.Value(contextKey{}), "context value")
	assert.NotNil(t, mytracelight.GetHubFromContext(ctx), "context hub")
}

func TestNewContext_NilParent(t *testing.T) {
	t.Parallel()

	ctx := NewContext(nil, t) // nolint: staticcheck // SA1012: passing nil context for the test

	assert.NotNil(t, mytracelight.GetHubFromContext(ctx), "context hub")
	assert.Nil(t, ctx.Value(contextKey{}), "context value")
}

func TestMyTraceLightFixture_Events_IncludesTransactions(t *testing.T) {
	t.Parallel()

	f := NewFixture(t, WithClientOptions(mytracelight.ClientOptions{
		EnableTracing:    true,
		TracesSampleRate: 1.0,
	}))
	ctx := mytracelight.SetHubOnContext(t.Context(), f.Hub)
	f.Hub.CaptureMessage("error event")
	span := mytracelight.StartTransaction(ctx, "test-tx")
	span.Finish()

	f.Flush()

	events := f.Events()
	assert.Len(t, events, 2, "event count")
	assert.Equal(t, "error event", events[0].Message, "event message")
	assert.Equal(t, "transaction", events[1].Type, "event type")
}

func TestMyTraceLightFixture_AssertEventCount(t *testing.T) {
	t.Parallel()

	f := NewFixture(t)
	f.Hub.CaptureMessage("one")
	f.Hub.CaptureMessage("two")

	f.AssertEventCount(2)
}

func TestMyTraceLightFixture_DiffEvents(t *testing.T) {
	t.Parallel()

	f := NewFixture(t)
	f.Hub.CaptureMessage("hello")

	want := []*mytracelight.Event{
		{Message: "hello", Level: mytracelight.LevelInfo},
	}
	if diff := f.DiffEvents(want); diff != "" {
		t.Errorf("DiffEvents mismatch (-want +got):\n%s", diff)
	}
}

func TestMyTraceLightFixture_DiffEvents_WithExtraOpts(t *testing.T) {
	t.Parallel()

	f := NewFixture(t)
	f.Hub.CaptureMessage("hello")

	want := []*mytracelight.Event{
		{Message: "hello"},
	}
	if diff := f.DiffEvents(want, cmpopts.IgnoreFields(mytracelight.Event{}, "Level")); diff != "" {
		t.Errorf("DiffEvents mismatch (-want +got):\n%s", diff)
	}
}

func TestMyTraceLightFixture_AssertHubIsolation_Pass(t *testing.T) {
	t.Parallel()

	f := NewFixture(t)
	requestHub := f.Hub.Clone()

	f.AssertHubIsolation(requestHub)
}

func TestMyTraceLightFixture_AssertHubIsolation_DetectsNil(t *testing.T) {
	t.Parallel()

	mock := &testing.T{}
	f := &Fixture{T: mock, Hub: mytracelight.CurrentHub().Clone()}
	f.AssertHubIsolation(nil)

	assert.True(t, mock.Failed(), "AssertHubIsolation should fail when requestHub is nil")
}

func TestMyTraceLightFixture_AssertHubIsolation_DetectsSameHub(t *testing.T) {
	t.Parallel()

	mock := &testing.T{}
	f := &Fixture{T: mock, Hub: mytracelight.CurrentHub().Clone()}

	f.AssertHubIsolation(f.Hub) // same pointer

	assert.True(t, mock.Failed(), "AssertHubIsolation should fail when requestHub is the same pointer")
}

func TestMyTraceLightFixture_AssertHubIsolation_DetectsScopeLeakage(t *testing.T) {
	t.Parallel()

	// Create a "bad clone" that shares the scope pointer.
	mock := &testing.T{}
	f := &Fixture{T: mock, Hub: mytracelight.CurrentHub().Clone()}
	badHub := mytracelight.NewHub(f.Hub.Client(), f.Hub.Scope())

	f.AssertHubIsolation(badHub)

	assert.True(t, mock.Failed(), "AssertHubIsolation should fail when scopes are shared (not cloned)")
}

func TestDefaultEventCmpOpts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a    *mytracelight.Event
		b    *mytracelight.Event
	}{
		{
			name: "ignores variable event fields",
			a: &mytracelight.Event{
				Message: "same",
				EventID: "aaa",
			},
			b: &mytracelight.Event{
				Message: "same",
				EventID: "bbb",
			},
		},
		{
			name: "ignores request env and equates empty collections",
			a: &mytracelight.Event{
				Message: "same",
				Request: &mytracelight.Request{Env: map[string]string{"A": "1"}},
				Tags:    nil,
			},
			b: &mytracelight.Event{
				Message: "same",
				Request: &mytracelight.Request{},
				Tags:    map[string]string{},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tt.a, tt.b, DefaultEventCmpOpts...); diff != "" {
				t.Errorf("DefaultEventCmpOpts mismatch (-a +b):\n%s", diff)
			}
		})
	}
}
