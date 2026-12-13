package rest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kosatnkn/catalyst/v3/infra"
)

// TestMain puts gin in test mode for every test in the package, then runs them.
func TestMain(m *testing.M) {
	// keep gin's debug output out of the test logs
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

// logEntry is a single message recorded by fakeLogger.
type logEntry struct {
	level string
	msg   string
}

// fakeLogger implements infra.Logger and records every message.
type fakeLogger struct {
	mu      sync.Mutex
	entries []logEntry
}

// add records a message at the given level.
func (l *fakeLogger) add(level, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, logEntry{level: level, msg: msg})
}

// levels returns the recorded log levels in order, then clears them.
func (l *fakeLogger) levels() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]string, 0, len(l.entries))
	for _, e := range l.entries {
		out = append(out, e.level)
	}
	l.entries = nil
	return out
}

// AddTraceID returns ctx unchanged.
func (l *fakeLogger) AddTraceID(ctx context.Context, _ string) context.Context { return ctx }

// AppendTracePoint returns ctx unchanged.
func (l *fakeLogger) AppendTracePoint(ctx context.Context, _ string) context.Context { return ctx }

// Error records the message at the error level.
func (l *fakeLogger) Error(_ context.Context, msg string) { l.add("error", msg) }

// Debug records the message at the debug level.
func (l *fakeLogger) Debug(_ context.Context, msg string) { l.add("debug", msg) }

// Info records the message at the info level.
func (l *fakeLogger) Info(_ context.Context, msg string) { l.add("info", msg) }

// Warn records the message at the warn level.
func (l *fakeLogger) Warn(_ context.Context, msg string) { l.add("warn", msg) }

// fakeReadiness implements infra.Readiness with a single switchable state.
type fakeReadiness struct {
	mu    sync.Mutex
	ready bool
}

// set switches the readiness state.
func (r *fakeReadiness) set(ready bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ready = ready
}

// SetReadiness switches the readiness state, whatever the component.
func (r *fakeReadiness) SetReadiness(_ string, ready bool) { r.set(ready) }

// Ready returns the current readiness state.
func (r *fakeReadiness) Ready() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ready
}

// RegisterCheckerFn does nothing, the state is switched by the test instead.
func (r *fakeReadiness) RegisterCheckerFn(string, func() (bool, error)) {}

// Snapshot returns the state of the single fake component.
func (r *fakeReadiness) Snapshot() map[string]bool { return map[string]bool{"fake": r.Ready()} }

// String returns the state of the single fake component, like the snapshot in the /readyz body.
func (r *fakeReadiness) String() string {
	if r.Ready() {
		return "fake: true"
	}
	return "fake: false"
}

// newTestContainer returns a container holding only the fakes the REST layer needs.
func newTestContainer() (*infra.Container, *fakeLogger, *fakeReadiness) {
	l, r := &fakeLogger{}, &fakeReadiness{}
	return &infra.Container{Logger: l, Readiness: r}, l, r
}

// newTestContext returns a gin context for a GET request to target, writing its response to rec.
func newTestContext(rec *httptest.ResponseRecorder, target string) *gin.Context {
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodGet, target, nil)
	return ctx
}

// newQueryContext returns a gin context for a GET request with the given raw query string.
func newQueryContext(rawQuery string) *gin.Context {
	return newTestContext(httptest.NewRecorder(), "/?"+rawQuery)
}
