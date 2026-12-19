package store_test

import (
	"context"
	"testing"

	"github.com/soroworks/soroforge/internal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewSQLiteEdgeCases(t *testing.T) {
	tests := []struct {
		name    string
		url     func(t *testing.T) string
		ctx     func() context.Context
		wantErr string
	}{
		{
			name:    "empty url",
			url:     func(*testing.T) string { return "" },
			ctx:     context.Background,
			wantErr: "database URL is required",
		},
		{
			name:    "wrong scheme",
			url:     func(*testing.T) string { return "postgres://user:pass@localhost/db" },
			ctx:     context.Background,
			wantErr: "sqlite://",
		},
		{
			name:    "missing file path",
			url:     func(*testing.T) string { return "sqlite://" },
			ctx:     context.Background,
			wantErr: "no file",
		},
		{
			name:    "uppercase scheme with missing path",
			url:     func(*testing.T) string { return "SQLITE://" },
			ctx:     context.Background,
			wantErr: "no file",
		},
		{
			name: "canceled context",
			url:  sqliteFileURL,
			ctx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
			wantErr: "context canceled",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, err := store.NewSQLite(tt.ctx(), tt.url(t))
			require.Error(t, err)
			assert.Nil(t, db)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestValidEdgeCases(t *testing.T) {
	actions := []struct {
		name string
		in   store.Action
		want bool
	}{
		{name: "empty", in: "", want: false},
		{name: "deploy", in: store.ActionDeploy, want: true},
		{name: "track", in: store.ActionTrack, want: true},
		{name: "unknown", in: "rollback", want: false},
		{name: "trailing space", in: "deploy ", want: false},
		{name: "uppercase", in: "DEPLOY", want: false},
	}
	for _, tt := range actions {
		t.Run("action/"+tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.in.Valid())
		})
	}

	stages := []struct {
		name string
		in   store.AttemptStage
		want bool
	}{
		{name: "empty", in: "", want: false},
		{name: "simulate", in: store.AttemptSimulate, want: true},
		{name: "submit", in: store.AttemptSubmit, want: true},
		{name: "confirm", in: store.AttemptConfirm, want: true},
		{name: "unknown", in: "rollback", want: false},
		{name: "uppercase", in: "SUBMIT", want: false},
	}
	for _, tt := range stages {
		t.Run("stage/"+tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.in.Valid())
		})
	}
}

func TestValidateEdgeCases(t *testing.T) {
	validDeployment := store.Deployment{
		Alias: "counter", Network: "testnet", ContractID: "C1", WasmHash: "a",
		Action: store.ActionDeploy, DeployerPubkey: "GABC", Actor: "cli",
	}
	deployments := []struct {
		name   string
		mutate func(*store.Deployment)
		wantOK bool
	}{
		{name: "zero value", mutate: func(d *store.Deployment) { *d = store.Deployment{} }},
		{name: "unknown action", mutate: func(d *store.Deployment) { d.Action = "rollback" }},
		{name: "missing actor", mutate: func(d *store.Deployment) { d.Actor = "" }},
		{name: "upload without contract id", mutate: func(d *store.Deployment) { d.Action = store.ActionUpload; d.ContractID = "" }, wantOK: true},
	}
	for _, tt := range deployments {
		t.Run("deployment/"+tt.name, func(t *testing.T) {
			d := validDeployment
			tt.mutate(&d)
			err := d.Validate()
			if tt.wantOK {
				assert.NoError(t, err)
			} else {
				assert.Error(t, err)
			}
		})
	}

	validAttempt := store.Attempt{
		Alias: "counter", Network: "testnet", Action: store.ActionDeploy,
		Stage: store.AttemptSubmit, Error: "boom",
	}
	attempts := []struct {
		name   string
		mutate func(*store.Attempt)
	}{
		{name: "zero value", mutate: func(a *store.Attempt) { *a = store.Attempt{} }},
		{name: "unknown action", mutate: func(a *store.Attempt) { a.Action = "rollback" }},
		{name: "unknown stage", mutate: func(a *store.Attempt) { a.Stage = "rollback" }},
		{name: "missing error", mutate: func(a *store.Attempt) { a.Error = "" }},
	}
	for _, tt := range attempts {
		t.Run("attempt/"+tt.name, func(t *testing.T) {
			a := validAttempt
			tt.mutate(&a)
			assert.Error(t, a.Validate())
		})
	}

	validContract := store.Contract{
		Alias: "counter", Network: "testnet", ContractID: "C1", CurrentWasmHash: "a",
	}
	contracts := []struct {
		name   string
		mutate func(*store.Contract)
	}{
		{name: "zero value", mutate: func(c *store.Contract) { *c = store.Contract{} }},
		{name: "missing contract id", mutate: func(c *store.Contract) { c.ContractID = "" }},
		{name: "missing wasm hash", mutate: func(c *store.Contract) { c.CurrentWasmHash = "" }},
	}
	for _, tt := range contracts {
		t.Run("contract/"+tt.name, func(t *testing.T) {
			c := validContract
			tt.mutate(&c)
			assert.Error(t, c.Validate())
		})
	}
}
