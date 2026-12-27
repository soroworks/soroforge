package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/soroworks/soroforge/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInvokeCmdHasYesFlag(t *testing.T) {
	cmd := newInvokeCmd()
	f := cmd.Flags().Lookup("yes")
	require.NotNil(t, f, "invoke must expose --yes for protected networks")
	assert.Equal(t, "false", f.DefValue)
}

func TestInvokeConfirmProtected(t *testing.T) {
	protectedNet := config.Network{Passphrase: "P", Protected: true}

	t.Run("non-interactive without --yes refuses", func(t *testing.T) {
		var out bytes.Buffer
		err := confirmProtected(&out, strings.NewReader("mainnet\n"), false,
			"mainnet", protectedNet, "invoke", "counter.increment", false, false)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "--yes")
	})

	t.Run("interactive with matching network name succeeds", func(t *testing.T) {
		var out bytes.Buffer
		err := confirmProtected(&out, strings.NewReader("mainnet\n"), true,
			"mainnet", protectedNet, "invoke", "counter.increment", false, false)
		require.NoError(t, err)
		assert.Contains(t, out.String(), "About to invoke counter.increment")
	})

	t.Run("--yes bypasses prompt", func(t *testing.T) {
		var out bytes.Buffer
		err := confirmProtected(&out, strings.NewReader(""), false,
			"mainnet", protectedNet, "invoke", "counter.increment", true, false)
		require.NoError(t, err)
		assert.Contains(t, out.String(), "confirmation skipped with --yes")
	})

	t.Run("--dry-run bypasses prompt", func(t *testing.T) {
		var out bytes.Buffer
		err := confirmProtected(&out, strings.NewReader(""), false,
			"mainnet", protectedNet, "invoke", "counter.increment", false, true)
		require.NoError(t, err)
		assert.Empty(t, out.String())
	})
}
