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
		{"valid with group", `[{"id":"core-test","name":"Core","group":" Test ","domains":["example.com"]}]`, true},
		{"valid nested groups", `[{"id":"tgh","name":"Tainui (TGH)","groups":[{"id":"test","name":"Test","domains":["test.example.com"]},{"id":"prod","name":"Prod","domains":["https://prod.example.com/"]}]}]`, true},
		{"empty", `[]`, true},
		{"null", `null`, false},
		{"malformed", `[`, false},
		{"duplicate", `[{"id":"a","name":"A","domains":["example.com"]},{"id":"a","name":"B","domains":["example.org"]}]`, false},
		{"duplicate group id", `[{"id":"a","name":"A","groups":[{"id":"test","name":"Test","domains":["example.com"]},{"id":"test","name":"Test 2","domains":["example.org"]}]}]`, false},
		{"mixed domains and groups", `[{"id":"a","name":"A","domains":["example.com"],"groups":[{"id":"test","name":"Test","domains":["example.org"]}]}]`, false},
		{"empty groups", `[{"id":"a","name":"A","groups":[]}]`, false},
		{"group missing name", `[{"id":"a","name":"A","groups":[{"id":"test","domains":["example.com"]}]}]`, false},
		{"group empty domains", `[{"id":"a","name":"A","groups":[{"id":"test","name":"Test","domains":[]}]}]`, false},
		{"missing name", `[{"id":"a","domains":["example.com"]}]`, false},
		{"empty domains", `[{"id":"a","name":"A","domains":[]}]`, false},
		{"invalid domain", `[{"id":"a","name":"A","domains":["ftp://example.com"]}]`, false},
		{"blank domain", `[{"id":"a","name":"A","domains":[" "]}]`, false},
		{"unknown field", `[{"id":"a","name":"A","domains":["example.com"],"extra":true}]`, false},
		{"trailing value", `[] []`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			presets, err := Decode(strings.NewReader(test.input))
			if (err == nil) != test.valid {
				t.Fatalf("valid=%v error=%v", test.valid, err)
			}
			if test.name == "valid with group" && presets[0].Group != "Test" {
				t.Fatalf("group=%q want %q", presets[0].Group, "Test")
			}
			if test.name == "valid nested groups" {
				if len(presets) != 2 {
					t.Fatalf("len=%d want 2", len(presets))
				}
				if presets[0].ID != "tgh:test" || presets[0].Name != "Tainui (TGH)" || presets[0].Group != "Test" {
					t.Fatalf("unexpected first group preset: %+v", presets[0])
				}
				if presets[1].ID != "tgh:prod" || presets[1].Name != "Tainui (TGH)" || presets[1].Group != "Prod" {
					t.Fatalf("unexpected second group preset: %+v", presets[1])
				}
			}
		})
	}
}
