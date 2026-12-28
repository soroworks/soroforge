package main

import (
	"bytes"
	"encoding/csv"
	"io"
	"os"
	"testing"
	"time"

	"github.com/soroworks/soroforge/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withClosedStdout(t *testing.T) {
	t.Helper()
	r, w, err := os.Pipe()
	require.NoError(t, err)
	require.NoError(t, r.Close())
	require.NoError(t, w.Close())

	orig := os.Stdout
	os.Stdout = w
	t.Cleanup(func() { os.Stdout = orig })
}

func TestPrintHistoryCSVReturnsFlushError(t *testing.T) {
	withClosedStdout(t)
	err := printHistoryCSV(os.Stdout, "counter", "testnet", []store.Deployment{
		{
			CreatedAt:      time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
			Action:         store.ActionDeploy,
			WasmHash:       "deadbeef",
			DeployerPubkey: "GABC",
			Ledger:         42,
			TxHash:         "tx1",
			Notes:          "initial",
		},
	})
	require.Error(t, err)
}

func TestPrintHistoryCSVIncludesAuditFieldsAndNeutralizesFormulas(t *testing.T) {
	var buf bytes.Buffer
	err := printHistoryCSV(&buf, "=alias", "+network", []store.Deployment{{
		CreatedAt:      time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
		Action:         store.ActionDeploy,
		ContractID:     "@contract",
		WasmHash:       "-wasm",
		DeployerPubkey: "@deployer",
		Actor:          "-actor",
		GitCommit:      "+commit",
		TxHash:         "=tx",
		Notes:          "+notes",
	}})
	require.NoError(t, err)

	reader := csv.NewReader(&buf)
	header, err := reader.Read()
	require.NoError(t, err)
	require.Equal(t, []string{
		"alias", "network", "when", "action", "wasm_hash", "deployer",
		"ledger", "tx_hash", "notes", "actor", "contract_id", "git_commit",
	}, header)
	row, err := reader.Read()
	require.NoError(t, err)
	assert.Equal(t, []string{
		"'=alias", "'+network", "2026-12-21T00:00:00Z", "deploy", "'-wasm",
		"'@deployer", "-", "'=tx", "'+notes", "'-actor", "'@contract", "'+commit",
	}, row)
	_, err = reader.Read()
	require.ErrorIs(t, err, io.EOF)
}

func TestPrintFailuresCSVReturnsFlushError(t *testing.T) {
	withClosedStdout(t)
	err := printFailuresCSV(os.Stdout, "counter", "testnet", []store.Attempt{
		{
			CreatedAt: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
			Action:    store.ActionDeploy,
			Stage:     store.AttemptSubmit,
			TxHash:    "tx1",
			Error:     "failed",
		},
	})
	require.Error(t, err)
}

func TestPrintFailuresCSVNeutralizesFormulaErrors(t *testing.T) {
	var buf bytes.Buffer
	err := printFailuresCSV(&buf, "counter", "testnet", []store.Attempt{{
		CreatedAt: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
		Action:    store.ActionDeploy,
		Stage:     store.AttemptSubmit,
		Error:     "@=1+1",
	}})
	require.NoError(t, err)

	reader := csv.NewReader(&buf)
	_, err = reader.Read()
	require.NoError(t, err)
	row, err := reader.Read()
	require.NoError(t, err)
	assert.Equal(t, "'@=1+1", row[len(row)-1])
}
