package main

import (
	"fmt"
	"io"

	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/spf13/cobra"
)

func newVerifyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "verify <alias>",
		Short: "Check whether the local WASM build is the one live on-chain",
		Long: `Hash the alias's local WASM artifact and compare it with what the tracked
contract runs on-chain. No signing key is needed.

Exit codes:
  0  match: the local build is live
  1  the check could not be completed, including a missing local artifact
  2  differs: the contract runs different bytecode
  3  the contract is not tracked on the network, or not on-chain`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := newApp(cmd.Context(), appOptions{})
			if err != nil {
				return err
			}
			defer a.Close()

			result, err := a.service.Verify(cmd.Context(), deploy.VerifyRequest{
				Alias:   args[0],
				Network: flags.network,
			})
			if err != nil {
				return err
			}
			if err := printVerify(cmd.OutOrStdout(), result); err != nil {
				return err
			}
			if err := verifyExit(result); err != nil {
				// Printed already; this only selects the exit code.
				cmd.SilenceErrors = true
				return err
			}
			return nil
		},
	}
	attachAliasCompletion(cmd)
	return cmd
}

// verifyExit maps an outcome to the error that selects its exit code.
func verifyExit(r *deploy.VerifyResult) error {
	switch r.Outcome {
	case deploy.VerifyMatch:
		return nil
	case deploy.VerifyUnavailable:
		return &unavailableError{detail: r.Detail}
	default:
		return &driftError{detail: r.Detail}
	}
}

func printVerify(w io.Writer, r *deploy.VerifyResult) error {
	if flags.jsonOutput {
		return printJSON(w, r)
	}
	fmt.Fprintf(w, "%s\n\n", r.Detail)
	fmt.Fprintf(w, "  Alias         %s\n", r.Alias)
	fmt.Fprintf(w, "  Network       %s\n", r.Network)
	if r.ContractID != "" {
		fmt.Fprintf(w, "  Contract ID   %s\n", r.ContractID)
	}
	fmt.Fprintf(w, "  Outcome       %s\n", r.Outcome)
	fmt.Fprintf(w, "  Local build   %s\n", r.LocalWasmHash)
	if r.LiveWasmHash != "" {
		fmt.Fprintf(w, "  On-chain      %s\n", r.LiveWasmHash)
	}
	return nil
}
