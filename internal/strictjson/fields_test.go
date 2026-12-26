package strictjson

import "testing"

func TestUniqueFields(t *testing.T) {
	for _, tc := range []struct {
		input string
		valid bool
	}{
		{`{"servers":[{"id":"one"},{"id":"two"}]}`, true},
		{`{"Aliases":{"ID":"One","id":"Two"}}`, true},
		{`{"aliases":{"ID":"One","\u0049D":"Two"}}`, false},
		{`{"aliases":{},"ALIASES":{}}`, false},
		{`{"servers":[{"id":"one","\u0049D":"two"}]}`, false},
		{`{"tokens":[], "to\u212aens":[]}`, false},
		{`{"servers":[{}`, false},
		{`{"name":"first"} {"name":"second"}`, false},
	} {
		if got := UniqueFields([]byte(tc.input), "aliases"); got != tc.valid {
			t.Errorf("UniqueFields(%s) = %t, want %t", tc.input, got, tc.valid)
		}
	}
}
