package deploy_test

import (
	"context"
	"testing"

	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const requireNotesUploadConfig = `
version: 1
default_network: mainnet
networks:
  mainnet:
    rpc_url: https://rpc.example.org
    passphrase: "Public Global Stellar Network ; September 2015"
    require_notes: true
contracts:
  counter:
    wasm: ./counter.wasm
`

func TestUploadEnforcesRequireNotes(t *testing.T) {
	t.Run("rejects empty notes before submitting transaction", func(t *testing.T) {
		h := newHarness(t, harnessOptions{configBody: requireNotesUploadConfig})
		_, err := h.svc.Upload(context.Background(), deploy.UploadRequest{Alias: "counter"})
		require.Error(t, err)
		assert.ErrorContains(t, err, "requires deploy notes")
		assert.Equal(t, 0, h.client.SendCount(), "must fail before submitting any transaction")
	})

	t.Run("allows upload when notes are provided", func(t *testing.T) {
		h := newHarness(t, harnessOptions{configBody: requireNotesUploadConfig})
		res, err := h.svc.Upload(context.Background(), deploy.UploadRequest{
			Alias: "counter",
			Notes: "OPS-1234: stage bytecode",
		})
		require.NoError(t, err)
		require.NotNil(t, res.Deployment)
		assert.Equal(t, "OPS-1234: stage bytecode", res.Deployment.Notes)
	})

	t.Run("allows dry run without notes", func(t *testing.T) {
		h := newHarness(t, harnessOptions{configBody: requireNotesUploadConfig})
		res, err := h.svc.Upload(context.Background(), deploy.UploadRequest{
			Alias:  "counter",
			DryRun: true,
		})
		require.NoError(t, err)
		assert.True(t, res.DryRun)
		assert.Equal(t, 0, h.client.SendCount())
	})
}
