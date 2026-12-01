package dns

import "testing"

func TestParseServiceHost(t *testing.T) {
	tests := []struct {
		host, service, project string
		ok                     bool
	}{
		{"web.shop.localhost:8080", "web", "shop", true},
		{"WEB.Shop.localhost", "web", "shop", true},
		{"shop.localhost:8080", "", "", false},
		{"a.web.shop.localhost", "", "", false},
		{"web.shop.example.com", "", "", false},
	}
	for _, tt := range tests {
		s, p, ok := ParseServiceHost(tt.host)
		if s != tt.service || p != tt.project || ok != tt.ok {
			t.Errorf("ParseServiceHost(%q) = %q, %q, %v", tt.host, s, p, ok)
		}
	}
}
