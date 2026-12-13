package postgres

import (
	"context"
	"fmt"
	"math"

	pgs "github.com/kosatnkn/catalyst-pkgs/persistence"
	"github.com/kosatnkn/catalyst/v3/domain/entities"
	"github.com/kosatnkn/catalyst/v3/persistence"
)

type AccountPersisterPostgres struct {
	db persistence.DatabaseAdapter
}

// NewAccountPersisterPostgres creates a new instance.
func NewAccountPersisterPostgres(adapter persistence.DatabaseAdapter) *AccountPersisterPostgres {
	return &AccountPersisterPostgres{
		db: adapter,
	}
}

// Create creates a new account and returns it with the id assigned by the database.
//
// NOTE: when called inside `WrapInTx` the insert runs in that transaction, because the adapter reads it from ctx.
func (p *AccountPersisterPostgres) Create(ctx context.Context, account entities.Account) (entities.Account, error) {
	query := `INSERT INTO account (owner, currency, balance) VALUES (?owner, ?currency, ?balance) RETURNING id`
	params := map[string]any{
		"owner":    account.Owner,
		"currency": account.Currency,
		"balance":  account.Balance,
	}

	result, err := p.db.Query(ctx, query, params)
	if err != nil {
		return entities.Account{}, fmt.Errorf("postgres, Create: %w", err)
	}
	if len(result) == 0 {
		return entities.Account{}, fmt.Errorf("postgres, Create: no result returned for the insert")
	}

	// the adapter returns the value of `RETURNING id` as the last insert id
	id, err := to[int64](result[0][pgs.DatabaseLastInsertID], 0)
	if err != nil {
		return entities.Account{}, fmt.Errorf("postgres, Create: %w", err)
	}
	if id < 0 || id > math.MaxUint32 {
		return entities.Account{}, fmt.Errorf("postgres, Create: id %d does not fit in an account id", id)
	}

	account.ID = uint32(id)
	return account, nil
}

// Update updates an existing account. It returns an error when no account has the given id.
func (p *AccountPersisterPostgres) Update(ctx context.Context, account entities.Account) error {
	query := `UPDATE account SET owner = ?owner, currency = ?currency, balance = ?balance WHERE id = ?id`
	params := map[string]any{
		"id":       account.ID,
		"owner":    account.Owner,
		"currency": account.Currency,
		"balance":  account.Balance,
	}

	result, err := p.db.Query(ctx, query, params)
	if err != nil {
		return fmt.Errorf("postgres, Update: %w", err)
	}

	return expectAffected("Update", result, account.ID)
}

// Delete deletes an existing account identified by the id. It returns an error when no account has the given id.
func (p *AccountPersisterPostgres) Delete(ctx context.Context, id uint32) error {
	query := `DELETE FROM account WHERE id = ?id`
	params := map[string]any{
		"id": id,
	}

	result, err := p.db.Query(ctx, query, params)
	if err != nil {
		return fmt.Errorf("postgres, Delete: %w", err)
	}

	return expectAffected("Delete", result, id)
}

// expectAffected returns an error unless the result of an UPDATE or DELETE reports at least one affected row.
func expectAffected(fn string, result []map[string]any, id uint32) error {
	if len(result) == 0 {
		return fmt.Errorf("postgres, %s: no result returned", fn)
	}

	affected, err := to[int64](result[0][pgs.DatabaseAffectedRows], 0)
	if err != nil {
		return fmt.Errorf("postgres, %s: %w", fn, err)
	}
	if affected == 0 {
		return fmt.Errorf("postgres, %s: account %d not found", fn, id)
	}

	return nil
}
