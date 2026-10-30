package preset

import (
	"strings"
	"testing"
)

func TestDecode(t *testing.T) {
	for _, test := range []struct {
		name, input string
		valid       bool
	}{
		{"valid", `[{"id":"core","name":"Core","domains":["example.com","https://example.org"]}]`, true},
		{"empty", `[]`, true},
		{"null", `null`, false},
		{"malformed", `[`, false},
		{"duplicate", `[{"id":"a","name":"A","domains":["example.com"]},{"id":"a","name":"B","domains":["example.org"]}]`, false},
		{"missing name", `[{"id":"a","domains":["example.com"]}]`, false},
		{"empty domains", `[{"id":"a","name":"A","domains":[]}]`, false},
		{"invalid domain", `[{"id":"a","name":"A","domains":["ftp://example.com"]}]`, false},
		{"blank domain", `[{"id":"a","name":"A","domains":[" "]}]`, false},
		{"unknown field", `[{"id":"a","name":"A","domains":["example.com"],"extra":true}]`, false},
		{"trailing value", `[] []`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Decode(strings.NewReader(test.input))
			if (err == nil) != test.valid {
				t.Fatalf("valid=%v error=%v", test.valid, err)
			}
		})
	}
}
