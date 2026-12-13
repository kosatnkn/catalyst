package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/kosatnkn/catalyst/v3/domain/entities"
)

// fakeTx runs fn directly, like a transaction that always commits.
// Like the real adapter, it returns a nil result whenever it fails.
type fakeTx struct {
	readinessFail bool
	// result, when set, replaces the result of fn (to test an unexpected result type)
	result any
}

// Identity returns the fake adapter identifier that the readiness calls are recorded under.
func (f *fakeTx) Identity() string { return "fake-db" }

// IsReadinessFail reports the configured readiness failure for any error.
func (f *fakeTx) IsReadinessFail(error) bool { return f.readinessFail }

// WrapInTx runs fn without a real transaction. It returns a nil result on failure, like the real adapter,
// and the configured result in place of fn's result when one is set.
func (f *fakeTx) WrapInTx(ctx context.Context, fn func(ctx context.Context) (any, error)) (any, error) {
	out, err := fn(ctx)
	if err != nil {
		return nil, err
	}
	if f.result != nil {
		return f.result, nil
	}
	return out, nil
}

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

// fakeRetriever returns the configured accounts or error, and records the last call.
type fakeRetriever struct {
	accounts []entities.Account
	err      error
	// last call
	filters map[string]any
	paging  map[string]uint32
}

// Get records the filters and paging it was called with and returns the configured accounts or error.
func (f *fakeRetriever) Get(_ context.Context, filters map[string]any, paging map[string]uint32) ([]entities.Account, error) {
	f.filters, f.paging = filters, paging
	return f.accounts, f.err
}

// fakePersister returns the account it was given with an ID, or the configured error.
type fakePersister struct {
	err     error
	created bool
}

// Create returns the given account with ID 42 and marks the persister as called,
// or returns the configured error without creating anything.
func (f *fakePersister) Create(_ context.Context, a entities.Account) (entities.Account, error) {
	if f.err != nil {
		return entities.Account{}, f.err
	}
	f.created = true
	a.ID = 42
	return a, nil
}

// Update does nothing, it is only here to satisfy boundary.AccountPersister.
func (f *fakePersister) Update(context.Context, entities.Account) error { return nil }

// Delete does nothing, it is only here to satisfy boundary.AccountPersister.
func (f *fakePersister) Delete(context.Context, uint32) error { return nil }

// TestCreateAccount checks every outcome of CreateAccount: success, an existing account, retriever and persister errors,
// a database readiness failure and an unexpected result type. A failure must return the zero account and never panic.
func TestCreateAccount(t *testing.T) {
	errDB := errors.New("connection refused")
	errPersist := errors.New("insert failed")

	tests := []struct {
		name      string
		tx        *fakeTx
		retriever *fakeRetriever
		persister *fakePersister
		// expectations
		wantErr      error // checked with errors.Is when set
		wantAnyErr   bool
		wantCreated  bool
		wantNotReady bool
	}{
		{
			name:        "creates a new account",
			tx:          &fakeTx{},
			retriever:   &fakeRetriever{},
			persister:   &fakePersister{},
			wantCreated: true,
		},
		{
			name:       "rejects an existing account",
			tx:         &fakeTx{},
			retriever:  &fakeRetriever{accounts: []entities.Account{{ID: 1, Owner: "alice"}}},
			persister:  &fakePersister{},
			wantAnyErr: true,
		},
		{
			name:      "returns the retriever error",
			tx:        &fakeTx{},
			retriever: &fakeRetriever{err: errDB},
			persister: &fakePersister{},
			wantErr:   errDB,
		},
		{
			name:      "returns the persister error",
			tx:        &fakeTx{},
			retriever: &fakeRetriever{},
			persister: &fakePersister{err: errPersist},
			wantErr:   errPersist,
		},
		{
			name:         "marks the db not ready on a readiness failure",
			tx:           &fakeTx{readinessFail: true},
			retriever:    &fakeRetriever{err: errDB},
			persister:    &fakePersister{},
			wantErr:      errDB,
			wantNotReady: true,
		},
		{
			name:       "rejects an unexpected result type",
			tx:         &fakeTx{result: "not an account"},
			retriever:  &fakeRetriever{},
			persister:  &fakePersister{},
			wantAnyErr: true,
			// the persister ran, but the use case must not hand back the bad result
			wantCreated: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ready := &fakeReadiness{}
			u := &AccountUseCases{tx: tc.tx, ready: ready, retriever: tc.retriever, persister: tc.persister}

			got, err := u.CreateAccount(context.Background(), entities.Account{Owner: "alice"})

			switch {
			case tc.wantErr != nil:
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("CreateAccount() error = %v, want %v", err, tc.wantErr)
				}
			case tc.wantAnyErr:
				if err == nil {
					t.Fatal("CreateAccount() expected an error, got nil")
				}
			default:
				if err != nil {
					t.Fatalf("CreateAccount() unexpected error: %v", err)
				}
				if got.ID != 42 || got.Owner != "alice" {
					t.Errorf("CreateAccount() = %+v, want the created account", got)
				}
			}
			if err != nil && got != (entities.Account{}) {
				t.Errorf("CreateAccount() returned %+v with an error, want the zero account", got)
			}

			if tc.persister.created != tc.wantCreated {
				t.Errorf("persister.Create called = %v, want %v", tc.persister.created, tc.wantCreated)
			}

			r, set := ready.calls["fake-db"]
			if set != tc.wantNotReady || (set && r) {
				t.Errorf("readiness calls = %v, want not ready = %v", ready.calls, tc.wantNotReady)
			}
		})
	}
}

// TestCreateAccountChecksForExistingOwner checks that CreateAccount looks up the owner with a single row page
// before creating the account.
func TestCreateAccountChecksForExistingOwner(t *testing.T) {
	retriever := &fakeRetriever{}
	u := &AccountUseCases{tx: &fakeTx{}, ready: &fakeReadiness{}, retriever: retriever, persister: &fakePersister{}}

	if _, err := u.CreateAccount(context.Background(), entities.Account{Owner: "alice"}); err != nil {
		t.Fatalf("CreateAccount() unexpected error: %v", err)
	}

	if retriever.filters["owner"] != "alice" {
		t.Errorf("retriever filters = %v, want owner = alice", retriever.filters)
	}
	if retriever.paging["page"] != 1 || retriever.paging["size"] != 1 {
		t.Errorf("retriever paging = %v, want page 1, size 1", retriever.paging)
	}
}

// TestGetAccounts checks that GetAccounts passes the filters and paging through to the retriever and returns its accounts.
func TestGetAccounts(t *testing.T) {
	want := []entities.Account{{ID: 1, Owner: "alice"}, {ID: 2, Owner: "bob"}}
	retriever := &fakeRetriever{accounts: want}
	u := &AccountUseCases{tx: &fakeTx{}, ready: &fakeReadiness{}, retriever: retriever, persister: &fakePersister{}}

	filters := map[string]any{"owner": "alice"}
	paging := map[string]uint32{"page": 2, "size": 5}
	got, err := u.GetAccounts(context.Background(), filters, paging)
	if err != nil {
		t.Fatalf("GetAccounts() unexpected error: %v", err)
	}

	if len(got) != len(want) {
		t.Fatalf("GetAccounts() = %v, want %v", got, want)
	}
	if retriever.filters["owner"] != "alice" || retriever.paging["page"] != 2 || retriever.paging["size"] != 5 {
		t.Errorf("retriever got filters %v and paging %v, want them passed through", retriever.filters, retriever.paging)
	}
}
