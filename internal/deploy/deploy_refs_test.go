package deploy

import (
	"testing"

	"github.com/soroworks/soroforge/internal/config"
	"github.com/stretchr/testify/assert"
)

func TestExtractContractRefsMatchesVecAndMapCaseInsensitively(t *testing.T) {
	s := &Service{}
	args := []config.Arg{
		{
			Type: "Vec",
			Value: config.NewValue([]config.Arg{
				{Type: "Contract", ContractRef: "token"},
			}),
		},
		{
			Type: " MAP ",
			Value: config.NewValue([]config.MapEntry{
				{
					Key:   config.Arg{Type: "symbol", Value: config.NewValue("oracle")},
					Value: config.Arg{Type: "contract", ContractRef: "oracle"},
				},
			}),
		},
	}

	refs := s.extractContractRefs(args)
	assert.Equal(t, []string{"token", "oracle"}, refs)
}
