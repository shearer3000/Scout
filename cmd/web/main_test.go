package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestListenAddress(t *testing.T) {
	tests := []struct {
		name    string
		address string
		want    string
	}{
		{name: "default", want: ":8080"},
		{name: "demo loopback", address: "127.0.0.1:18080", want: "127.0.0.1:18080"},
		{name: "all interfaces", address: ":18080", want: ":18080"},
		{name: "IPv6 loopback", address: "[::1]:18080", want: "[::1]:18080"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("SCOUT_ADDR", test.address)
			if got := listenAddress(); got != test.want {
				t.Fatalf("listenAddress() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestLoadPresetsFromExplicitPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "presets.json")
	t.Setenv("SCOUT_PRESETS", path)
	if _, err := loadPresets(); err == nil {
		t.Fatal("explicit missing configuration must fail")
	}
	if err := os.WriteFile(path, []byte(`[{"id":"core","name":"Core","domains":["example.com"]}]`), 0600); err != nil {
		t.Fatal(err)
	}
	presets, err := loadPresets()
	if err != nil || len(presets) != 1 || presets[0].ID != "core" {
		t.Fatalf("presets=%v error=%v", presets, err)
	}
	if err := os.WriteFile(path, []byte(`not json`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPresets(); err == nil {
		t.Fatal("malformed configuration must fail")
	}
}
