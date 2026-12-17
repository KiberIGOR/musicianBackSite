package main

import "testing"

func TestTLSHost(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "example.com", want: "example.com"},
		{in: "  api.example.com  ", want: "api.example.com"},
		{in: "", wantErr: true},
		{in: "   ", wantErr: true},
		{in: "https://example.com", wantErr: true},
		{in: "example.com/path", wantErr: true},
		{in: "example.com:443", wantErr: true},
		{in: "localhost:8080", wantErr: true},
		{in: ":443", wantErr: true},
		{in: "0.0.0.0:443", wantErr: true},
	}

	for _, tt := range tests {
		got, err := tlsHost(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Errorf("tlsHost(%q) error = nil, want error", tt.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("tlsHost(%q) error = %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("tlsHost(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
