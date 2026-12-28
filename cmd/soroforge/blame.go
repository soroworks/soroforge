package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/spf13/cobra"
)

func newBlameCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "blame <alias>",
		Short: "Show which transactions changed a contract's code, and who sent them",
		Long: `List every on-chain replacement of a contract's code, newest first, and mark
the ones SoroForge did not make.

"status" compares hashes at one moment. "blame" reads the event the Soroban host
emits each time code is replaced, so it names the transaction, the account that
sent it and the addresses that authorized it. It also finds code that was
swapped and then swapped back, which "status" reports as in sync.

The search covers the RPC endpoint's event retention, typically seven days. The
output states the ledgers searched. No signing key is needed.

Exit codes:
  0  every change found is recorded, and the live code matches the record
  1  the check could not be completed
  2  a change was made outside SoroForge, or the contract is not in sync`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := newApp(cmd.Context(), appOptions{})
			if err != nil {
				return err
			}
			defer a.Close()

			result, err := a.service.Blame(cmd.Context(), deploy.BlameRequest{
				Alias:   args[0],
				Network: flags.network,
			})
			if err != nil {
				return err
			}
			if err := printBlame(cmd.OutOrStdout(), result); err != nil {
				return err
			}
			if !result.Clean() {
				// Printed already; this only selects the exit code.
				cmd.SilenceErrors = true
				return &driftError{detail: result.Detail}
			}
			return nil
		},
	}
	attachAliasCompletion(cmd)
	return cmd
}

var originLabels = map[deploy.ChangeOrigin]string{
	deploy.OriginRecorded:       "recorded",
	deploy.OriginUnrecorded:     "NOT RECORDED",
	deploy.OriginBeforeTracking: "before tracking",
}

func printBlame(w io.Writer, r *deploy.BlameResult) error {
	if flags.jsonOutput {
		return printJSON(w, r)
	}

	fmt.Fprintf(w, "%s\n\n", r.Detail)
	fmt.Fprintf(w, "  Contract ID   %s\n", r.ContractID)
	fmt.Fprintf(w, "  State         %s\n", r.State)
	fmt.Fprintf(w, "  Searched      ledgers %d to %d\n", r.SearchedFromLedger, r.SearchedToLedger)

	for _, c := range r.Changes {
		fmt.Fprintf(w, "\n%s  %s  ledger %d\n", originLabels[c.Origin], formatTime(c.ClosedAt), c.Ledger)
		fmt.Fprintf(w, "  Code          %s -> %s\n", shortHash(c.FromWasmHash), shortHash(c.ToWasmHash))
		if c.Submitter != "" {
			fmt.Fprintf(w, "  Sent by       %s\n", c.Submitter)
		}
		if len(c.Authorizers) > 0 {
			fmt.Fprintf(w, "  Authorized by %s\n", strings.Join(c.Authorizers, ", "))
		}
		if c.Notes != "" {
			fmt.Fprintf(w, "  Notes         %s\n", c.Notes)
		}
		fmt.Fprintf(w, "  Transaction   %s\n", c.TxHash)
		if c.TxURL != "" {
			fmt.Fprintf(w, "                %s\n", c.TxURL)
		}
	}
	return nil
}
