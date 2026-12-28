package stellar

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	protocol "github.com/stellar/go-stellar-sdk/protocols/rpc"
	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/xdr"
)

// executableUpdateTopic is the first topic of the system event the Soroban host
// emits whenever a contract's executable is replaced. Contracts cannot emit
// system events themselves, so one is proof that the code was replaced.
const executableUpdateTopic = "executable_update"

const (
	codeChangePageSize = 100

	// maxCodeChangePages stops a misbehaving endpoint from being polled
	// forever. An RPC scans about 10,000 ledgers per request, so a full
	// seven-day window takes around 13.
	maxCodeChangePages = 500
)

// CodeChange is one replacement of a contract's bytecode, as the ledger saw it.
type CodeChange struct {
	// FromWasmHash and ToWasmHash are hex, or a description in the rare case
	// where the executable was not an uploaded WASM.
	FromWasmHash string
	ToWasmHash   string
	Ledger       uint32
	ClosedAt     time.Time
	TxHash       string
}

// CodeChanges is every replacement an endpoint still remembers.
type CodeChanges struct {
	// Changes is ordered oldest first.
	Changes []CodeChange

	// OldestLedger and LatestLedger bound the search. Changes before
	// OldestLedger have left the endpoint's retention window and are unknown.
	OldestLedger uint32
	LatestLedger uint32
}

// TxAuthors says who is behind a transaction.
type TxAuthors struct {
	// Source is the account that submitted the transaction.
	Source string

	// Authorizers are the addresses whose Soroban authorization it carried.
	// With a relayer these differ from Source, and they are the ones that
	// approved the change.
	Authorizers []string
}

// CodeHistoryReader is implemented by clients that can look up how a
// contract's bytecode changed. It is separate from Client because only
// `soroforge blame` needs it.
type CodeHistoryReader interface {
	// CodeChanges returns the contract's code replacements within the
	// endpoint's retention window.
	CodeChanges(ctx context.Context, contractID string) (CodeChanges, error)

	// TransactionAuthors reports who submitted and authorized a transaction.
	TransactionAuthors(ctx context.Context, txHash string) (TxAuthors, error)
}

var _ CodeHistoryReader = (*RPCClient)(nil)

// CodeChanges implements CodeHistoryReader with getEvents, paging through the
// endpoint's whole retention window.
func (c *RPCClient) CodeChanges(ctx context.Context, contractID string) (CodeChanges, error) {
	health, err := c.rpc.GetHealth(ctx)
	if err != nil {
		return CodeChanges{}, fmt.Errorf("getHealth: %w", err)
	}

	// The oldest ledger can be pruned between the two calls, so start just
	// after it.
	start := min(health.OldestLedger+2, health.LatestLedger)
	filter, err := codeChangeFilter(contractID)
	if err != nil {
		return CodeChanges{}, err
	}

	out := CodeChanges{OldestLedger: start}
	request := protocol.GetEventsRequest{
		StartLedger: start,
		Filters:     []protocol.EventFilter{filter},
		Pagination:  &protocol.PaginationOptions{Limit: codeChangePageSize},
	}

	previous := ""
	for range maxCodeChangePages {
		page, err := c.rpc.GetEvents(ctx, request)
		if err != nil {
			return CodeChanges{}, fmt.Errorf("getEvents: %w", err)
		}
		out.LatestLedger = page.LatestLedger

		for _, event := range page.Events {
			change, err := parseCodeChange(event)
			if err != nil {
				return CodeChanges{}, err
			}
			out.Changes = append(out.Changes, change)
		}

		// A page can be empty with more to come: the RPC limits how many
		// ledgers it scans per request. Only the cursor says when it is done.
		if page.Cursor == "" || page.Cursor == previous {
			return out, nil
		}
		cursor, err := protocol.ParseCursor(page.Cursor)
		if err != nil {
			return CodeChanges{}, fmt.Errorf("getEvents: %w", err)
		}
		if cursor.Ledger >= page.LatestLedger && len(page.Events) < codeChangePageSize {
			return out, nil
		}
		previous = page.Cursor
		request.StartLedger = 0
		request.Pagination = &protocol.PaginationOptions{Limit: codeChangePageSize, Cursor: &cursor}
	}
	return CodeChanges{}, fmt.Errorf("getEvents: gave up after %d pages", maxCodeChangePages)
}

// codeChangeFilter matches a contract's executable_update system events.
func codeChangeFilter(contractID string) (protocol.EventFilter, error) {
	symbol := xdr.ScSymbol(executableUpdateTopic)
	topic, err := xdr.MarshalBase64(xdr.ScVal{Type: xdr.ScValTypeScvSymbol, Sym: &symbol})
	if err != nil {
		return protocol.EventFilter{}, fmt.Errorf("encode event topic: %w", err)
	}
	view, err := xdr.ViewFromBase64[xdr.ScValView](topic)
	if err != nil {
		return protocol.EventFilter{}, fmt.Errorf("encode event topic: %w", err)
	}

	rest := protocol.WildCardZeroOrMore
	return protocol.EventFilter{
		EventType:   protocol.EventTypeSet{protocol.EventTypeSystem: nil},
		ContractIDs: []string{contractID},
		Topics:      []protocol.TopicFilter{{{ScVal: view}, {Wildcard: &rest}}},
	}, nil
}

// parseCodeChange decodes ["executable_update", old executable, new executable].
func parseCodeChange(event protocol.EventInfo) (CodeChange, error) {
	if len(event.TopicXDR) != 3 {
		return CodeChange{}, fmt.Errorf(
			"event %s: expected 3 topics in %s, got %d", event.ID, executableUpdateTopic, len(event.TopicXDR))
	}
	from, err := executableFromTopic(event.TopicXDR[1])
	if err != nil {
		return CodeChange{}, fmt.Errorf("event %s: old executable: %w", event.ID, err)
	}
	to, err := executableFromTopic(event.TopicXDR[2])
	if err != nil {
		return CodeChange{}, fmt.Errorf("event %s: new executable: %w", event.ID, err)
	}
	closedAt, err := time.Parse(time.RFC3339, event.LedgerClosedAt)
	if err != nil {
		return CodeChange{}, fmt.Errorf("event %s: close time: %w", event.ID, err)
	}
	return CodeChange{
		FromWasmHash: from,
		ToWasmHash:   to,
		Ledger:       uint32(event.Ledger), //nolint:gosec // G115: ledger sequences are never negative
		ClosedAt:     closedAt,
		TxHash:       event.TransactionHash,
	}, nil
}

// executableFromTopic reads an executable, encoded as [Symbol(kind), ...], and
// returns the hash for kind "Wasm" or the kind's name for anything else.
func executableFromTopic(topicB64 string) (string, error) {
	var val xdr.ScVal
	if err := xdr.SafeUnmarshalBase64(topicB64, &val); err != nil {
		return "", err
	}
	vec, ok := val.GetVec()
	if !ok || vec == nil || len(*vec) == 0 {
		return "", errors.New("not a vector")
	}
	kind, ok := (*vec)[0].GetSym()
	if !ok {
		return "", errors.New("no kind symbol")
	}
	if kind != "Wasm" {
		return string(kind), nil
	}
	if len(*vec) < 2 {
		return "", errors.New("no wasm hash")
	}
	raw, ok := (*vec)[1].GetBytes()
	if !ok || len(raw) != len(xdr.Hash{}) {
		return "", errors.New("malformed wasm hash")
	}
	return HashHex(xdr.Hash(raw)), nil
}

// TransactionAuthors implements CodeHistoryReader.
func (c *RPCClient) TransactionAuthors(ctx context.Context, txHash string) (TxAuthors, error) {
	resp, err := c.rpc.GetTransaction(ctx, protocol.GetTransactionRequest{Hash: txHash})
	if err != nil {
		return TxAuthors{}, fmt.Errorf("getTransaction %s: %w", txHash, err)
	}
	if resp.Status == protocol.TransactionStatusNotFound {
		return TxAuthors{}, fmt.Errorf("getTransaction %s: not found", txHash)
	}
	return authorsFromEnvelope(resp.EnvelopeXDR)
}

// authorsFromEnvelope reads the submitter and authorizers out of an envelope.
func authorsFromEnvelope(envelopeB64 string) (TxAuthors, error) {
	var envelope xdr.TransactionEnvelope
	if err := xdr.SafeUnmarshalBase64(envelopeB64, &envelope); err != nil {
		return TxAuthors{}, fmt.Errorf("decode transaction envelope: %w", err)
	}

	// For a fee bump this is the inner transaction's source, not the account
	// that only paid the fee.
	source := envelope.SourceAccount().ToAccountId().Address()
	authors := TxAuthors{Source: source}
	add := func(address string) {
		if !slices.Contains(authors.Authorizers, address) {
			authors.Authorizers = append(authors.Authorizers, address)
		}
	}

	for _, op := range envelope.Operations() {
		invoke, ok := op.Body.GetInvokeHostFunctionOp()
		if !ok {
			continue
		}
		opSource := source
		if op.SourceAccount != nil {
			opSource = op.SourceAccount.ToAccountId().Address()
		}
		for _, entry := range invoke.Auth {
			address := credentialsAddress(entry.Credentials)
			if address == nil {
				add(opSource)
				continue
			}
			text, err := addressString(*address)
			if err != nil {
				return TxAuthors{}, err
			}
			add(text)
		}
	}
	return authors, nil
}

// credentialsAddress returns the address that authorized an entry, or nil when
// the operation's source account did.
func credentialsAddress(credentials xdr.SorobanCredentials) *xdr.ScAddress {
	switch {
	case credentials.Address != nil:
		return &credentials.Address.Address
	case credentials.AddressV2 != nil:
		return &credentials.AddressV2.Address
	case credentials.AddressWithDelegates != nil:
		return &credentials.AddressWithDelegates.AddressCredentials.Address
	default:
		return nil
	}
}

func addressString(address xdr.ScAddress) (string, error) {
	switch {
	case address.AccountId != nil:
		return address.AccountId.Address(), nil
	case address.ContractId != nil:
		return strkey.Encode(strkey.VersionByteContract, address.ContractId[:])
	default:
		return "", fmt.Errorf("unsupported authorizing address type %s", address.Type)
	}
}
