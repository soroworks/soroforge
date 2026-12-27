package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/soroworks/soroforge/internal/config"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadTestConfig(t *testing.T, body string) *config.Config {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "soroforge.yaml")
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
	cfg, err := config.Load(path)
	require.NoError(t, err)
	return cfg
}

func TestRunUpgradeBuildRunsWhenWasmHashEmpty(t *testing.T) {
	cfg := loadTestConfig(t, `
version: 1
default_network: testnet
networks:
  testnet:
    rpc_url: https://rpc.example.org
    passphrase: "Test SDF Network ; September 2015"
contracts:
  counter:
    wasm: ./counter.wasm
    build_command: echo rebuilt-for-upgrade
`)

	var stderr bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())
	cmd.SetErr(&stderr)

	err := runUpgradeBuild(cmd, cfg, "counter", "")
	require.NoError(t, err)
	assert.Contains(t, stderr.String(), "rebuilt-for-upgrade")
}

func TestRunUpgradeBuildSkipsWhenWasmHashGiven(t *testing.T) {
	cfg := loadTestConfig(t, `
version: 1
default_network: testnet
networks:
  testnet:
    rpc_url: https://rpc.example.org
    passphrase: "Test SDF Network ; September 2015"
contracts:
  counter:
    wasm: ./counter.wasm
    build_command: exit 1
`)

	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())

	err := runUpgradeBuild(cmd, cfg, "counter", "0123456789abcdef")
	require.NoError(t, err)
}

func TestRunUpgradeBuildNoOpWithoutBuildCommand(t *testing.T) {
	cfg := loadTestConfig(t, `
version: 1
default_network: testnet
networks:
  testnet:
    rpc_url: https://rpc.example.org
    passphrase: "Test SDF Network ; September 2015"
contracts:
  counter:
    wasm: ./counter.wasm
`)

	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())

	require.NoError(t, runUpgradeBuild(cmd, cfg, "counter", ""))
	require.NoError(t, runUpgradeBuild(cmd, cfg, "missing", ""))
}
