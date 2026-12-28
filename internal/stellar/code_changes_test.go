package stellar

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stellar/go-stellar-sdk/keypair"
	protocol "github.com/stellar/go-stellar-sdk/protocols/rpc"
	"github.com/stellar/go-stellar-sdk/toid"
	"github.com/stellar/go-stellar-sdk/txnbuild"
	"github.com/stellar/go-stellar-sdk/xdr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const changeContract = "CC4HM3JDB3CODOS2G3AO6DPKQKGMA5WWJPN6IPHVE7F62AC7FJBB6FPX"

// realCodeChange is an event testnet returned for ledger 6484094.
func realCodeChange() protocol.EventInfo {
	return protocol.EventInfo{
		EventType: "system", Ledger: 6484094, LedgerClosedAt: "2026-12-28T07:48:51Z",
		ContractID:      changeContract,
		ID:              "0027848971674271744-0000000000",
		TransactionHash: "886fe2a4367fd2b6246bf7fc0b908dd596dcd2b9c8cfa611889cc7fae0d34537",
		TopicXDR: []string{
			"AAAADwAAABFleGVjdXRhYmxlX3VwZGF0ZQAAAA==",
			"AAAAEAAAAAEAAAACAAAADwAAAARXYXNtAAAADQAAACCXcP8M0M7vqJCojfrr0Amnd4WSQnu1fnWmPHFPRcmrzA==",
			"AAAAEAAAAAEAAAACAAAADwAAAARXYXNtAAAADQAAACD6OeMWLhZ6eJdbKwZ05e8vEsppFxf45PLxjw3EOHTP1A==",
		},
		ValueXDR: "AAAAEAAAAAEAAAAA",
	}
}

func TestParseCodeChangeDecodesARealEvent(t *testing.T) {
	change, err := parseCodeChange(realCodeChange())
	require.NoError(t, err)
	assert.Equal(t, "9770ff0cd0ceefa890a88dfaebd009a7778592427bb57e75a63c714f45c9abcc", change.FromWasmHash)
	assert.Equal(t, "fa39e3162e167a78975b2b0674e5ef2f12ca691717f8e4f2f18f0dc43874cfd4", change.ToWasmHash)
	assert.Equal(t, uint32(6484094), change.Ledger)
	assert.Equal(t, "2026-12-28T07:48:51Z", change.ClosedAt.Format("2006-01-02T15:04:05Z07:00"))
}

func TestParseCodeChangeRejectsMalformedEvents(t *testing.T) {
	for name, mutate := range map[string]func(*protocol.EventInfo){
		"missing topic":  func(e *protocol.EventInfo) { e.TopicXDR = e.TopicXDR[:2] },
		"invalid xdr":    func(e *protocol.EventInfo) { e.TopicXDR[1] = "!!" },
		"not a vector":   func(e *protocol.EventInfo) { e.TopicXDR[2] = e.TopicXDR[0] },
		"bad close time": func(e *protocol.EventInfo) { e.LedgerClosedAt = "yesterday" },
	} {
		t.Run(name, func(t *testing.T) {
			event := realCodeChange()
			mutate(&event)
			_, err := parseCodeChange(event)
			assert.Error(t, err)
		})
	}
}

// rpcStub answers JSON-RPC methods from handler and records getEvents params.
func rpcStub(t *testing.T, handler func(method string, params json.RawMessage) any) *RPCClient {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": request.ID, "result": handler(request.Method, request.Params),
		})
	}))
	t.Cleanup(server.Close)
	client, err := NewRPCClient(RPCOptions{URL: server.URL, NetworkPassphrase: "test"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func cursorAt(ledger int32) string {
	return fmt.Sprintf("%019d-4294967295", toid.New(ledger, 0, 0).ToInt64())
}

// An RPC scans a limited number of ledgers per request, so a page can be empty
// while later ones are not. Stopping at the first empty page would miss changes.
func TestCodeChangesReadsPastEmptyPages(t *testing.T) {
	var requests []string
	client := rpcStub(t, func(method string, params json.RawMessage) any {
		if method == "getHealth" {
			return protocol.GetHealthResponse{Status: "healthy", OldestLedger: 6470000, LatestLedger: 6490000}
		}
		requests = append(requests, string(params))
		response := protocol.GetEventsResponse{
			Events: []protocol.EventInfo{}, LatestLedger: 6490000, OldestLedger: 6470000,
		}
		switch len(requests) {
		case 1:
			response.Cursor = cursorAt(6480000)
		case 2:
			response.Cursor = cursorAt(6490000)
			response.Events = append(response.Events, realCodeChange())
		default:
			t.Errorf("unexpected request %d", len(requests))
		}
		return response
	})

	got, err := client.CodeChanges(context.Background(), changeContract)
	require.NoError(t, err)
	require.Len(t, got.Changes, 1)
	assert.Equal(t, uint32(6470002), got.OldestLedger)
	assert.Equal(t, uint32(6490000), got.LatestLedger)

	require.Len(t, requests, 2)
	assert.Contains(t, requests[0], `"type":"system"`)
	assert.Contains(t, requests[0], changeContract)
	assert.Contains(t, requests[0], `"startLedger":6470002`)
	assert.NotContains(t, requests[1], "startLedger", "a cursor request must not repeat the range")
	assert.Contains(t, requests[1], strings.SplitN(cursorAt(6480000), "-", 2)[0])
}

func authorizedEnvelope(t *testing.T, source string, credentials ...xdr.SorobanCredentials) string {
	t.Helper()
	op, err := InvokeOp(changeContract, "upgrade", []xdr.ScVal{UpgradeArg(xdr.Hash{1})}, source)
	require.NoError(t, err)
	for _, c := range credentials {
		op.Auth = append(op.Auth, xdr.SorobanAuthorizationEntry{
			Credentials: c,
			RootInvocation: xdr.SorobanAuthorizedInvocation{Function: xdr.SorobanAuthorizedFunction{
				Type:       xdr.SorobanAuthorizedFunctionTypeSorobanAuthorizedFunctionTypeContractFn,
				ContractFn: op.HostFunction.InvokeContract,
			}},
		})
	}
	tx, err := Build(BuildParams{
		Source: &txnbuild.SimpleAccount{AccountID: source, Sequence: 1}, Operation: op, BaseFee: 100,
	})
	require.NoError(t, err)
	encoded, err := tx.Base64()
	require.NoError(t, err)
	return encoded
}

func TestAuthorsFromEnvelope(t *testing.T) {
	relayer, admin := keypair.MustRandom().Address(), keypair.MustRandom().Address()
	adminAddress := xdr.ScAddress{Type: xdr.ScAddressTypeScAddressTypeAccount, AccountId: xdr.MustAddressPtr(admin)}
	contractAddress, err := ContractAddress(changeContract)
	require.NoError(t, err)

	bySource := xdr.SorobanCredentials{Type: xdr.SorobanCredentialsTypeSorobanCredentialsSourceAccount}
	byAdmin := xdr.SorobanCredentials{
		Type:    xdr.SorobanCredentialsTypeSorobanCredentialsAddress,
		Address: &xdr.SorobanAddressCredentials{Address: adminAddress, Signature: xdr.ScVal{Type: xdr.ScValTypeScvVoid}},
	}
	byContract := xdr.SorobanCredentials{
		Type:      xdr.SorobanCredentialsTypeSorobanCredentialsAddressV2,
		AddressV2: &xdr.SorobanAddressCredentials{Address: contractAddress, Signature: xdr.ScVal{Type: xdr.ScValTypeScvVoid}},
	}

	for name, tc := range map[string]struct {
		credentials []xdr.SorobanCredentials
		want        []string
	}{
		"no authorization":           {nil, nil},
		"the submitter":              {[]xdr.SorobanCredentials{bySource, bySource}, []string{relayer}},
		"an admin via a relayer":     {[]xdr.SorobanCredentials{byAdmin}, []string{admin}},
		"a contract, credentials v2": {[]xdr.SorobanCredentials{byContract}, []string{changeContract}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := authorsFromEnvelope(authorizedEnvelope(t, relayer, tc.credentials...))
			require.NoError(t, err)
			assert.Equal(t, relayer, got.Source)
			assert.Equal(t, tc.want, got.Authorizers)
		})
	}
}
