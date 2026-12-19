package api

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// NewServer keeps the address and handler as given, even unusual ones, and
// never drops a timeout because of them.
func TestNewServerEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		addr    string
		handler http.Handler
	}{
		// net/http then listens on ":http"; NewServer must not invent an address.
		{name: "empty address", addr: ""},
		{name: "highest port on IPv6 loopback", addr: "[::1]:65535", handler: http.NewServeMux()},
		// A nil handler makes net/http use DefaultServeMux; it must stay nil, not be replaced.
		{name: "nil handler", addr: ":0", handler: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := NewServer(tt.addr, tt.handler)

			assert.Equal(t, tt.addr, srv.Addr)
			assert.Equal(t, tt.handler, srv.Handler)
			assert.Positive(t, srv.ReadHeaderTimeout)
			assert.Positive(t, srv.ReadTimeout)
			assert.Greater(t, srv.WriteTimeout, requestTimeout)
			assert.Positive(t, srv.IdleTimeout)
		})
	}
}
