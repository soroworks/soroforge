// Command soroforge deploys, upgrades, and tracks Soroban smart contracts.
//
// See the README for a quickstart, or run `soroforge --help`.
package main

import (
	"errors"
	"os"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		// Cobra has already printed the error, so this only decides the exit
		// code.
		os.Exit(exitCode(err))
	}
}

// exitCode maps a command's error to the process exit code. Drift gets its own
// code so CI can distinguish "the check ran and found a problem" from "the
// command failed".
func exitCode(err error) int {
	var drift *driftError
	var unavailable *unavailableError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &drift):
		return exitCodeDrift
	case errors.As(err, &unavailable):
		return exitCodeUnavailable
	default:
		return 1
	}
}

const (
	// exitCodeDrift is returned by `soroforge status`, `blame` and `verify`
	// when a contract does not match its recorded state.
	exitCodeDrift = 2

	// exitCodeUnavailable is returned by `soroforge verify` when there is
	// nothing on-chain to compare against: the contract is not tracked on the
	// network, or has no instance.
	exitCodeUnavailable = 3
)

// driftError signals that a status check completed and found a mismatch. It is
// not a failure of the command, so it carries its own exit code.
type driftError struct {
	detail string
}

// Error returns the human-readable drift detail.
func (e *driftError) Error() string { return e.detail }

// unavailableError signals that a verify check completed but found no
// deployed contract to compare with.
type unavailableError struct {
	detail string
}

// Error returns the human-readable unavailability detail.
func (e *unavailableError) Error() string { return e.detail }
