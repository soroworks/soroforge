package store_test

import (
	"context"
	"testing"

	"github.com/soroworks/soroforge/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// RenameContract on Postgres moves the contract and its deployment history to
// the new alias in one transaction, and refuses an unknown alias or a new alias
// that is already taken. Like the other Postgres tests, it runs only when
// TEST_DATABASE_URL is set.
func TestPostgresRenameContract(t *testing.T) {
	seed := func(t *testing.T, s store.Store, alias string) {
		t.Helper()
		ctx := context.Background()
		_, err := s.UpsertContract(ctx, store.Contract{Alias: alias, Network: "testnet", ContractID: "C-" + alias, CurrentWasmHash: "a"})
		require.NoError(t, err)
		_, err = s.RecordDeployment(ctx, store.Deployment{
			Alias: alias, Network: "testnet", ContractID: "C-" + alias, WasmHash: "a",
			Action: store.ActionDeploy, DeployerPubkey: "GABC", Actor: "cli",
		})
		require.NoError(t, err)
	}

	tests := []struct {
		name     string
		existing []string
		oldAlias string
		newAlias string
		wantErr  string
		notFound bool
	}{
		{name: "renames the contract and its history", existing: []string{"counter"}, oldAlias: "counter", newAlias: "counter-v2"},
		{name: "unknown alias", existing: []string{"counter"}, oldAlias: "missing", newAlias: "renamed", notFound: true},
		{name: "new alias already taken", existing: []string{"counter", "token"}, oldAlias: "counter", newAlias: "token", wantErr: `alias "token" already exists on testnet`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newPostgresStore(t)
			ctx := context.Background()
			for _, alias := range tt.existing {
				seed(t, s, alias)
			}

			err := s.RenameContract(ctx, "testnet", tt.oldAlias, tt.newAlias)

			switch {
			case tt.notFound:
				require.ErrorIs(t, err, store.ErrNotFound)
			case tt.wantErr != "":
				require.ErrorContains(t, err, tt.wantErr)
				// Nothing moved: the transaction was rolled back.
				_, err = s.GetContract(ctx, "testnet", tt.oldAlias)
				require.NoError(t, err)
			default:
				require.NoError(t, err)
				got, err := s.GetContract(ctx, "testnet", tt.newAlias)
				require.NoError(t, err)
				assert.Equal(t, "C-"+tt.oldAlias, got.ContractID)
				_, err = s.GetContract(ctx, "testnet", tt.oldAlias)
				require.ErrorIs(t, err, store.ErrNotFound)
				history, err := s.History(ctx, "testnet", tt.newAlias)
				require.NoError(t, err)
				require.Len(t, history, 1)
				assert.Equal(t, tt.newAlias, history[0].Alias)
			}
		})
	}
}
