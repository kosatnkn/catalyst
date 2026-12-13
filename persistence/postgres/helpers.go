package postgres

import (
	"fmt"
	"regexp"

	"github.com/kosatnkn/catalyst/v3/persistence"
)

// withPagination adds pagination to the query.
//
// NOTE: it reads the paging map without changing it, since the map belongs to the caller.
func withPagination(query string, paging map[string]uint32) string {
	page := uint64(paging["page"])
	if page == 0 {
		page = 1
	}
	size := uint64(paging["size"])

	// uint64 so that a large page number can not overflow the offset
	return fmt.Sprintf("%s LIMIT %d OFFSET %d", query, size, (page-1)*size)
}

// whereRegex matches a `WHERE` keyword in a query (case insensitive).
//
// NOTE: compiled once at package init instead of on every appendToQuery call.
var whereRegex = regexp.MustCompile(`(?i)\bWHERE\b`) //nolint:unused // kept for appendToQuery

// appendToQuery appends the queryPart to the query using the joiner.
//
//nolint:unused // kept as a query building helper for persistence implementations
func appendToQuery(query, joiner, queryPart string) (string, error) {
	// the joiner should be either `AND` or `OR`
	if joiner != `AND` && joiner != `OR` {
		return "", fmt.Errorf(`postgres, appendToQuery: joiner should be either 'AND' or 'OR'`)
	}

	// if query has a where append joiner + ` ` + queryPart
	if whereRegex.MatchString(query) {
		return fmt.Sprintf(`%s %s %s`, query, joiner, queryPart), nil
	}

	return fmt.Sprintf(`%s WHERE %s`, query, queryPart), nil
}

// countQuery returns the query wrapped in a count query.
//
//nolint:unused // kept as a query building helper for persistence implementations
func countQuery(query string) string {
	return fmt.Sprintf(`SELECT COUNT(*) AS c FROM (%s) AS q`, query)
}

// to return in converted to T
func to[T any](in any, idx int) (T, error) {
	out, ok := in.(T)
	if !ok {
		return out, fmt.Errorf("postgres, to: row (%d) invalid data type %T", idx, in)
	}

	return out, nil
}

// withDBReadinessCheck pipe the error through readiness check logic before returning it.
func withDBReadinessCheck(db persistence.DatabaseAdapter, r persistence.Readiness, err error) error {
	if err != nil && db.IsReadinessFail(err) {
		r.SetReadiness(db.Identity(), false)
	}

	return err
}
