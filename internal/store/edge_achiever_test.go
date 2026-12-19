package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/soroworks/soroforge/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildSnapshotEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		ctx     func() context.Context
		wantErr error
	}{
		{
			name: "empty store",
			ctx:  func() context.Context { return context.Background() },
		},
		{
			name: "canceled context",
			ctx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
			wantErr: context.Canceled,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			snap, err := store.BuildSnapshot(tt.ctx(), store.NewMemoryStore())
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Nil(t, snap)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, store.SnapshotVersion, snap.Version)
			assert.Empty(t, snap.Contracts)
			assert.Empty(t, snap.Deployments)
		})
	}
}

func TestNewMemoryStoreEdgeCases(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name  string
		check func(t *testing.T, s *store.MemoryStore)
	}{
		{
			name: "starts with no contracts",
			check: func(t *testing.T, s *store.MemoryStore) {
				contracts, err := s.ListContracts(ctx, "")
				require.NoError(t, err)
				assert.Empty(t, contracts)
			},
		},
		{
			name: "starts with no deployments",
			check: func(t *testing.T, s *store.MemoryStore) {
				deployments, err := s.ListAllDeployments(ctx)
				require.NoError(t, err)
				assert.Empty(t, deployments)
			},
		},
		{
			name: "missing contract returns not found",
			check: func(t *testing.T, s *store.MemoryStore) {
				_, err := s.GetContract(ctx, "testnet", "missing")
				require.ErrorIs(t, err, store.ErrNotFound)
			},
		},
		{
			name: "canceled context is rejected",
			check: func(t *testing.T, s *store.MemoryStore) {
				cctx, cancel := context.WithCancel(ctx)
				cancel()
				_, err := s.UpsertContract(cctx, store.Contract{})
				require.True(t, errors.Is(err, context.Canceled), "got %v", err)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.check(t, store.NewMemoryStore())
		})
	}
}

func TestNewMigratorEdgeCases(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "whitespace only", url: "   "},
		{name: "no scheme", url: "not-a-url"},
		{name: "sqlite path without directory", url: "sqlite:///no/such/dir/soroforge.db"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			migrator, err := store.NewMigrator(tt.url)
			require.Error(t, err)
			assert.Nil(t, migrator)
		})
	}
}

func TestNewPostgresEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		ctx     func() context.Context
		url     string
		wantErr string
	}{
		{
			name:    "empty url",
			ctx:     func() context.Context { return context.Background() },
			url:     "",
			wantErr: "database URL is required",
		},
		{
			name:    "malformed url",
			ctx:     func() context.Context { return context.Background() },
			url:     "://not a url",
			wantErr: "could not parse",
		},
		{
			name: "unreachable server with short deadline",
			ctx: func() context.Context {
				ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
				t.Cleanup(cancel)
				return ctx
			},
			url:     "postgres://user:pass@127.0.0.1:1/soroforge?sslmode=disable",
			wantErr: "store:",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := store.NewPostgres(tt.ctx(), tt.url)
			require.Error(t, err)
			assert.Nil(t, db)
			assert.ErrorContains(t, err, tt.wantErr)
			assert.NotContains(t, err.Error(), "pass", "errors must not leak credentials")
		})
	}
}
