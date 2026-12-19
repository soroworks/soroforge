package store_test

import (
	"context"
	"testing"

	"github.com/soroworks/soroforge/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// UntrackContract on MemoryStore marks a contract as untracked without
// deleting it, and reports an unknown alias or a cancelled context.
func TestMemoryStoreUntrackContract(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name    string
		ctx     context.Context
		network string
		alias   string
		wantErr error
	}{
		{name: "marks the contract untracked", ctx: context.Background(), network: "testnet", alias: "counter"},
		{name: "unknown alias", ctx: context.Background(), network: "testnet", alias: "missing", wantErr: store.ErrNotFound},
		{name: "same alias on another network", ctx: context.Background(), network: "mainnet", alias: "counter", wantErr: store.ErrNotFound},
		{name: "cancelled context", ctx: cancelled, network: "testnet", alias: "counter", wantErr: context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := store.NewMemoryStore()
			before, err := s.UpsertContract(context.Background(), store.Contract{Alias: "counter", Network: "testnet", ContractID: "C1", CurrentWasmHash: "a"})
			require.NoError(t, err)
			require.Nil(t, before.UntrackedAt)

			err = s.UntrackContract(tt.ctx, tt.network, tt.alias)

			got, getErr := s.GetContract(context.Background(), "testnet", "counter")
			require.NoError(t, getErr, "untracking never deletes the contract")
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, got.UntrackedAt, "a failed untrack changes nothing")
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got.UntrackedAt)
			assert.Equal(t, *got.UntrackedAt, got.UpdatedAt)
			assert.False(t, got.UntrackedAt.Before(before.UpdatedAt))
		})
	}
}
