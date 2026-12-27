package main

import (
	"bytes"
	"context"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildShellCommand(t *testing.T) {
	name, args := buildShellCommand("windows", "cargo build --release")
	assert.Equal(t, "cmd", name)
	assert.Equal(t, []string{"/C", "cargo build --release"}, args)

	for _, goos := range []string{"linux", "darwin", "freebsd"} {
		t.Run(goos, func(t *testing.T) {
			name, args := buildShellCommand(goos, "cargo build --release")
			assert.Equal(t, "sh", name)
			assert.Equal(t, []string{"-c", "cargo build --release"}, args)
		})
	}
}

func TestRunBuildExecutesAndCapturesStderr(t *testing.T) {
	var stderr bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())
	cmd.SetErr(&stderr)

	err := runBuild(cmd, t.TempDir(), "counter", "echo built-ok")
	require.NoError(t, err)
	assert.Contains(t, stderr.String(), "built-ok")
}

func TestRunBuildBlankCommandIsNoOp(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())

	require.NoError(t, runBuild(cmd, t.TempDir(), "counter", "   "))
}
