package rest

import (
	"encoding/json"
	"fmt"

	"github.com/gin-gonic/gin"
)

// Paging limits.
// NOTE: maxPageSize bounds how many rows a single request can ask for, adjust it to suit your endpoints.
const (
	defaultPageSize = 10
	maxPageSize     = 100
)

// paging extracts pagination data from the provided param and send it as a map.
//
//	This function expects 'paging' to be in the following formats.
//	<url>?paging={"page":1,"size":10}
//	<url>?paging={"page":1}  // 'size' defaults to 10
//	<url>?paging={"size":10} // 'page' defaults to 1
//
//	'page' must be at least 1 and 'size' must be between 1 and maxPageSize.
func paging(ctx *gin.Context) (map[string]uint32, error) {
	// default paging
	paging := map[string]uint32{
		"page": 1,
		"size": defaultPageSize,
	}

	p := ctx.Query("paging")
	if p == "" {
		return paging, nil
	}

	var pgn map[string]uint32
	if err := json.Unmarshal([]byte(p), &pgn); err != nil {
		return paging, fmt.Errorf("rest, paging: error unmarshaling 'paging' from query param, %w", err)
	}
	for k, v := range pgn {
		switch k {
		case "page", "size":
			paging[k] = v
		default:
			return paging, fmt.Errorf("rest, paging: invalid key '%s' in paging, only accept 'page', 'size'", k)
		}
	}

	if paging["page"] < 1 {
		return paging, fmt.Errorf("rest, paging: invalid 'page' %d in paging, must be at least 1", paging["page"])
	}
	if paging["size"] < 1 || paging["size"] > maxPageSize {
		return paging, fmt.Errorf("rest, paging: invalid 'size' %d in paging, must be between 1 and %d", paging["size"], maxPageSize)
	}

	return paging, nil
}

// filters extracts filter data from the provided param and send it as a map.
//
//	This function expects filters to be in the following format.
//	<url>?filters={"name":"exam","tags":[1,2,3]}
func filters(ctx *gin.Context) (map[string]any, error) {
	// default filters
	filters := map[string]any{}

	f := ctx.Query("filters")
	if f == "" {
		return filters, nil
	}

	if err := json.Unmarshal([]byte(f), &filters); err != nil {
		return filters, fmt.Errorf("rest, filters: error unmarshaling 'filters' from query param, %w", err)
	}

	return filters, nil
}

// accountRequest maps account details sent in the request payload.
type accountRequest struct {
	Owner string `json:"owner" binding:"required"`
	// a 3 letter currency code (ex: USD)
	Currency string  `json:"currency" binding:"required,len=3"`
	Balance  float32 `json:"balance"`
}
