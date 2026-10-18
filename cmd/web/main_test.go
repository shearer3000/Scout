package main

import "testing"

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
