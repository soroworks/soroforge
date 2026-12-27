package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/soroworks/soroforge/internal/store"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunDeployAllBuildsSkipsTrackedAndSorts(t *testing.T) {
	cfg := loadTestConfig(t, `
version: 1
default_network: testnet
networks:
  testnet:
    rpc_url: https://rpc.example.org
    passphrase: "Test SDF Network ; September 2015"
contracts:
  zeta:
    wasm: ./zeta.wasm
    build_command: echo build-zeta
  tracked:
    wasm: ./tracked.wasm
    build_command: exit 1
  alpha:
    wasm: ./alpha.wasm
    build_command: echo build-alpha
  middle:
    wasm: ./middle.wasm
    build_command: echo build-middle
`)

	st := store.NewMemoryStore()
	_, err := st.UpsertContract(context.Background(), store.Contract{
		Alias:           "tracked",
		Network:         "testnet",
		ContractID:      "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAD2KM",
		CurrentWasmHash: "0123456789abcdef",
	})
	require.NoError(t, err)

	var stderr bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())
	cmd.SetErr(&stderr)

	err = runDeployAllBuilds(cmd, cfg, st, "testnet")
	require.NoError(t, err)

	lines := strings.Fields(stderr.String())
	assert.Equal(t, []string{"build-alpha", "build-middle", "build-zeta"}, lines)
}
