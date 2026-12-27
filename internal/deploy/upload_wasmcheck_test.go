package deploy_test

import (
	"context"
	"testing"

	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUploadRejectsWasmOverTheSizeLimitBeforeAnyRPC(t *testing.T) {
	h := newHarness(t, harnessOptions{maxContractSize: len(testWasm) - 1})

	_, err := h.svc.Upload(context.Background(), deploy.UploadRequest{Alias: "counter"})
	require.Error(t, err)
	assert.ErrorContains(t, err, "wasm is 8 bytes")
	assert.Zero(t, h.client.SimulateCount(), "oversized bytecode must not reach simulation")
	assert.Zero(t, h.client.SendCount())
}

func TestUploadSurfacesMissingSpecWarning(t *testing.T) {
	h := newHarness(t, harnessOptions{})

	result, err := h.svc.Upload(context.Background(), deploy.UploadRequest{Alias: "counter"})
	require.NoError(t, err)
	require.Len(t, result.Warnings, 1)
	assert.Contains(t, result.Warnings[0], "contractspecv0")
}
