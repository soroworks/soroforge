package main

import (
	"fmt"
	"os"

	"github.com/soroworks/soroforge/internal/deploy"
	"github.com/spf13/cobra"
)

func newInvokeCmd() *cobra.Command {
	var (
		dryRun    bool
		yes       bool
		notes     string
		gitCommit string
	)

	cmd := &cobra.Command{
		Use:   "invoke <alias> <fn> [args...]",
		Short: "Invoke a function on a tracked contract",
		Long: `Call a function on a tracked contract using the deployer key.

The call is simulated, signed, submitted, and recorded in the deployment history
with the function name and arguments.

Arguments use the typed syntax:
  soroforge invoke counter increment
  soroforge invoke counter add u32:5
  soroforge invoke token transfer address:GB... u64:1000

Use --dry-run to simulate without submitting or recording anything.

On a network marked protected: true in soroforge.yaml, a real invoke prints
what will happen and requires you to type the network name. --yes skips the
prompt for CI; without a terminal on stdin and without --yes the command
refuses rather than hanging. --dry-run never prompts.`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			a, err := newApp(cmd.Context(), appOptions{
				requireSigner: true,
				storeOptional: dryRun,
			})
			if err != nil {
				return err
			}
			defer a.Close()

			networkName, network, err := a.cfg.Network(flags.network)
			if err != nil {
				return err
			}

			alias := args[0]
			fn := args[1]
			callArgs := args[2:]

			if err := confirmProtected(cmd.ErrOrStderr(), os.Stdin, stdinIsTerminal(),
				networkName, network, "invoke", fmt.Sprintf("%s.%s", alias, fn), yes, dryRun); err != nil {
				return err
			}

			result, err := a.service.Invoke(cmd.Context(), deploy.InvokeRequest{
				Alias:     alias,
				Network:   flags.network,
				Function:  fn,
				Args:      callArgs,
				Notes:     notes,
				DryRun:    dryRun,
				GitCommit: gitCommit,
				Actor:     "cli",
			})
			if err != nil {
				return err
			}
			return printInvokeResult(cmd.OutOrStdout(), result)
		},
	}

	cmd.Flags().BoolVar(&dryRun, "dry-run", false,
		"assemble and simulate without submitting or recording anything")
	cmd.Flags().BoolVar(&yes, "yes", false,
		"skip the typed confirmation on protected networks (for CI)")
	cmd.Flags().StringVar(&notes, "notes", "",
		"free-form note recorded with this invocation")
	cmd.Flags().StringVar(&gitCommit, "git-commit", "", "override the detected source commit")
	attachAliasCompletion(cmd)

	return cmd
}
