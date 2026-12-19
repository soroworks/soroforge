package deploy_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/soroworks/soroforge/internal/catalog"
	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/soroworks/soroforge/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrackResultJSONRoundTrip(t *testing.T) {
	original := deploy.TrackResult{
		Alias:       "counter",
		Network:     "testnet",
		ContractID:  "C1",
		ContractURL: "https://example.org/contract/C1",
		WasmHash:    "wasm-hash",
		Deployer:    "GABC",
		Ledger:      77,
		DryRun:      true,
		Deployment: &store.Deployment{
			ID:             3,
			Alias:          "counter",
			Network:        "testnet",
			ContractID:     "C1",
			WasmHash:       "wasm-hash",
			Action:         store.ActionTrack,
			DeployerPubkey: "GABC",
			Actor:          "ci",
			CreatedAt:      time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC),
		},
		Catalog: &deploy.CatalogStatus{
			Registry: "https://registry.example.org",
			OK:       true,
			Entry:    &catalog.Result{URL: "https://registry.example.org/c1", Created: true, Functions: 2},
		},
		Webhooks: []deploy.WebhookStatus{{URL: "https://hooks.example.org", OK: true, Attempts: 1}},
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var got deploy.TrackResult
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, original, got)
}

func TestUpgradeRequestJSONRoundTrip(t *testing.T) {
	original := deploy.UpgradeRequest{
		Alias:       "counter",
		Network:     "testnet",
		Notes:       "release 2",
		DryRun:      true,
		GitCommit:   "abc1234",
		WasmHash:    "wasm-hash",
		RequireSpec: true,
		ExtendTTL:   true,
		Actor:       "ci",
	}

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var got deploy.UpgradeRequest
	require.NoError(t, json.Unmarshal(data, &got))
	want := original
	want.Actor = ""
	assert.Equal(t, want, got)
}
