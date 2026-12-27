package deploy_test

import (
	"context"
	"testing"

	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/soroworks/soroforge/internal/stellar"
	"github.com/soroworks/soroforge/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrackDryRunSetsDryRunFlag(t *testing.T) {
	h := newHarness(t, harnessOptions{})
	ctx := context.Background()

	wasm := stellar.WasmHash([]byte("existing-contract"))
	require.NoError(t, h.client.SetContractInstance(h.contractID, wasm))

	result, err := h.svc.Track(ctx, deploy.TrackRequest{
		Alias:      "counter",
		ContractID: h.contractID,
		DryRun:     true,
	})
	require.NoError(t, err)
	assert.True(t, result.DryRun, "track --dry-run must report DryRun: true")
	assert.Nil(t, result.Deployment, "dry run must not record a deployment")

	_, err = h.store.GetContract(ctx, "testnet", "counter")
	assert.ErrorIs(t, err, store.ErrNotFound, "dry run must not track the contract")
}
