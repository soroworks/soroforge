package deploy

import (
	"context"
	"testing"

	"github.com/soroworks/soroforge/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputeDeployOrderCycleErrorListsOnlyCyclicAliasesSorted(t *testing.T) {
	s := &Service{}
	contracts := map[string]config.Contract{
		"independent": {Wasm: "./counter.wasm"},
		"zeta": {
			Wasm: "./counter.wasm",
			ConstructorArgs: []config.Arg{
				{Type: config.ArgContract, ContractRef: "alpha"},
			},
		},
		"alpha": {
			Wasm: "./counter.wasm",
			ConstructorArgs: []config.Arg{
				{Type: config.ArgContract, ContractRef: "zeta"},
			},
		},
	}

	_, err := s.computeDeployOrder(context.Background(), "testnet", contracts)
	require.Error(t, err)
	assert.Equal(t, "dependency cycle detected among contracts: alpha, zeta", err.Error())
}
