package entities

// Account is the demo account entity.
//
// NOTE: the `json` tags set the field names the REST API sends (ex: `id`, not `ID`).
type Account struct {
	ID       uint32  `json:"id"`
	Owner    string  `json:"owner"`
	Currency string  `json:"currency"`
	Balance  float32 `json:"balance"`
}
