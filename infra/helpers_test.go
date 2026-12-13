package infra

import "testing"

// TestFormatMsg checks that FormatMsg trims a message and flattens newlines and tabs, so it fits on one JSON log line.
func TestFormatMsg(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain message is unchanged", in: "all good", want: "all good"},
		{name: "empty message", in: "", want: ""},
		{name: "surrounding whitespace is trimmed", in: "  \n\tpadded\t\n  ", want: "padded"},
		{name: "newlines become commas", in: "first\nsecond", want: "first,second"},
		{name: "carriage returns become commas", in: "first\r\nsecond", want: "first,,second"},
		{name: "tabs become spaces", in: "key:\tvalue", want: "key: value"},
		{name: "multi-line error", in: "outer error\ninner error\n\tdetail", want: "outer error,inner error, detail"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatMsg(tc.in); got != tc.want {
				t.Errorf("FormatMsg(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
