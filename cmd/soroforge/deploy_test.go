// Copyright 2026 SoroForge contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"os/exec"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunBuildKeepsStdoutForDeployResult(t *testing.T) {
	shellName, _ := buildShellCommand(runtime.GOOS, "")
	if _, err := exec.LookPath(shellName); err != nil {
		t.Skipf("build commands require %s", shellName)
	}

	successCmd := "echo compiling; echo warning >&2"
	failureCmd := "echo compiling; echo warning >&2; exit 1"
	if runtime.GOOS == "windows" {
		successCmd = "echo compiling & echo warning 1>&2"
		failureCmd = "echo compiling & echo warning 1>&2 & exit /b 1"
	}

	for _, tc := range []struct {
		name    string
		command string
		wantErr bool
	}{
		{"success", successCmd, false},
		{"failure", failureCmd, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := newDeployCmd()
			cmd.SetContext(t.Context())
			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)

			err := runBuild(cmd, t.TempDir(), "counter", tc.command)
			if tc.wantErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "counter")
			} else {
				require.NoError(t, err)
			}
			assert.Empty(t, stdout.String(), "build output must stay off stdout")
			assert.Contains(t, stderr.String(), "compiling")
			assert.Contains(t, stderr.String(), "warning")
		})
	}
}
