package stellar

import (
	"context"
	"strings"
	"testing"

	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/xdr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContractIDFromDeployerEdgeCases(t *testing.T) {
	full, err := keypair.ParseFull("SCN4VT2ELMFTALLNPPJNCK6OGQEWLERZIMEPARTRVDXXL2IJAPWSXZQI")
	require.NoError(t, err)

	tests := []struct {
		name       string
		passphrase string
		deployer   string
		salt       [32]byte
		wantErr    string
	}{
		{name: "empty deployer", passphrase: "Test SDF Network ; September 2015", deployer: "", wantErr: "deployer address"},
		{name: "whitespace deployer", passphrase: "Test SDF Network ; September 2015", deployer: "   ", wantErr: "deployer address"},
		{name: "empty passphrase", passphrase: "", deployer: full.Address()},
		{name: "zero salt", passphrase: "Test SDF Network ; September 2015", deployer: full.Address()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ContractIDFromDeployer(tt.passphrase, tt.deployer, tt.salt)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)
				assert.Empty(t, got)
				return
			}
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(got, "C"), "got %q", got)
			assert.Len(t, got, 56)
		})
	}
}

func TestInstanceLedgerKeyEdgeCases(t *testing.T) {
	valid := testContractID(t)
	tests := []struct {
		name    string
		id      string
		wantErr bool
	}{
		{name: "valid contract id", id: valid},
		{name: "embedded whitespace", id: valid[:10] + " " + valid[10:], wantErr: true},
		{name: "lowercase contract id", id: strings.ToLower(valid), wantErr: true},
		{name: "truncated contract id", id: valid[:55], wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, err := InstanceLedgerKey(tt.id)
			if tt.wantErr {
				require.Error(t, err)
				assert.ErrorContains(t, err, "contract id")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, xdr.LedgerEntryTypeContractData, key.Type)
		})
	}
}

func TestCodeLedgerKeyEdgeCases(t *testing.T) {
	var zero, ones, mixed xdr.Hash
	for i := range ones {
		ones[i] = 0xff
	}
	mixed[0] = 0x80

	tests := []struct {
		name string
		hash xdr.Hash
	}{
		{name: "zero hash", hash: zero},
		{name: "all-ones hash", hash: ones},
		{name: "high-bit hash", hash: mixed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := CodeLedgerKey(tt.hash)
			assert.Equal(t, xdr.LedgerEntryTypeContractCode, key.Type)
			require.NotNil(t, key.ContractCode)
			assert.Equal(t, tt.hash, key.ContractCode.Hash)

			encoded, err := xdr.MarshalBase64(key)
			require.NoError(t, err)
			var decoded xdr.LedgerKey
			require.NoError(t, xdr.SafeUnmarshalBase64(encoded, &decoded))
			assert.Equal(t, key, decoded)
		})
	}
}

func TestNewMockClientEdgeCases(t *testing.T) {
	tests := []struct {
		name  string
		check func(t *testing.T, c *MockClient)
	}{
		{
			name: "testnet passphrase and defaults",
			check: func(t *testing.T, c *MockClient) {
				assert.Equal(t, "Test SDF Network ; September 2015", c.NetworkPassphrase())
				assert.Equal(t, int64(1), c.Sequence)
				assert.Equal(t, uint32(1000), c.LedgerSeq)
				assert.NotEmpty(t, c.SendHash)
			},
		},
		{
			name: "network info falls back to passphrase",
			check: func(t *testing.T, c *MockClient) {
				got, err := c.NetworkInfo(context.Background())
				require.NoError(t, err)
				assert.Equal(t, c.Passphrase, got)
			},
		},
		{
			name: "await response starts successful",
			check: func(t *testing.T, c *MockClient) {
				assert.Equal(t, TxStatusSuccess, c.AwaitResponse.Status)
				assert.Equal(t, uint32(1000), c.AwaitResponse.Ledger)
			},
		},
		{
			name: "close counts calls",
			check: func(t *testing.T, c *MockClient) {
				require.NoError(t, c.Close())
				assert.Equal(t, 1, c.CloseCalls)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.check(t, NewMockClient())
		})
	}
}
