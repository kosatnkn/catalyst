package postgres

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/kosatnkn/catalyst/v3/domain/entities"
	"github.com/kosatnkn/catalyst/v3/persistence"
)

// accountFilters maps the filters accepted by AccountRetrieverPostgres.Get to their query parts.
// All of them are exact matches, so that `CreateAccount` can use the `owner` filter to look for an existing account.
var accountFilters = map[string]string{
	"owner":    "owner = ?owner",
	"currency": "currency = ?currency",
}

type AccountRetrieverPostgres struct {
	db    persistence.DatabaseAdapter
	ready persistence.Readiness
}

// NewAccountRetrieverPostgres creates a new instance.
func NewAccountRetrieverPostgres(adapter persistence.DatabaseAdapter, ready persistence.Readiness) *AccountRetrieverPostgres {
	return &AccountRetrieverPostgres{
		db:    adapter,
		ready: ready,
	}
}

// Get retrieves a slice of accounts that matches the filter.
//
// Supported filters are `owner` and `currency` (both strings, exact match). Any other filter is an error.
func (r *AccountRetrieverPostgres) Get(ctx context.Context, filters map[string]any, paging map[string]uint32) ([]entities.Account, error) {
	query := `SELECT id, owner, currency, balance FROM account`
	params := map[string]any{}

	// add filters
	// NOTE: values are always passed as named parameters (`?name`), never written in to the query.
	// Keys are sorted so that the same filters always build the same query.
	for _, key := range slices.Sorted(maps.Keys(filters)) {
		value := filters[key]
		part, ok := accountFilters[key]
		if !ok {
			return nil, fmt.Errorf("postgres, Get: unsupported filter '%s', only accept 'owner', 'currency'", key)
		}
		s, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("postgres, Get: filter '%s' should be a string, got %T", key, value)
		}

		var err error
		if query, err = appendToQuery(query, "AND", part); err != nil {
			return nil, err
		}
		params[key] = s
	}

	// a stable order, so that pages do not overlap or skip rows
	query += ` ORDER BY id`

	// add pagination
	query = withPagination(query, paging)

	result, err := r.db.Query(ctx, query, params)
	if err != nil {
		return nil, withDBReadinessCheck(r.db, r.ready, err) // NOTE: pipe the error returned by the db adapter to update readiness state of the component
	}

	accounts, err := r.mapResult(result)
	if err != nil {
		return nil, err
	}

	return accounts, nil
}

// mapResult maps the rows of the `account` table to account entities.
//
// NOTE: There are many ways to write mappers. This here is one way of mapping used to demonstrate.
// The Postgres driver returns `int64` for integer columns and `float64` for floating point columns,
// so the values are read as those types and then converted to the entity's field types.
func (r *AccountRetrieverPostgres) mapResult(result []map[string]any) ([]entities.Account, error) {
	accounts := make([]entities.Account, 0, len(result))

	for i, row := range result {
		var account entities.Account

		id, err := to[int64](row["id"], i)
		if err != nil {
			return nil, err
		}
		if id < 0 || id > math.MaxUint32 {
			return nil, fmt.Errorf("postgres, mapResult: row (%d) id %d does not fit in an account id", i, id)
		}
		account.ID = uint32(id)

		if account.Owner, err = to[string](row["owner"], i); err != nil {
			return nil, err
		}
		if account.Currency, err = to[string](row["currency"], i); err != nil {
			return nil, err
		}

		balance, err := to[float64](row["balance"], i)
		if err != nil {
			return nil, err
		}
		account.Balance = float32(balance)

		accounts = append(accounts, account)
	}

	return accounts, nil
}
