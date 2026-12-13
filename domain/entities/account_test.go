package entities

import (
	"encoding/json"
	"testing"
)

// TestAccountJSON checks the field names an account is sent with by the REST API,
// so that a change to the `json` tags can not silently change the API.
func TestAccountJSON(t *testing.T) {
	a := Account{ID: 1, Owner: "alice", Currency: "USD", Balance: 10.5}

	got, err := json.Marshal(a)
	if err != nil {
		t.Fatalf("json.Marshal() unexpected error: %v", err)
	}

	want := `{"id":1,"owner":"alice","currency":"USD","balance":10.5}`
	if string(got) != want {
		t.Errorf("json.Marshal() = %s, want %s", got, want)
	}
}
