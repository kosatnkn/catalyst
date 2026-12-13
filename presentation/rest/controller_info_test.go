package rest

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// TestReadyLogsOnlyOnStateChange sends a sequence of probes to /readyz and checks the status code of each,
// and that the state is logged at Info or Warn only when it changes, and at Debug otherwise.
func TestReadyLogsOnlyOnStateChange(t *testing.T) {
	ctr, logger, readiness := newTestContainer()
	c := newInfoController(ctr)

	// one probe per step, in order, on the same controller
	steps := []struct {
		name       string
		ready      bool
		wantStatus int
		wantLevels []string
	}{
		{name: "first probe, ready", ready: true, wantStatus: http.StatusOK, wantLevels: []string{"info"}},
		{name: "still ready", ready: true, wantStatus: http.StatusOK, wantLevels: []string{"debug"}},
		{name: "becomes not ready", ready: false, wantStatus: http.StatusServiceUnavailable, wantLevels: []string{"warn"}},
		{name: "still not ready", ready: false, wantStatus: http.StatusServiceUnavailable, wantLevels: []string{"debug"}},
		{name: "recovers", ready: true, wantStatus: http.StatusOK, wantLevels: []string{"info"}},
	}

	for _, s := range steps {
		readiness.set(s.ready)

		rec := httptest.NewRecorder()
		ctx := newTestContext(rec, "/readyz")
		c.Ready(ctx)

		if rec.Code != s.wantStatus {
			t.Errorf("%s: status = %d, want %d", s.name, rec.Code, s.wantStatus)
		}
		if got := logger.levels(); !reflect.DeepEqual(got, s.wantLevels) {
			t.Errorf("%s: logged %v, want %v", s.name, got, s.wantLevels)
		}
	}
}

// TestReadyFirstProbeNotReady checks that a first probe that finds the service not ready returns 503,
// logs at Warn and reports the readiness snapshot in the body.
func TestReadyFirstProbeNotReady(t *testing.T) {
	ctr, logger, readiness := newTestContainer()
	c := newInfoController(ctr)
	readiness.set(false)

	rec := httptest.NewRecorder()
	c.Ready(newTestContext(rec, "/readyz"))

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if got := logger.levels(); !reflect.DeepEqual(got, []string{"warn"}) {
		t.Errorf("logged %v, want [warn]", got)
	}
	if body := rec.Body.String(); body != "not ready: [fake: false]" {
		t.Errorf("body = %q, want the not ready snapshot", body)
	}
}

// TestHealth checks that /healthz always returns 200 "ok".
func TestHealth(t *testing.T) {
	ctr, _, _ := newTestContainer()
	c := newInfoController(ctr)

	rec := httptest.NewRecorder()
	c.Health(newTestContext(rec, "/healthz"))

	if rec.Code != http.StatusOK || rec.Body.String() != "ok" {
		t.Errorf("Health() = %d %q, want 200 \"ok\"", rec.Code, rec.Body.String())
	}
}
