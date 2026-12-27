package deploy_test

import (
	"context"
	"errors"
	"testing"

	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/soroworks/soroforge/internal/stellar"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeployInitFailureJoinsRecordingError(t *testing.T) {
	h := newHarness(t, harnessOptions{})
	c := h.cfg.Contracts["counter"]
	c.InitFunc = "initialize"
	h.cfg.Contracts["counter"] = c

	storeErr := errors.New("database is unavailable")
	useStore(t, h, &failingStore{MemoryStore: h.store, recordErr: storeErr})

	// Let upload and create succeed, then fail the third transaction (init).
	initErr := errors.New("init rpc failure")
	sendCalls := 0
	h.client.SendFunc = func(_ context.Context, _ string) (stellar.SendResult, error) {
		sendCalls++
		if sendCalls == 3 {
			return stellar.SendResult{}, initErr
		}
		return stellar.SendResult{
			Hash:         h.client.SendHash,
			Status:       stellar.SendStatusPending,
			LatestLedger: h.client.LedgerSeq,
		}, nil
	}

	_, err := h.svc.Deploy(context.Background(), deploy.DeployRequest{Alias: "counter"})
	require.Error(t, err)
	assert.ErrorIs(t, err, initErr, "must still wrap the initialization error")
	assert.ErrorIs(t, err, storeErr, "must join the recording error so the unrecorded live contract is reported")
}
