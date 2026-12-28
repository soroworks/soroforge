package main

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"github.com/soroworks/soroforge/internal/config"
	"github.com/soroworks/soroforge/internal/demo"
	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/soroworks/soroforge/internal/stellar"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExitCode(t *testing.T) {
	assert.Equal(t, 0, exitCode(nil))
	assert.Equal(t, 1, exitCode(errors.New("boom")))
	assert.Equal(t, exitCodeDrift, exitCode(fmt.Errorf("wrapped: %w", &driftError{})))
	assert.Equal(t, exitCodeUnavailable, exitCode(&unavailableError{}))
}

func TestVerifyExit(t *testing.T) {
	for outcome, want := range map[deploy.VerifyOutcome]int{
		deploy.VerifyMatch:       0,
		deploy.VerifyDiffers:     exitCodeDrift,
		deploy.VerifyUnavailable: exitCodeUnavailable,
	} {
		assert.Equal(t, want, exitCode(verifyExit(&deploy.VerifyResult{Outcome: outcome})), outcome)
	}
}

func TestPrintBlameMarksUnrecordedChanges(t *testing.T) {
	flags = globalFlags{}
	var out bytes.Buffer
	require.NoError(t, printBlame(&out, &deploy.BlameResult{
		Detail: "changed once", ContractID: "CABC", State: deploy.StateDrift,
		SearchedFromLedger: 10, SearchedToLedger: 20,
		Changes: []deploy.BlameChange{
			{Origin: deploy.OriginUnrecorded, TxHash: "bad", Submitter: "GRELAYER", Authorizers: []string{"GADMIN"}},
			{Origin: deploy.OriginRecorded, TxHash: "good", Notes: "Release v2"},
		},
	}))
	for _, want := range []string{
		"NOT RECORDED", "ledgers 10 to 20", "Sent by       GRELAYER", "Authorized by GADMIN", "Notes         Release v2",
	} {
		assert.Contains(t, out.String(), want)
	}
}

func TestDemoProjectIsValid(t *testing.T) {
	dir := t.TempDir()
	admin := keypair.MustRandom().Address()
	require.NoError(t, writeDemoProject(dir, dir+"/counter.wasm", admin))

	cfg, err := config.Load(dir + "/soroforge.yaml")
	require.NoError(t, err)
	require.Contains(t, cfg.Contracts, demoAlias)
	var got string
	require.NoError(t, cfg.Contracts[demoAlias].ConstructorArgs[0].Value.Decode(&got))
	assert.Equal(t, admin, got)
	assert.NotEqual(t, stellar.WasmHash(demo.CounterV1), stellar.WasmHash(demo.CounterV2))
}
