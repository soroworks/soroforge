package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/soroworks/soroforge/internal/config"
	"github.com/soroworks/soroforge/internal/demo"
	"github.com/soroworks/soroforge/internal/stellar"
	"github.com/spf13/cobra"
	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/xdr"
)

const (
	demoRPCURL     = "https://soroban-testnet.stellar.org"
	demoPassphrase = "Test SDF Network ; September 2015"
	demoAlias      = "counter"
	demoTimeout    = 10 * time.Minute
)

// demoConfig is the soroforge.yaml the demo runs against. The verb is the
// deployer's address, which becomes the contract's admin.
const demoConfig = `version: 1
default_network: testnet
networks:
  testnet:
    rpc_url: ` + demoRPCURL + `
    passphrase: "` + demoPassphrase + `"
    friendbot_url: https://friendbot.stellar.org
    explorer_url: https://stellar.expert/explorer/testnet
contracts:
  ` + demoAlias + `:
    wasm: ./counter.wasm
    constructor_args:
      - {type: address, value: %s}
`

func newDemoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "demo",
		Short: "Deploy, tamper with and repair a contract on testnet, with no setup",
		Long: `Run SoroForge's main commands against live Stellar testnet.

The demo creates a throwaway key, funds it from Friendbot, and deploys and
upgrades a small contract. It then replaces the contract's code without telling
SoroForge, and shows "status" and "blame" finding the change.

It needs an internet connection and nothing else. The key stays in memory, and
the config and database live in a temporary directory that is removed at the
end. The contract stays on testnet, so you can check every transaction.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			ctx, cancel := context.WithTimeout(ctx, demoTimeout)
			defer cancel()
			return runDemo(ctx, cmd.OutOrStdout())
		},
	}
}

func runDemo(ctx context.Context, w io.Writer) error {
	key, err := keypair.Random()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "soroforge-demo-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	// Run inside the project directory, so that the database URL can be
	// relative: an absolute path needs different URLs on Windows and Unix.
	previous, err := os.Getwd()
	if err != nil {
		return err
	}
	if err := os.Chdir(dir); err != nil {
		return err
	}
	defer func() { _ = os.Chdir(previous) }()

	wasmPath := filepath.Join(dir, "counter.wasm")
	if err := writeDemoProject(dir, wasmPath, key.Address()); err != nil {
		return err
	}
	if err := setDemoEnv(key.Seed()); err != nil {
		return err
	}

	demoStep(w, 1, "Set up a history database and a funded testnet key")
	if err := demoRun(ctx, w, 0, "migrate", "up"); err != nil {
		return err
	}
	if err := demoRun(ctx, w, 0, "fund"); err != nil {
		return err
	}

	demoStep(w, 2, "Deploy version 1, then upgrade to version 2")
	if err := demoRun(ctx, w, 0, "deploy", demoAlias, "--notes", "Release v1"); err != nil {
		return err
	}
	if err := os.WriteFile(wasmPath, demo.CounterV2, 0o600); err != nil {
		return err
	}
	if err := demoRun(ctx, w, 0, "upgrade", demoAlias, "--notes", "Release v2"); err != nil {
		return err
	}
	if err := demoRun(ctx, w, 0, "status", demoAlias); err != nil {
		return err
	}

	demoStep(w, 3, "Change the contract's code without SoroForge")
	fmt.Fprintln(w, "\nThis is what a leaked admin key or a manual hotfix looks like: the demo calls")
	fmt.Fprintln(w, "the contract's upgrade function directly, and SoroForge's history is not told.")
	txHash, err := swapCodeDirectly(ctx, key.Seed(), stellar.WasmHash(demo.CounterV1))
	if err != nil {
		return fmt.Errorf("change the contract's code directly: %w", err)
	}
	fmt.Fprintf(w, "\nCode replaced in transaction\n  %s\n", txHash)

	demoStep(w, 4, "Find out that it changed, and which transaction did it")
	if err := demoRun(ctx, w, exitCodeDrift, "status", demoAlias); err != nil {
		return err
	}
	if err := demoRun(ctx, w, exitCodeDrift, "blame", demoAlias); err != nil {
		return err
	}

	demoStep(w, 5, "Put version 2 back")
	if err := demoRun(ctx, w, 0, "upgrade", demoAlias, "--notes", "Restore v2"); err != nil {
		return err
	}
	if err := demoRun(ctx, w, 0, "status", demoAlias); err != nil {
		return err
	}
	fmt.Fprintln(w, "\nStatus is clean again, but blame still reports the unrecorded change:")
	if err := demoRun(ctx, w, exitCodeDrift, "blame", demoAlias); err != nil {
		return err
	}

	fmt.Fprintln(w, "\nDemo finished. Every transaction above is on Stellar testnet.")
	return nil
}

func writeDemoProject(dir, wasmPath, admin string) error {
	if err := os.WriteFile(wasmPath, demo.CounterV1, 0o600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "soroforge.yaml"), []byte(fmt.Sprintf(demoConfig, admin)), 0o600)
}

// setDemoEnv points this process at the demo project in the current directory. Existing SoroForge
// settings are cleared first, so the demo can never use a real key or database.
func setDemoEnv(seed string) error {
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "SOROFORGE_") {
			if err := os.Unsetenv(name); err != nil {
				return err
			}
		}
	}
	return errors.Join(
		os.Setenv(config.EnvConfigPath, "soroforge.yaml"),
		os.Setenv(config.EnvDatabaseURL, "sqlite://history.db"),
		os.Setenv(config.EnvSecretKey, seed),
	)
}

func demoStep(w io.Writer, n int, title string) {
	fmt.Fprintf(w, "\n=== %d. %s ===\n", n, title)
}

// demoRun runs one real soroforge command and checks its exit code.
func demoRun(ctx context.Context, w io.Writer, wantExit int, args ...string) error {
	shown := make([]string, len(args))
	for i, arg := range args {
		shown[i] = arg
		if strings.Contains(arg, " ") {
			shown[i] = `"` + arg + `"`
		}
	}
	line := "soroforge " + strings.Join(shown, " ")
	fmt.Fprintf(w, "\n$ %s\n", line)

	root := newRootCmd()
	root.SetOut(w)
	root.SetArgs(append([]string{"--log-level", "warn"}, args...))
	root.SilenceErrors = true
	err := root.ExecuteContext(ctx)
	if got := exitCode(err); got != wantExit {
		if err != nil {
			return fmt.Errorf("%s: %w", line, err)
		}
		return fmt.Errorf("%s: exit code %d, expected %d", line, got, wantExit)
	}
	if wantExit != 0 {
		fmt.Fprintf(w, "(exit code %d)\n", wantExit)
	}
	return nil
}

// swapCodeDirectly calls the demo contract's upgrade function without going
// through the deploy service, so nothing is recorded.
func swapCodeDirectly(ctx context.Context, seed string, hash xdr.Hash) (string, error) {
	a, err := newApp(ctx, appOptions{})
	if err != nil {
		return "", err
	}
	defer a.Close()
	tracked, err := a.store.GetContract(ctx, "testnet", demoAlias)
	if err != nil {
		return "", err
	}

	client, err := stellar.NewRPCClient(stellar.RPCOptions{URL: demoRPCURL, NetworkPassphrase: demoPassphrase})
	if err != nil {
		return "", err
	}
	defer func() { _ = client.Close() }()
	signer, err := stellar.NewKeypairSigner(seed)
	if err != nil {
		return "", err
	}

	op, err := stellar.InvokeOp(tracked.ContractID, "upgrade", []xdr.ScVal{stellar.UpgradeArg(hash)}, signer.Address())
	if err != nil {
		return "", err
	}
	source, err := client.LoadAccount(ctx, signer.Address())
	if err != nil {
		return "", err
	}
	tx, err := stellar.Build(stellar.BuildParams{Source: source, Operation: op, BaseFee: 100})
	if err != nil {
		return "", err
	}
	unsigned, err := tx.Base64()
	if err != nil {
		return "", err
	}
	sim, err := client.Simulate(ctx, unsigned)
	if err != nil {
		return "", err
	}
	assembled, err := stellar.Assemble(tx, sim)
	if err != nil {
		return "", err
	}
	signed, err := signer.Sign(demoPassphrase, assembled)
	if err != nil {
		return "", err
	}
	signedXDR, err := signed.Base64()
	if err != nil {
		return "", err
	}
	sent, err := client.Send(ctx, signedXDR)
	if err != nil {
		return "", err
	}
	if sent.Status != stellar.SendStatusPending {
		return "", fmt.Errorf("submission was not accepted: %s", sent.Status)
	}
	result, err := client.AwaitTransaction(ctx, sent.Hash)
	if err != nil {
		return "", err
	}
	if !result.Succeeded() {
		return "", fmt.Errorf("transaction %s: %s", sent.Hash, result.Status)
	}
	return sent.Hash, nil
}
