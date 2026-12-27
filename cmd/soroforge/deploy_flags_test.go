package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeployValidatesArgFlagsBeforeBuilding(t *testing.T) {
	t.Run("all with --arg rejected before build", func(t *testing.T) {
		cmd := newDeployCmd()
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		cmd.SetArgs([]string{"--all", "--arg", "u32:1"})
		err := cmd.Execute()
		require.Error(t, err)
		assert.ErrorContains(t, err, "--arg and --args-file")
	})

	t.Run("all with --args-file rejected before build", func(t *testing.T) {
		cmd := newDeployCmd()
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		cmd.SetArgs([]string{"--all", "--args-file", "args.json"})
		err := cmd.Execute()
		require.Error(t, err)
		assert.ErrorContains(t, err, "--arg and --args-file")
	})

	t.Run("single contract with both --arg and --args-file rejected before build", func(t *testing.T) {
		cmd := newDeployCmd()
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		cmd.SetArgs([]string{"counter", "--arg", "u32:1", "--args-file", "args.json"})
		err := cmd.Execute()
		require.Error(t, err)
		assert.ErrorContains(t, err, "mutually exclusive")
	})

	t.Run("single contract with invalid --arg rejected before build", func(t *testing.T) {
		cmd := newDeployCmd()
		cmd.SilenceUsage = true
		cmd.SilenceErrors = true
		cmd.SetArgs([]string{"counter", "--arg", "not-valid-arg"})
		err := cmd.Execute()
		require.Error(t, err)
		assert.ErrorContains(t, err, "--arg not-valid-arg")
	})
}
