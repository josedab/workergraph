// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 WorkerGraph Contributors

package celeryadapter

import "testing"

func TestParseBrokerAddr(t *testing.T) {
	tests := []struct {
		name      string
		brokerURL string
		want      string
	}{
		{"standard redis URL", "redis://localhost:6379/0", "localhost:6379"},
		{"rediss with auth and path", "rediss://user:pass@host:6380/1", "host:6380"},
		{"redis host only no port", "redis://host", "host:6379"},
		{"empty string", "", "localhost:6379"},
		{"redis with default port", "redis://myhost:6379", "myhost:6379"},
		{"redis with userinfo no port", "redis://user:pass@host/0", "host:6379"},
		{"just host:port no scheme", "myhost:6379", "myhost:6379"},
		{"redis with alternate port", "redis://cache.example.com:6380/2", "cache.example.com:6380"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := parseBrokerAddr(tt.brokerURL)
			if got != tt.want {
				t.Fatalf("parseBrokerAddr(%q) = %q, want %q", tt.brokerURL, got, tt.want)
			}
		})
	}
}
