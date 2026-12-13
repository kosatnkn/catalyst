package postgres

import (
	"errors"
	"math"
	"testing"

	"github.com/kosatnkn/catalyst/v3/persistence"
)

// TestWithPagination checks the LIMIT and OFFSET that withPagination adds, including a missing or zero page
// and a page large enough to overflow a uint32 offset.
func TestWithPagination(t *testing.T) {
	tests := []struct {
		name   string
		paging map[string]uint32
		want   string
	}{
		{name: "first page", paging: map[string]uint32{"page": 1, "size": 10}, want: "q LIMIT 10 OFFSET 0"},
		{name: "third page", paging: map[string]uint32{"page": 3, "size": 25}, want: "q LIMIT 25 OFFSET 50"},
		{name: "page 0 is treated as page 1", paging: map[string]uint32{"page": 0, "size": 10}, want: "q LIMIT 10 OFFSET 0"},
		{name: "missing page is treated as page 1", paging: map[string]uint32{"size": 10}, want: "q LIMIT 10 OFFSET 0"},
		{
			// (MaxUint32-1) * 100 does not fit in a uint32, the offset must not wrap around
			name:   "large page does not overflow the offset",
			paging: map[string]uint32{"page": math.MaxUint32, "size": 100},
			want:   "q LIMIT 100 OFFSET 429496729400",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := withPagination("q", tc.paging); got != tc.want {
				t.Errorf("withPagination() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestWithPaginationDoesNotChangePaging checks that withPagination does not write a default page into the caller's map.
func TestWithPaginationDoesNotChangePaging(t *testing.T) {
	paging := map[string]uint32{"size": 10}

	withPagination("q", paging)

	if _, ok := paging["page"]; ok || len(paging) != 1 {
		t.Errorf("withPagination changed the caller's paging map, got %v", paging)
	}
}

// TestAppendToQuery checks that appendToQuery adds a WHERE clause or joins onto an existing one,
// matches WHERE only as a whole word, and rejects joiners other than AND and OR.
func TestAppendToQuery(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		joiner  string
		part    string
		want    string
		wantErr bool
	}{
		{name: "no WHERE adds one", query: "SELECT * FROM t", joiner: "AND", part: "a = 1", want: "SELECT * FROM t WHERE a = 1"},
		{name: "existing WHERE is joined with AND", query: "SELECT * FROM t WHERE a = 1", joiner: "AND", part: "b = 2", want: "SELECT * FROM t WHERE a = 1 AND b = 2"},
		{name: "existing WHERE is joined with OR", query: "SELECT * FROM t WHERE a = 1", joiner: "OR", part: "b = 2", want: "SELECT * FROM t WHERE a = 1 OR b = 2"},
		{name: "lowercase where is detected", query: "SELECT * FROM t where a = 1", joiner: "AND", part: "b = 2", want: "SELECT * FROM t where a = 1 AND b = 2"},
		{name: "WHERE inside a word is not a WHERE", query: "SELECT nowhere FROM t", joiner: "AND", part: "a = 1", want: "SELECT nowhere FROM t WHERE a = 1"},
		{name: "unknown joiner is rejected", query: "SELECT * FROM t", joiner: "XOR", part: "a = 1", wantErr: true},
		{name: "lowercase joiner is rejected", query: "SELECT * FROM t", joiner: "and", part: "a = 1", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := appendToQuery(tc.query, tc.joiner, tc.part)
			if (err != nil) != tc.wantErr {
				t.Fatalf("appendToQuery() error = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("appendToQuery() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestCountQuery checks that countQuery wraps the query in a COUNT(*) subquery.
func TestCountQuery(t *testing.T) {
	want := "SELECT COUNT(*) AS c FROM (SELECT * FROM t) AS q"
	if got := countQuery("SELECT * FROM t"); got != want {
		t.Errorf("countQuery() = %q, want %q", got, want)
	}
}

// TestTo checks that to returns a value of the requested type and an error for any other type, including nil.
func TestTo(t *testing.T) {
	t.Run("matching type is returned", func(t *testing.T) {
		got, err := to[string]("hello", 0)
		if err != nil || got != "hello" {
			t.Errorf("to[string]() = %q, %v, want %q, nil", got, err, "hello")
		}
	})

	t.Run("mismatched type is an error with the zero value", func(t *testing.T) {
		got, err := to[int64]("not a number", 3)
		if err == nil {
			t.Fatal("to[int64]() expected an error, got nil")
		}
		if got != 0 {
			t.Errorf("to[int64]() = %d, want the zero value", got)
		}
	})

	t.Run("nil is an error", func(t *testing.T) {
		if _, err := to[string](nil, 0); err == nil {
			t.Error("to[string](nil) expected an error, got nil")
		}
	})
}

// fakeDB implements persistence.DatabaseAdapter for withDBReadinessCheck.
// Only Identity and IsReadinessFail are used, the embedded nil interface panics on anything else.
type fakeDB struct {
	persistence.DatabaseAdapter
	readinessFail bool
}

// Identity returns the fake adapter identifier that the readiness calls are recorded under.
func (f fakeDB) Identity() string { return "fake-db" }

// IsReadinessFail reports the configured readiness failure for any error.
func (f fakeDB) IsReadinessFail(error) bool { return f.readinessFail }

// fakeReadiness records SetReadiness calls.
type fakeReadiness struct {
	calls map[string]bool
}

// SetReadiness records the readiness state set for the component.
func (f *fakeReadiness) SetReadiness(component string, ready bool) {
	if f.calls == nil {
		f.calls = map[string]bool{}
	}
	f.calls[component] = ready
}

// TestWithDBReadinessCheck checks that withDBReadinessCheck always returns the error it was given,
// and marks the database not ready only when the error is a readiness failure.
func TestWithDBReadinessCheck(t *testing.T) {
	errDB := errors.New("connection refused")

	tests := []struct {
		name          string
		err           error
		readinessFail bool
		wantSet       bool
	}{
		{name: "no error leaves readiness alone", err: nil, readinessFail: true, wantSet: false},
		{name: "ordinary error leaves readiness alone", err: errDB, readinessFail: false, wantSet: false},
		{name: "readiness failure marks the db not ready", err: errDB, readinessFail: true, wantSet: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := &fakeReadiness{}

			got := withDBReadinessCheck(fakeDB{readinessFail: tc.readinessFail}, r, tc.err)

			if !errors.Is(got, tc.err) {
				t.Errorf("withDBReadinessCheck() = %v, want the input error %v", got, tc.err)
			}
			ready, set := r.calls["fake-db"]
			if set != tc.wantSet {
				t.Fatalf("SetReadiness called = %v, want %v", set, tc.wantSet)
			}
			if set && ready {
				t.Error("SetReadiness(fake-db, true), want false")
			}
		})
	}
}
