package deploy_test

import (
	"context"
	"errors"
	"testing"

	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/soroworks/soroforge/internal/stellar"
	"github.com/soroworks/soroforge/internal/store"
	"github.com/stellar/go-stellar-sdk/xdr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// blameHarness tracks counter since ledger 100, with an upgrade recorded as
// transaction "ours" in ledger 200, and the recorded code live.
func blameHarness(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, harnessOptions{noSigner: true})
	trackCounter(t, h)
	require.NoError(t, h.client.SetContractInstance(h.contractID, h.wasmHash))
	for _, d := range []store.Deployment{
		{Action: store.ActionDeploy, TxHash: "create", Ledger: 100},
		{Action: store.ActionUpgrade, TxHash: "ours", Ledger: 200, Notes: "Release v2"},
	} {
		d.Alias, d.Network, d.ContractID = "counter", "testnet", h.contractID
		d.WasmHash, d.DeployerPubkey, d.Actor = stellar.HashHex(h.wasmHash), "GDEPLOYER", "cli"
		_, err := h.store.RecordDeployment(context.Background(), d)
		require.NoError(t, err)
	}
	return h
}

func blame(t *testing.T, h *harness) *deploy.BlameResult {
	t.Helper()
	result, err := h.svc.Blame(context.Background(), deploy.BlameRequest{Alias: "counter", Network: "testnet"})
	require.NoError(t, err)
	return result
}

func TestBlameAccountsForRecordedChanges(t *testing.T) {
	h := blameHarness(t)
	h.client.CodeHistory = stellar.CodeChanges{
		Changes: []stellar.CodeChange{{TxHash: "ours", Ledger: 200}}, OldestLedger: 50, LatestLedger: 300,
	}

	result := blame(t, h)
	require.Len(t, result.Changes, 1)
	assert.Equal(t, deploy.OriginRecorded, result.Changes[0].Origin)
	assert.Equal(t, "Release v2", result.Changes[0].Notes)
	assert.True(t, result.Clean())
	assert.Equal(t, uint32(50), result.SearchedFromLedger)
	assert.Equal(t, uint32(300), result.SearchedToLedger)
}

// The case status cannot see: code swapped, then swapped back.
func TestBlameFindsAChangeThatWasReverted(t *testing.T) {
	h := blameHarness(t)
	h.client.CodeHistory = stellar.CodeChanges{Changes: []stellar.CodeChange{
		{TxHash: "ours", Ledger: 200},
		{TxHash: "swap", Ledger: 250},
		{TxHash: "swap-back", Ledger: 251},
	}}
	h.client.Authors = map[string]stellar.TxAuthors{
		"swap": {Source: "GRELAYER", Authorizers: []string{"GADMIN"}},
	}

	status, err := h.svc.Status(context.Background(), deploy.StatusRequest{Alias: "counter", Network: "testnet"})
	require.NoError(t, err)
	require.True(t, status.InSync(), "status alone sees nothing wrong")

	result := blame(t, h)
	assert.Equal(t, 2, result.Unrecorded)
	assert.False(t, result.Clean())
	assert.Equal(t, deploy.StateInSync, result.State)

	require.Len(t, result.Changes, 3)
	assert.Equal(t, "swap-back", result.Changes[0].TxHash, "newest first")
	assert.Empty(t, result.Changes[0].Submitter, "an unreadable transaction still counts")
	assert.Equal(t, "GRELAYER", result.Changes[1].Submitter)
	assert.Equal(t, []string{"GADMIN"}, result.Changes[1].Authorizers)
}

func TestBlameSeparatesChangesFromBeforeTracking(t *testing.T) {
	h := blameHarness(t)
	h.client.CodeHistory = stellar.CodeChanges{Changes: []stellar.CodeChange{{TxHash: "earlier", Ledger: 99}}}

	result := blame(t, h)
	require.Len(t, result.Changes, 1)
	assert.Equal(t, deploy.OriginBeforeTracking, result.Changes[0].Origin)
	assert.True(t, result.Clean())
}

// Drift with no matching event must not read as a clean result.
func TestBlameSaysWhenTheChangeIsOlderThanRetention(t *testing.T) {
	h := blameHarness(t)
	require.NoError(t, h.client.SetContractInstance(h.contractID, xdr.Hash{9}))
	h.client.CodeHistory = stellar.CodeChanges{OldestLedger: 5000, LatestLedger: 9000}

	result := blame(t, h)
	assert.Equal(t, deploy.StateDrift, result.State)
	assert.False(t, result.Clean())
	assert.Contains(t, result.Detail, "older than ledger 5000")
}

func TestBlameErrors(t *testing.T) {
	request := deploy.BlameRequest{Alias: "counter", Network: "testnet"}

	t.Run("untracked", func(t *testing.T) {
		h := newHarness(t, harnessOptions{})
		_, err := h.svc.Blame(context.Background(), request)
		assert.ErrorContains(t, err, "not tracked")
	})
	t.Run("rpc failure", func(t *testing.T) {
		h := blameHarness(t)
		h.client.CodeHistoryErr = errors.New("endpoint down")
		_, err := h.svc.Blame(context.Background(), request)
		assert.ErrorContains(t, err, "endpoint down")
	})
}
