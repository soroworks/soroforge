package deploy_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFundEdgeCases(t *testing.T) {
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"successful":true,"hash":"tx-hash"}`))
	}))
	t.Cleanup(okSrv.Close)

	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "upstream down", http.StatusInternalServerError)
	}))
	t.Cleanup(failSrv.Close)

	tests := []struct {
		name    string
		options harnessOptions
		req     deploy.FundRequest
		ctx     func() context.Context
		wantErr string
		wantOK  bool
	}{
		{
			name:    "unknown network",
			options: harnessOptions{configBody: friendbotConfig(okSrv.URL)},
			req:     deploy.FundRequest{Network: "staging"},
			ctx:     context.Background,
			wantErr: "unknown network",
		},
		{
			name:    "friendbot returns server error",
			options: harnessOptions{configBody: friendbotConfig(failSrv.URL)},
			req:     deploy.FundRequest{},
			ctx:     context.Background,
			wantErr: "HTTP 500",
		},
		{
			name:    "canceled context",
			options: harnessOptions{configBody: friendbotConfig(okSrv.URL)},
			req:     deploy.FundRequest{},
			ctx: func() context.Context {
				ctx, cancel := context.WithCancel(context.Background())
				cancel()
				return ctx
			},
			wantErr: "context canceled",
		},
		{
			name:    "no signer configured",
			options: harnessOptions{configBody: friendbotConfig(okSrv.URL), noSigner: true},
			req:     deploy.FundRequest{},
			ctx:     context.Background,
			wantErr: "no signing key configured",
		},
		{
			name:    "default network succeeds",
			options: harnessOptions{configBody: friendbotConfig(okSrv.URL)},
			req:     deploy.FundRequest{},
			ctx:     context.Background,
			wantOK:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, tt.options)
			result, err := h.svc.Fund(tt.ctx(), tt.req)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)
				assert.Nil(t, result)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, result)
			assert.Equal(t, tt.wantOK, result.Hash != "" || result.AlreadyFunded)
		})
	}
}
