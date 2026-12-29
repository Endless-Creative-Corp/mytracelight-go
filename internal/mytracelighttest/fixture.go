// Package mytracelighttest provides test fixtures for the MyTraceLight Go SDK.
//
// Fixture bundles a Hub, Client, and MockTransport with assertion helpers,
// eliminating boilerplate across integration and unit tests.
//
// Isolated mode (default) creates a cloned hub safe for parallel tests.
// Global mode (WithGlobal) calls mytracelight.Init for middleware tests that read
// from mytracelight.CurrentHub.
package mytracelighttest

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/Endless-Creative-Corp/mytracelight-go"
	"github.com/Endless-Creative-Corp/mytracelight-go/internal/testutils"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

const testDsn = "https://whatever@mytracelight.my.id/1337"

// DefaultEventCmpOpts are [cmp.Options] for comparing [mytracelight.Event] values.
// They ignore fields that vary between runs (IDs, timestamps, server metadata)
// and all unexported fields.
var DefaultEventCmpOpts = cmp.Options{
	cmpopts.IgnoreFields(mytracelight.Event{},
		"Contexts",
		"EventID",
		"Modules",
		"Platform",
		"Release",
		"Sdk",
		"ServerName",
		"Timestamp",
	),
	cmpopts.IgnoreFields(mytracelight.Request{}, "Env"),
	cmpopts.IgnoreUnexported(mytracelight.Event{}),
	cmpopts.EquateEmpty(),
}

// Option configures a [Fixture].
type Option func(*config)

type config struct {
	opts   mytracelight.ClientOptions
	global bool
}

// WithGlobal makes the fixture call [mytracelight.Init] to set the global hub
// instead of creating an isolated hub. Use this for middleware tests where
// the middleware reads from [mytracelight.CurrentHub].
//
// Tests using global mode must not run in parallel.
func WithGlobal() Option {
	return func(c *config) {
		c.global = true
	}
}

// WithClientOptions sets the [mytracelight.ClientOptions] for the fixture.
// Transport is always overridden to use the fixture's mock transport. If Dsn is
// empty, the fixture sets a placeholder test DSN.
func WithClientOptions(opts mytracelight.ClientOptions) Option {
	return func(c *config) {
		c.opts = opts
	}
}

// Fixture provides an isolated MyTraceLight environment for testing.
// It bundles a Hub, Client, and MockTransport with assertion helpers.
type Fixture struct {
	// T is the test context.
	T testing.TB

	// Hub is the fixture's hub. In global mode this is [mytracelight.CurrentHub].
	// In isolated mode this is a clone with its own client.
	Hub *mytracelight.Hub

	// Client is the fixture's client, configured with the MockTransport.
	Client *mytracelight.Client

	// Transport captures all events sent through the client.
	Transport *mytracelight.MockTransport

	// useSynctest indicates the fixture is running inside a synctest bubble.
	useSynctest bool
}

// Run creates a [Fixture] inside a [synctest.Test] bubble and calls fn
// with it. All background goroutines (batch processors) use fake time, so
// [Fixture.Flush] completes instantly. This is the preferred way to
// create fixtures.
//
// For the rare case where synctest is incompatible (e.g. third-party code that
// leaks goroutines), use [NewFixture] directly.
func Run(t *testing.T, fn func(t *testing.T, f *Fixture), opts ...Option) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, true, opts...)
		fn(t, f)
	})
}

// NewFixture creates a new test fixture without a synctest bubble.
// Prefer [Run] for most tests; use this only when synctest is incompatible.
func NewFixture(t testing.TB, opts ...Option) *Fixture {
	t.Helper()
	return newFixture(t, false, opts...)
}

// NewContext creates a context backed by a new [Fixture] without a synctest
// bubble. If parent is nil, [context.Background] is used.
func NewContext(parent context.Context, t testing.TB, opts ...Option) context.Context {
	t.Helper()
	return NewFixture(t, opts...).NewContext(parent)
}

func newFixture(t testing.TB, useSynctest bool, opts ...Option) *Fixture {
	t.Helper()

	cfg := &config{}
	for _, opt := range opts {
		opt(cfg)
	}

	transport := &mytracelight.MockTransport{}
	cfg.opts.Transport = transport

	if cfg.opts.Dsn == "" {
		cfg.opts.Dsn = testDsn
	}

	f := &Fixture{
		T:           t,
		Transport:   transport,
		useSynctest: useSynctest,
	}

	if cfg.global {
		if err := mytracelight.Init(cfg.opts); err != nil {
			t.Fatal(err)
		}
		f.Hub = mytracelight.CurrentHub()
		f.Client = f.Hub.Client()
	} else {
		client, err := mytracelight.NewClient(cfg.opts)
		if err != nil {
			t.Fatal(err)
		}
		hub := mytracelight.CurrentHub().Clone()
		hub.BindClient(client)
		f.Hub = hub
		f.Client = client
	}

	// Ensure background goroutines (batch processors) are stopped when the test finishes.
	// This is required for synctest bubbles which will panic if blocked goroutines remain
	// after the bubble's root goroutine exits.
	t.Cleanup(func() { f.Client.Close() })

	return f
}

// Flush flushes the fixture's client.
//
// Inside a [Run] bubble it calls [synctest.Wait] first to let all background
// goroutines settle, then flushes under fake time (completing instantly).
// Outside a bubble it awaits for a real Flush.
func (f *Fixture) Flush() {
	f.T.Helper()
	if f.useSynctest {
		synctest.Wait()
	}
	if ok := f.Client.Flush(testutils.FlushTimeout()); !ok {
		f.T.Error("Fixture: client flush timed out")
	}
}

// NewContext returns parent with the fixture's hub attached. If parent is nil,
// [context.Background] is used.
func (f *Fixture) NewContext(parent context.Context) context.Context {
	if parent == nil {
		parent = context.Background()
	}
	return mytracelight.SetHubOnContext(parent, f.Hub)
}

// Events returns all captured events, including transactions.
//
// TODO: Add typed helper views (errors, transactions, logs, metrics,
// check-ins) when the telemetry processor path is enabled in tests.
func (f *Fixture) Events() []*mytracelight.Event {
	return f.Transport.Events()
}

// AssertEventCount flushes and asserts the number of captured events.
func (f *Fixture) AssertEventCount(want int) {
	f.T.Helper()
	f.assertCount("event", want)
}

func (f *Fixture) assertCount(kind string, want int) {
	f.T.Helper()
	f.Flush()
	if got := len(f.Events()); got != want {
		f.T.Errorf("%s count: got %d, want %d", kind, got, want)
	}
}

// DiffEvents flushes and returns a [cmp.Diff] of captured events
// against want. Uses [DefaultEventCmpOpts] merged with any additional opts.
// Returns "" when events match.
func (f *Fixture) DiffEvents(want []*mytracelight.Event, opts ...cmp.Option) string {
	f.T.Helper()
	f.Flush()
	combined := make(cmp.Options, 0, len(DefaultEventCmpOpts)+len(opts))
	combined = append(combined, DefaultEventCmpOpts...)
	for _, o := range opts {
		combined = append(combined, o)
	}
	return cmp.Diff(want, f.Events(), combined...)
}

// AssertHubIsolation verifies that requestHub is a distinct clone from the
// fixture's hub, confirming the middleware properly cloned the hub per request.
func (f *Fixture) AssertHubIsolation(requestHub *mytracelight.Hub) {
	f.T.Helper()

	if requestHub == nil {
		f.T.Error("request hub is nil")
		return
	}
	if requestHub == f.Hub {
		f.T.Error("request hub is the same instance as the fixture hub")
		return
	}

	const sentinel = "_mytracelighttest_isolation_probe"
	f.Hub.Scope().SetTag(sentinel, "leaked")
	defer f.Hub.Scope().RemoveTag(sentinel)

	// Apply the request scope to a probe event to read its tags.
	probe := &mytracelight.Event{}
	applied := requestHub.Scope().ApplyToEvent(probe, nil, nil)
	if applied == nil {
		f.T.Error("event dropped by event processor")
		return
	}
	if _, ok := applied.Tags[sentinel]; ok {
		f.T.Error("scope mutation leaked into request hub; scopes are not independent")
	}
}
