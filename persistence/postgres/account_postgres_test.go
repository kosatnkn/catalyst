package postgres

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	pgs "github.com/kosatnkn/catalyst-pkgs/persistence"
	"github.com/kosatnkn/catalyst/v3/domain/entities"
	"github.com/kosatnkn/catalyst/v3/persistence"
)

// fakeAdapter implements persistence.DatabaseAdapter for the account retriever and persister.
// It records the last query and params, and returns the configured result or error.
// The embedded nil interface panics on any method that is not overridden here.
type fakeAdapter struct {
	persistence.DatabaseAdapter
	result        []map[string]any
	err           error
	readinessFail bool
	// last call
	query  string
	params map[string]any
}

// Identity returns the fake adapter identifier that the readiness calls are recorded under.
func (f *fakeAdapter) Identity() string { return "fake-db" }

// IsReadinessFail reports the configured readiness failure for any error.
func (f *fakeAdapter) IsReadinessFail(error) bool { return f.readinessFail }

// Query records the query and params, then returns the configured result or error.
func (f *fakeAdapter) Query(_ context.Context, query string, params map[string]any) ([]map[string]any, error) {
	f.query, f.params = query, params
	return f.result, f.err
}

// TestAccountRetrieverGetQuery checks the SQL and named params that Get builds for each supported filter combination.
func TestAccountRetrieverGetQuery(t *testing.T) {
	paging := map[string]uint32{"page": 2, "size": 10}

	tests := []struct {
		name       string
		filters    map[string]any
		wantQuery  string
		wantParams map[string]any
	}{
		{
			name:       "no filters",
			filters:    map[string]any{},
			wantQuery:  "SELECT id, owner, currency, balance FROM account ORDER BY id LIMIT 10 OFFSET 10",
			wantParams: map[string]any{},
		},
		{
			name:       "owner",
			filters:    map[string]any{"owner": "alice"},
			wantQuery:  "SELECT id, owner, currency, balance FROM account WHERE owner = ?owner ORDER BY id LIMIT 10 OFFSET 10",
			wantParams: map[string]any{"owner": "alice"},
		},
		{
			// keys are sorted, so currency always comes first
			name:       "owner and currency",
			filters:    map[string]any{"owner": "alice", "currency": "USD"},
			wantQuery:  "SELECT id, owner, currency, balance FROM account WHERE currency = ?currency AND owner = ?owner ORDER BY id LIMIT 10 OFFSET 10",
			wantParams: map[string]any{"owner": "alice", "currency": "USD"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := &fakeAdapter{}
			r := NewAccountRetrieverPostgres(db, &fakeReadiness{})

			if _, err := r.Get(context.Background(), tc.filters, paging); err != nil {
				t.Fatalf("Get() unexpected error: %v", err)
			}
			if db.query != tc.wantQuery {
				t.Errorf("query = %q\nwant    %q", db.query, tc.wantQuery)
			}
			if !reflect.DeepEqual(db.params, tc.wantParams) {
				t.Errorf("params = %v, want %v", db.params, tc.wantParams)
			}
		})
	}
}

// TestAccountRetrieverGetRejectsBadFilters checks that Get rejects unknown filters and non string values
// before anything is sent to the database.
func TestAccountRetrieverGetRejectsBadFilters(t *testing.T) {
	tests := []struct {
		name    string
		filters map[string]any
	}{
		{name: "unknown filter", filters: map[string]any{"name": "alice"}},
		{name: "non string value", filters: map[string]any{"owner": float64(7)}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := &fakeAdapter{}
			r := NewAccountRetrieverPostgres(db, &fakeReadiness{})

			if _, err := r.Get(context.Background(), tc.filters, nil); err == nil {
				t.Fatal("Get() expected an error, got nil")
			}
			if db.query != "" {
				t.Errorf("Get() sent %q to the database, want no query", db.query)
			}
		})
	}
}

// TestAccountRetrieverGetMapsRows checks that Get maps the driver's value types (int64, string, float64) to accounts.
func TestAccountRetrieverGetMapsRows(t *testing.T) {
	db := &fakeAdapter{result: []map[string]any{
		{"id": int64(1), "owner": "alice", "currency": "USD", "balance": float64(10.5)},
		{"id": int64(2), "owner": "bob", "currency": "EUR", "balance": float64(0)},
	}}
	r := NewAccountRetrieverPostgres(db, &fakeReadiness{})

	got, err := r.Get(context.Background(), map[string]any{}, nil)
	if err != nil {
		t.Fatalf("Get() unexpected error: %v", err)
	}

	want := []entities.Account{
		{ID: 1, Owner: "alice", Currency: "USD", Balance: 10.5},
		{ID: 2, Owner: "bob", Currency: "EUR", Balance: 0},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Get() = %+v, want %+v", got, want)
	}
}

// TestAccountRetrieverMapResultErrors checks that mapResult rejects rows with a missing column,
// a wrong value type or an id that does not fit in an account id.
func TestAccountRetrieverMapResultErrors(t *testing.T) {
	valid := func() map[string]any {
		return map[string]any{"id": int64(1), "owner": "alice", "currency": "USD", "balance": float64(1)}
	}

	tests := []struct {
		name   string
		change func(row map[string]any)
	}{
		{name: "missing owner", change: func(row map[string]any) { delete(row, "owner") }},
		{name: "id as a string", change: func(row map[string]any) { row["id"] = "1" }},
		{name: "negative id", change: func(row map[string]any) { row["id"] = int64(-1) }},
		{name: "id too large", change: func(row map[string]any) { row["id"] = int64(1 << 32) }},
		{name: "balance as []byte (numeric column)", change: func(row map[string]any) { row["balance"] = []byte("1.00") }},
	}

	r := NewAccountRetrieverPostgres(&fakeAdapter{}, &fakeReadiness{})
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			row := valid()
			tc.change(row)

			if _, err := r.mapResult([]map[string]any{row}); err == nil {
				t.Error("mapResult() expected an error, got nil")
			}
		})
	}
}

// TestAccountRetrieverGetMarksNotReady checks that a database readiness failure from Get marks the database not ready.
func TestAccountRetrieverGetMarksNotReady(t *testing.T) {
	errDB := errors.New("connection refused")
	ready := &fakeReadiness{}
	r := NewAccountRetrieverPostgres(&fakeAdapter{err: errDB, readinessFail: true}, ready)

	if _, err := r.Get(context.Background(), map[string]any{}, nil); !errors.Is(err, errDB) {
		t.Fatalf("Get() error = %v, want %v", err, errDB)
	}
	if r, set := ready.calls["fake-db"]; !set || r {
		t.Errorf("readiness calls = %v, want fake-db not ready", ready.calls)
	}
}

// TestAccountPersisterCreate checks the insert that Create sends and that it returns the account with the new id.
func TestAccountPersisterCreate(t *testing.T) {
	db := &fakeAdapter{result: []map[string]any{{pgs.DatabaseAffectedRows: int64(1), pgs.DatabaseLastInsertID: int64(7)}}}
	p := NewAccountPersisterPostgres(db)

	got, err := p.Create(context.Background(), entities.Account{Owner: "alice", Currency: "USD", Balance: 5})
	if err != nil {
		t.Fatalf("Create() unexpected error: %v", err)
	}

	want := entities.Account{ID: 7, Owner: "alice", Currency: "USD", Balance: 5}
	if got != want {
		t.Errorf("Create() = %+v, want %+v", got, want)
	}
	if db.query != "INSERT INTO account (owner, currency, balance) VALUES (?owner, ?currency, ?balance) RETURNING id" {
		t.Errorf("query = %q", db.query)
	}
	wantParams := map[string]any{"owner": "alice", "currency": "USD", "balance": float32(5)}
	if !reflect.DeepEqual(db.params, wantParams) {
		t.Errorf("params = %v, want %v", db.params, wantParams)
	}
}

// TestAccountPersisterCreateErrors checks that Create fails on a database error, an empty result and an unusable id.
func TestAccountPersisterCreateErrors(t *testing.T) {
	errDB := errors.New("duplicate key value violates unique constraint")

	tests := []struct {
		name string
		db   *fakeAdapter
	}{
		{name: "database error", db: &fakeAdapter{err: errDB}},
		{name: "empty result", db: &fakeAdapter{result: []map[string]any{}}},
		{name: "nil id", db: &fakeAdapter{result: []map[string]any{{pgs.DatabaseLastInsertID: nil}}}},
		{name: "negative id", db: &fakeAdapter{result: []map[string]any{{pgs.DatabaseLastInsertID: int64(-1)}}}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NewAccountPersisterPostgres(tc.db).Create(context.Background(), entities.Account{Owner: "alice"})
			if err == nil {
				t.Fatal("Create() expected an error, got nil")
			}
			if tc.db.err != nil && !errors.Is(err, tc.db.err) {
				t.Errorf("Create() error = %v, want it to wrap %v", err, tc.db.err)
			}
			if got != (entities.Account{}) {
				t.Errorf("Create() = %+v with an error, want the zero account", got)
			}
		})
	}
}

// TestAccountPersisterUpdateAndDelete checks the queries Update and Delete send, and that they fail
// when no row was affected or the database returns an error.
func TestAccountPersisterUpdateAndDelete(t *testing.T) {
	affected := func(n int64) []map[string]any {
		return []map[string]any{{pgs.DatabaseAffectedRows: n, pgs.DatabaseLastInsertID: nil}}
	}
	errDB := errors.New("connection refused")
	account := entities.Account{ID: 3, Owner: "alice", Currency: "USD", Balance: 1}

	ops := []struct {
		name       string
		call       func(p *AccountPersisterPostgres) error
		wantQuery  string
		wantParams map[string]any
	}{
		{
			name:       "Update",
			call:       func(p *AccountPersisterPostgres) error { return p.Update(context.Background(), account) },
			wantQuery:  "UPDATE account SET owner = ?owner, currency = ?currency, balance = ?balance WHERE id = ?id",
			wantParams: map[string]any{"id": uint32(3), "owner": "alice", "currency": "USD", "balance": float32(1)},
		},
		{
			name:       "Delete",
			call:       func(p *AccountPersisterPostgres) error { return p.Delete(context.Background(), 3) },
			wantQuery:  "DELETE FROM account WHERE id = ?id",
			wantParams: map[string]any{"id": uint32(3)},
		},
	}

	for _, op := range ops {
		t.Run(op.name+"/one row", func(t *testing.T) {
			db := &fakeAdapter{result: affected(1)}
			if err := op.call(NewAccountPersisterPostgres(db)); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if db.query != op.wantQuery {
				t.Errorf("query = %q, want %q", db.query, op.wantQuery)
			}
			if !reflect.DeepEqual(db.params, op.wantParams) {
				t.Errorf("params = %v, want %v", db.params, op.wantParams)
			}
		})

		t.Run(op.name+"/not found", func(t *testing.T) {
			err := op.call(NewAccountPersisterPostgres(&fakeAdapter{result: affected(0)}))
			if err == nil || !strings.Contains(err.Error(), "not found") {
				t.Errorf("error = %v, want a not found error", err)
			}
		})

		t.Run(op.name+"/database error", func(t *testing.T) {
			err := op.call(NewAccountPersisterPostgres(&fakeAdapter{err: errDB}))
			if !errors.Is(err, errDB) {
				t.Errorf("error = %v, want it to wrap %v", err, errDB)
			}
		})
	}
}
