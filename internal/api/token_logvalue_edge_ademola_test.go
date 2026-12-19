package api_test

import (
	"fmt"
	"log/slog"
	"testing"

	"github.com/soroworks/soroforge/internal/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenLogValueEdgeCases(t *testing.T) {
	tests := []struct {
		name     string
		token    api.Token
		secret   string
		wantName string
		readOnly bool
	}{
		{
			name:     "empty name",
			token:    api.NewToken("", "secret-one", false),
			secret:   "secret-one",
			wantName: "",
			readOnly: false,
		},
		{
			name:     "empty secret",
			token:    api.NewToken("ci", "", true),
			secret:   "",
			wantName: "ci",
			readOnly: true,
		},
		{
			name:     "read write token",
			token:    api.NewToken("dashboard", "secret-three", false),
			secret:   "secret-three",
			wantName: "dashboard",
			readOnly: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			val := tt.token.LogValue()
			require.Equal(t, slog.KindGroup, val.Kind())
			attrs := val.Group()
			require.Len(t, attrs, 2)

			got := map[string]string{}
			for _, attr := range attrs {
				got[attr.Key] = fmt.Sprint(attr.Value.Any())
			}
			assert.Equal(t, tt.wantName, got["name"])
			assert.Equal(t, fmt.Sprint(tt.readOnly), got["read_only"])
			if tt.secret != "" {
				assert.NotContains(t, fmt.Sprint(val), tt.secret)
			}
		})
	}
}
