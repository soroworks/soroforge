package deploy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/soroworks/soroforge/internal/stellar"
	"github.com/soroworks/soroforge/internal/store"
)

// ChangeOrigin says whether SoroForge can account for a code change.
type ChangeOrigin string

const (
	// OriginRecorded means SoroForge made the change: its transaction is in
	// the contract's history.
	OriginRecorded ChangeOrigin = "recorded"

	// OriginUnrecorded means the code was replaced some other way after
	// SoroForge started tracking the contract.
	OriginUnrecorded ChangeOrigin = "unrecorded"

	// OriginBeforeTracking means the change predates SoroForge's first record,
	// as for a contract adopted with `soroforge track`.
	OriginBeforeTracking ChangeOrigin = "before_tracking"
)

// BlameRequest asks who changed a contract's code.
type BlameRequest struct {
	Alias   string `json:"alias"`
	Network string `json:"network,omitempty"`
}

// BlameChange is one on-chain code replacement and what SoroForge knows of it.
type BlameChange struct {
	Origin       ChangeOrigin `json:"origin"`
	FromWasmHash string       `json:"from_wasm_hash"`
	ToWasmHash   string       `json:"to_wasm_hash"`
	Ledger       uint32       `json:"ledger"`
	ClosedAt     time.Time    `json:"closed_at"`
	TxHash       string       `json:"tx_hash"`
	TxURL        string       `json:"tx_url,omitempty"`

	// Submitter is the account that sent the transaction, and Authorizers are
	// the addresses that approved the change on-chain. Both are empty when the
	// endpoint no longer has the transaction.
	Submitter   string   `json:"submitter,omitempty"`
	Authorizers []string `json:"authorizers,omitempty"`

	// Notes is the operator's note, for a recorded change.
	Notes string `json:"notes,omitempty"`
}

// BlameResult is a contract's code history as the ledger tells it.
type BlameResult struct {
	Alias      string `json:"alias"`
	Network    string `json:"network"`
	ContractID string `json:"contract_id"`

	// Changes is ordered newest first, like History.
	Changes []BlameChange `json:"changes"`

	// Unrecorded counts the changes SoroForge cannot account for.
	Unrecorded int `json:"unrecorded"`

	// State is the current drift check. A contract can be in sync and still
	// have unrecorded changes, if its code was swapped and swapped back.
	State State `json:"state"`

	// SearchedFromLedger and SearchedToLedger bound what was searched. RPC
	// endpoints keep events for a limited time, typically seven days.
	SearchedFromLedger uint32 `json:"searched_from_ledger"`
	SearchedToLedger   uint32 `json:"searched_to_ledger"`

	Detail string `json:"detail"`
}

// Clean reports whether every change is accounted for and the live code
// matches the record.
func (r BlameResult) Clean() bool { return r.Unrecorded == 0 && r.State == StateInSync }

// Blame finds every transaction that replaced a tracked contract's code and
// marks those SoroForge did not make. It needs no signing key.
//
// Status compares two hashes at one moment, so it can say that a contract
// drifted but not how, and it cannot see code that was swapped and swapped
// back. Blame reads the system event the Soroban host emits on every
// replacement, which a contract can neither forge nor suppress.
func (s *Service) Blame(ctx context.Context, req BlameRequest) (*BlameResult, error) {
	r, err := s.resolve(req.Network, req.Alias)
	if err != nil {
		return nil, err
	}
	tracked, err := s.trackedContract(ctx, r)
	if err != nil {
		return nil, err
	}
	reader, ok := r.Client.(stellar.CodeHistoryReader)
	if !ok {
		return nil, errors.New("this RPC client cannot read contract code history")
	}

	history, err := s.store.History(ctx, r.NetworkName, r.Alias)
	if err != nil {
		return nil, err
	}
	recorded := make(map[string]store.Deployment, len(history))
	var trackedSince uint32
	for _, d := range history {
		if d.ContractID != tracked.ContractID {
			continue // an earlier contract that used the same alias
		}
		if d.TxHash != "" {
			recorded[d.TxHash] = d
		}
		if d.Ledger != 0 && (trackedSince == 0 || d.Ledger < trackedSince) {
			trackedSince = d.Ledger
		}
	}

	onChain, err := reader.CodeChanges(ctx, tracked.ContractID)
	if err != nil {
		return nil, fmt.Errorf("read code history of %s on %s: %w", r.Alias, r.NetworkName, err)
	}
	status, err := checkTracked(ctx, r.Client, tracked)
	if err != nil {
		return nil, err
	}

	result := &BlameResult{
		Alias:              r.Alias,
		Network:            r.NetworkName,
		ContractID:         tracked.ContractID,
		Changes:            make([]BlameChange, 0, len(onChain.Changes)),
		State:              status.State,
		SearchedFromLedger: onChain.OldestLedger,
		SearchedToLedger:   onChain.LatestLedger,
	}
	for i := len(onChain.Changes) - 1; i >= 0; i-- {
		c := onChain.Changes[i]
		change := BlameChange{
			Origin:       OriginUnrecorded,
			FromWasmHash: c.FromWasmHash,
			ToWasmHash:   c.ToWasmHash,
			Ledger:       c.Ledger,
			ClosedAt:     c.ClosedAt,
			TxHash:       c.TxHash,
			TxURL:        r.Network.TransactionExplorerURL(c.TxHash),
		}
		if d, ok := recorded[c.TxHash]; ok {
			change.Origin = OriginRecorded
			change.Notes = d.Notes
		} else if c.Ledger < trackedSince {
			change.Origin = OriginBeforeTracking
		} else {
			result.Unrecorded++
		}

		// The change itself is already proven, so a transaction that cannot be
		// read costs the names, not the finding.
		authors, err := reader.TransactionAuthors(ctx, c.TxHash)
		if err != nil {
			s.log.Warn("could not read who made a change", "tx_hash", c.TxHash, "error", err)
		}
		change.Submitter = authors.Source
		change.Authorizers = authors.Authorizers
		result.Changes = append(result.Changes, change)
	}
	result.Detail = blameDetail(result)
	return result, nil
}

// blameDetail explains a result in a sentence.
func blameDetail(r *BlameResult) string {
	switch {
	case r.Unrecorded > 0 && r.State == StateInSync:
		return fmt.Sprintf(
			"%s on %s runs the recorded code now, but it was changed outside SoroForge %s",
			r.Alias, r.Network, times(r.Unrecorded))
	case r.Unrecorded > 0:
		return fmt.Sprintf("%s on %s was changed outside SoroForge %s",
			r.Alias, r.Network, times(r.Unrecorded))
	case r.State == StateDrift:
		return fmt.Sprintf(
			"%s on %s has drifted, but the change is older than ledger %d, where this RPC endpoint's events begin",
			r.Alias, r.Network, r.SearchedFromLedger)
	case r.State != StateInSync:
		return fmt.Sprintf("%s on %s is %s; no code changes were made outside SoroForge since ledger %d",
			r.Alias, r.Network, r.State, r.SearchedFromLedger)
	default:
		return fmt.Sprintf("SoroForge accounts for every code change to %s on %s since ledger %d",
			r.Alias, r.Network, r.SearchedFromLedger)
	}
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}
