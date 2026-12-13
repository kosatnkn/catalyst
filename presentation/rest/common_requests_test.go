package rest

import (
	"net/url"
	"reflect"
	"testing"
)

// TestPaging checks that paging applies the defaults, accepts page and size within the limits,
// and rejects out of range values, unknown keys and invalid JSON.
func TestPaging(t *testing.T) {
	tests := []struct {
		name    string
		param   string // value of the `paging` query param, empty means absent
		want    map[string]uint32
		wantErr bool
	}{
		{name: "absent uses the defaults", param: "", want: map[string]uint32{"page": 1, "size": defaultPageSize}},
		{name: "page and size", param: `{"page":3,"size":20}`, want: map[string]uint32{"page": 3, "size": 20}},
		{name: "only page keeps the default size", param: `{"page":2}`, want: map[string]uint32{"page": 2, "size": defaultPageSize}},
		{name: "only size keeps the default page", param: `{"size":5}`, want: map[string]uint32{"page": 1, "size": 5}},
		{name: "size at the maximum", param: `{"size":100}`, want: map[string]uint32{"page": 1, "size": maxPageSize}},
		{name: "size above the maximum", param: `{"size":101}`, wantErr: true},
		{name: "size 0", param: `{"size":0}`, wantErr: true},
		{name: "page 0", param: `{"page":0}`, wantErr: true},
		{name: "negative page", param: `{"page":-1}`, wantErr: true},
		{name: "unknown key", param: `{"page":1,"limit":10}`, wantErr: true},
		{name: "invalid JSON", param: `{"page":`, wantErr: true},
		{name: "string value", param: `{"page":"1"}`, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q := ""
			if tc.param != "" {
				q = "paging=" + url.QueryEscape(tc.param)
			}

			got, err := paging(newQueryContext(q))
			if (err != nil) != tc.wantErr {
				t.Fatalf("paging() error = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && !reflect.DeepEqual(got, tc.want) {
				t.Errorf("paging() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestFilters checks that filters decodes a JSON object from the query param and rejects invalid JSON and non objects.
func TestFilters(t *testing.T) {
	tests := []struct {
		name    string
		param   string // value of the `filters` query param, empty means absent
		want    map[string]any
		wantErr bool
	}{
		{name: "absent is empty", param: "", want: map[string]any{}},
		{name: "string filter", param: `{"owner":"alice"}`, want: map[string]any{"owner": "alice"}},
		{
			// JSON numbers decode as float64
			name:  "mixed filters",
			param: `{"owner":"alice","tags":[1,2,3]}`,
			want:  map[string]any{"owner": "alice", "tags": []any{float64(1), float64(2), float64(3)}},
		},
		{name: "invalid JSON", param: `{"owner":`, wantErr: true},
		{name: "not an object", param: `["owner"]`, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			q := ""
			if tc.param != "" {
				q = "filters=" + url.QueryEscape(tc.param)
			}

			got, err := filters(newQueryContext(q))
			if (err != nil) != tc.wantErr {
				t.Fatalf("filters() error = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && !reflect.DeepEqual(got, tc.want) {
				t.Errorf("filters() = %v, want %v", got, tc.want)
			}
		})
	}
}
