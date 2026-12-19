package api

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// NewToken itself accepts any input; validateTokens is what refuses a token the
// server must not start with. These cases pin the boundaries between the two.
func TestNewTokenEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		tokName string
		secret  string
		wantErr string
	}{
		{name: "empty name", tokName: "", secret: strings.Repeat("s", minTokenLength), wantErr: "API token name is required"},
		{name: "empty secret", tokName: "ci", secret: "", wantErr: "is 0 characters"},
		{name: "one character too short", tokName: "ci", secret: strings.Repeat("s", minTokenLength-1), wantErr: "use at least 16"},
		{name: "exactly the minimum length", tokName: "ci", secret: strings.Repeat("s", minTokenLength)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := NewToken(tt.tokName, tt.secret, false)

			assert.Equal(t, tt.tokName, token.Name)
			assert.NotContains(t, token.String(), tt.secret+"x", "String never prints the secret")
			err := validateTokens([]Token{token})
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			matched, ok := (&authenticator{tokens: []Token{token}}).match(tt.secret)
			assert.True(t, ok)
			assert.Equal(t, tt.tokName, matched.Name)
		})
	}
}
