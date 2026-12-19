package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stellar/go-stellar-sdk/keypair"
	"github.com/stellar/go-stellar-sdk/strkey"
	"github.com/stellar/go-stellar-sdk/xdr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// argFromYAML decodes a single Arg from YAML, exercising the same path a real
// soroforge.yaml takes rather than constructing the struct directly.
func argFromYAML(t *testing.T, doc string) Arg {
	t.Helper()
	var arg Arg
	require.NoError(t, yaml.Unmarshal([]byte(doc), &arg))
	return arg
}

// scalarArgCases is the table TestArgToScValScalarTypes runs. It lives at
// package level so TestEveryRegisteredArgTypeHasATableCase can count the types
// it covers; the cases themselves are the test's own.
var scalarArgCases = map[string]struct {
	yaml     string
	wantType xdr.ScValType
	check    func(t *testing.T, v xdr.ScVal)
}{
	"bool true": {
		yaml:     "{type: bool, value: true}",
		wantType: xdr.ScValTypeScvBool,
		check:    func(t *testing.T, v xdr.ScVal) { assert.True(t, *v.B) },
	},
	"bool false": {
		yaml:     "{type: bool, value: false}",
		wantType: xdr.ScValTypeScvBool,
		check:    func(t *testing.T, v xdr.ScVal) { assert.False(t, *v.B) },
	},
	"void": {
		yaml:     "{type: void}",
		wantType: xdr.ScValTypeScvVoid,
	},
	"u32": {
		yaml:     "{type: u32, value: 4294967295}",
		wantType: xdr.ScValTypeScvU32,
		check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.Uint32(4294967295), *v.U32) },
	},
	"i32 negative": {
		yaml:     "{type: i32, value: -2147483648}",
		wantType: xdr.ScValTypeScvI32,
		check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.Int32(-2147483648), *v.I32) },
	},
	"u64 quoted beyond float precision": {
		// YAML numbers can lose precision through float64; quoting is the
		// documented way to pass a large integer exactly.
		yaml:     `{type: u64, value: "18446744073709551615"}`,
		wantType: xdr.ScValTypeScvU64,
		check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.Uint64(18446744073709551615), *v.U64) },
	},
	"i64 negative": {
		yaml:     "{type: i64, value: -9223372036854775808}",
		wantType: xdr.ScValTypeScvI64,
		check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.Int64(-9223372036854775808), *v.I64) },
	},
	"string": {
		yaml:     `{type: string, value: "MyToken"}`,
		wantType: xdr.ScValTypeScvString,
		check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.ScString("MyToken"), *v.Str) },
	},
	"symbol": {
		yaml:     "{type: symbol, value: transfer}",
		wantType: xdr.ScValTypeScvSymbol,
		check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.ScSymbol("transfer"), *v.Sym) },
	},
	"bytes hex": {
		yaml:     "{type: bytes, value: deadbeef}",
		wantType: xdr.ScValTypeScvBytes,
		check: func(t *testing.T, v xdr.ScVal) {
			assert.Equal(t, []byte{0xde, 0xad, 0xbe, 0xef}, []byte(*v.Bytes))
		},
	},
	"bytes with 0x prefix": {
		yaml:     "{type: bytes, value: 0xdeadbeef}",
		wantType: xdr.ScValTypeScvBytes,
		check: func(t *testing.T, v xdr.ScVal) {
			assert.Equal(t, []byte{0xde, 0xad, 0xbe, 0xef}, []byte(*v.Bytes))
		},
	},
	"unquoted integer read as string still parses": {
		yaml:     "{type: u32, value: 7}",
		wantType: xdr.ScValTypeScvU32,
		check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.Uint32(7), *v.U32) },
	},
	"timepoint": {
		yaml:     "{type: timepoint, value: 1700000000}",
		wantType: xdr.ScValTypeScvTimepoint,
		check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.TimePoint(1700000000), *v.Timepoint) },
	},
	"timepoint max": {
		yaml:     `{type: timepoint, value: "18446744073709551615"}`,
		wantType: xdr.ScValTypeScvTimepoint,
		check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.TimePoint(18446744073709551615), *v.Timepoint) },
	},
	"duration": {
		yaml:     "{type: duration, value: 3600}",
		wantType: xdr.ScValTypeScvDuration,
		check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.Duration(3600), *v.Duration) },
	},
	"duration max": {
		yaml:     `{type: duration, value: "18446744073709551615"}`,
		wantType: xdr.ScValTypeScvDuration,
		check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.Duration(18446744073709551615), *v.Duration) },
	},
}

func TestArgToScValScalarTypes(t *testing.T) {
	for name, tc := range scalarArgCases {
		t.Run(name, func(t *testing.T) {
			val, err := argFromYAML(t, tc.yaml).ToScVal()
			require.NoError(t, err)
			assert.Equal(t, tc.wantType, val.Type)
			if tc.check != nil {
				tc.check(t, val)
			}
			// Everything produced here is submitted as XDR, so it must encode.
			_, err = xdr.MarshalBase64(val)
			require.NoError(t, err)
		})
	}
}

// int128ArgCases is the table TestArgToScVal128BitIntegers runs, at package
// level for the same reason as scalarArgCases.
var int128ArgCases = map[string]struct {
	yaml   string
	wantHi any
	wantLo xdr.Uint64
}{
	"u128 zero": {
		yaml: `{type: u128, value: "0"}`, wantHi: xdr.Uint64(0), wantLo: 0,
	},
	"u128 fits in low word": {
		yaml:   `{type: u128, value: "18446744073709551615"}`,
		wantHi: xdr.Uint64(0), wantLo: 18446744073709551615,
	},
	"u128 spans both words": {
		yaml:   `{type: u128, value: "18446744073709551616"}`, // 2^64
		wantHi: xdr.Uint64(1), wantLo: 0,
	},
	"u128 maximum": {
		yaml:   `{type: u128, value: "340282366920938463463374607431768211455"}`,
		wantHi: xdr.Uint64(18446744073709551615), wantLo: 18446744073709551615,
	},
	"i128 positive": {
		yaml: `{type: i128, value: "1"}`, wantHi: xdr.Int64(0), wantLo: 1,
	},
	"i128 negative one": {
		// Two's complement: -1 is all bits set.
		yaml:   `{type: i128, value: "-1"}`,
		wantHi: xdr.Int64(-1), wantLo: 18446744073709551615,
	},
	"i128 minimum": {
		yaml:   `{type: i128, value: "-170141183460469231731687303715884105728"}`,
		wantHi: xdr.Int64(-9223372036854775808), wantLo: 0,
	},
}

// TestArgToScVal128BitIntegers runs the 128-bit table. The values are the ones
// a token contract actually takes, and the hi/lo split is easy to get wrong —
// particularly for negatives, which use two's complement rather than
// sign-magnitude.
func TestArgToScVal128BitIntegers(t *testing.T) {
	for name, tc := range int128ArgCases {
		t.Run(name, func(t *testing.T) {
			val, err := argFromYAML(t, tc.yaml).ToScVal()
			require.NoError(t, err)

			switch want := tc.wantHi.(type) {
			case xdr.Uint64:
				require.NotNil(t, val.U128)
				assert.Equal(t, want, val.U128.Hi)
				assert.Equal(t, tc.wantLo, val.U128.Lo)
			case xdr.Int64:
				require.NotNil(t, val.I128)
				assert.Equal(t, want, val.I128.Hi)
				assert.Equal(t, tc.wantLo, val.I128.Lo)
			}

			_, err = xdr.MarshalBase64(val)
			require.NoError(t, err)
		})
	}
}

func TestArgToScValAddresses(t *testing.T) {
	account := keypair.MustRandom().Address()

	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i)
	}
	contract, err := strkey.Encode(strkey.VersionByteContract, raw)
	require.NoError(t, err)

	t.Run("account G address", func(t *testing.T) {
		val, err := Arg{Type: ArgAddress, Value: NewValue(account)}.ToScVal()
		require.NoError(t, err)
		require.Equal(t, xdr.ScValTypeScvAddress, val.Type)
		assert.Equal(t, xdr.ScAddressTypeScAddressTypeAccount, val.Address.Type)
	})

	t.Run("contract C address", func(t *testing.T) {
		val, err := Arg{Type: ArgAddress, Value: NewValue(contract)}.ToScVal()
		require.NoError(t, err)
		require.Equal(t, xdr.ScValTypeScvAddress, val.Type)
		assert.Equal(t, xdr.ScAddressTypeScAddressTypeContract, val.Address.Type)
	})
}

func TestArgToScValNestedVec(t *testing.T) {
	val, err := argFromYAML(t, `
type: vec
value:
  - {type: u32, value: 1}
  - {type: string, value: "two"}
  - {type: vec, value: [{type: bool, value: true}]}
`).ToScVal()
	require.NoError(t, err)

	require.Equal(t, xdr.ScValTypeScvVec, val.Type)
	require.NotNil(t, val.Vec)
	items := **val.Vec
	require.Len(t, items, 3)
	assert.Equal(t, xdr.ScValTypeScvU32, items[0].Type)
	assert.Equal(t, xdr.ScValTypeScvString, items[1].Type)
	assert.Equal(t, xdr.ScValTypeScvVec, items[2].Type)

	_, err = xdr.MarshalBase64(val)
	require.NoError(t, err)
}

func TestArgToScValMap(t *testing.T) {
	val, err := argFromYAML(t, `
type: map
value:
  - key: {type: symbol, value: name}
    value: {type: string, value: "SoroForge"}
  - key: {type: symbol, value: decimals}
    value: {type: u32, value: 7}
`).ToScVal()
	require.NoError(t, err)

	require.Equal(t, xdr.ScValTypeScvMap, val.Type)
	require.NotNil(t, val.Map)
	entries := **val.Map
	require.Len(t, entries, 2)
	assert.Equal(t, xdr.ScSymbol("name"), *entries[0].Key.Sym)
	assert.Equal(t, xdr.ScString("SoroForge"), *entries[0].Val.Str)
}

// structuredArgCases is the table of container types — the ones whose
// interesting behaviour is recursion through the registry rather than scalar
// encoding. It is table-driven for the same reason as scalarArgCases: the
// registry coverage test must be able to see it.
var structuredArgCases = map[string]struct {
	yaml     string
	wantType xdr.ScValType
	check    func(t *testing.T, v xdr.ScVal)
}{
	"vec": {
		yaml: `
type: vec
value:
  - {type: u32, value: 1}
  - {type: string, value: two}
`,
		wantType: xdr.ScValTypeScvVec,
		check: func(t *testing.T, v xdr.ScVal) {
			// The item types are the proof of recursion: they were produced
			// by the same registry lookup as a top-level argument.
			items := **v.Vec
			require.Len(t, items, 2)
			assert.Equal(t, xdr.ScValTypeScvU32, items[0].Type)
			assert.Equal(t, xdr.ScValTypeScvString, items[1].Type)
		},
	},
	"map": {
		yaml: `
type: map
value:
  - key: {type: symbol, value: name}
    value: {type: string, value: SoroForge}
`,
		wantType: xdr.ScValTypeScvMap,
		check: func(t *testing.T, v xdr.ScVal) {
			entries := **v.Map
			require.Len(t, entries, 1)
			assert.Equal(t, xdr.ScSymbol("name"), *entries[0].Key.Sym)
			assert.Equal(t, xdr.ScString("SoroForge"), *entries[0].Val.Str)
		},
	},
}

// TestArgToScValContainerTypes runs the container table, including the nested
// lookups its check functions assert on.
func TestArgToScValContainerTypes(t *testing.T) {
	for name, tc := range structuredArgCases {
		t.Run(name, func(t *testing.T) {
			val, err := argFromYAML(t, tc.yaml).ToScVal()
			require.NoError(t, err)
			assert.Equal(t, tc.wantType, val.Type)
			if tc.check != nil {
				tc.check(t, val)
			}
			_, err = xdr.MarshalBase64(val)
			require.NoError(t, err)
		})
	}
}

func TestArgToScValXDREscapeHatch(t *testing.T) {
	// The escape hatch is what keeps an unsupported type from being a hard
	// block, so it must reproduce the value exactly.
	original := xdr.ScVal{Type: xdr.ScValTypeScvU32, U32: uint32Ptr(99)}
	encoded, err := xdr.MarshalBase64(original)
	require.NoError(t, err)

	val, err := Arg{Type: ArgXDR, Value: NewValue(encoded)}.ToScVal()
	require.NoError(t, err)
	assert.Equal(t, original, val)
}

// badInputArgCases is the table TestArgToScValRejectsBadInput runs, at
// package level for the same reason as scalarArgCases. Several of its rows are
// the only table-driven coverage their Arg type has (address, xdr).
var badInputArgCases = map[string]struct {
	arg     Arg
	wantErr string
}{
	"missing type": {
		arg:     Arg{Value: NewValue(1)},
		wantErr: "missing type",
	},
	"unknown type names the escape hatch": {
		arg:     Arg{Type: "u512", Value: NewValue("1")},
		wantErr: "type: xdr",
	},
	"u32 overflow": {
		arg:     Arg{Type: ArgU32, Value: NewValue("4294967296")},
		wantErr: "not a valid u32",
	},
	"u32 negative": {
		arg:     Arg{Type: ArgU32, Value: NewValue("-1")},
		wantErr: "not a valid u32",
	},
	"u128 out of range": {
		arg:     Arg{Type: ArgU128, Value: NewValue("340282366920938463463374607431768211456")},
		wantErr: "out of range",
	},
	"u128 negative": {
		arg:     Arg{Type: ArgU128, Value: NewValue("-1")},
		wantErr: "out of range",
	},
	"i128 not a number": {
		arg:     Arg{Type: ArgI128, Value: NewValue("abc")},
		wantErr: "not a valid decimal integer",
	},
	"bad bool": {
		arg:     Arg{Type: ArgBool, Value: NewValue("maybe")},
		wantErr: "not a boolean",
	},
	"bad hex bytes": {
		arg:     Arg{Type: ArgBytes, Value: NewValue("nothex")},
		wantErr: "not valid hex",
	},
	"bad address": {
		arg:     Arg{Type: ArgAddress, Value: NewValue("nonsense")},
		wantErr: "expected a G... account or C... contract address",
	},
	"symbol too long": {
		arg:     Arg{Type: ArgSymbol, Value: NewValue("this_symbol_is_far_too_long_to_be_valid")},
		wantErr: "limit is 32",
	},
	"symbol with illegal character": {
		arg:     Arg{Type: ArgSymbol, Value: NewValue("has-a-dash")},
		wantErr: "only [a-zA-Z0-9_]",
	},
	"bad base64 xdr": {
		arg:     Arg{Type: ArgXDR, Value: NewValue("!!!!")},
		wantErr: "not a valid base64 ScVal",
	},
	"contract reference not resolved at deploy time": {
		arg:     Arg{Type: ArgContract, ContractRef: "token"},
		wantErr: "contract reference must be resolved at deploy time",
	},
	"missing value": {
		arg:     Arg{Type: ArgU32},
		wantErr: "missing value",
	},
	"scalar expected but list given": {
		arg:     Arg{Type: ArgU32, Value: NewValue([]int{1, 2})},
		wantErr: "expected a single value",
	},
	"u256 out of range": {
		arg:     Arg{Type: ArgU256, Value: NewValue("115792089237316195423570985008687907853269984665640564039457584007913129639936")},
		wantErr: "out of range",
	},
	"u256 negative": {
		arg:     Arg{Type: ArgU256, Value: NewValue("-1")},
		wantErr: "out of range",
	},
	"i256 not a number": {
		arg:     Arg{Type: ArgI256, Value: NewValue("abc")},
		wantErr: "not a valid decimal integer",
	},
	"i256 out of range positive": {
		arg:     Arg{Type: ArgI256, Value: NewValue("57896044618658097711785492504343953926634992332820282019728792003956564819968")},
		wantErr: "out of range",
	},
	"i256 out of range negative": {
		arg:     Arg{Type: ArgI256, Value: NewValue("-57896044618658097711785492504343953926634992332820282019728792003956564819969")},
		wantErr: "out of range",
	},
	"timepoint negative": {
		arg:     Arg{Type: ArgTimepoint, Value: NewValue("-1")},
		wantErr: "not a valid u64",
	},
	"timepoint overflow": {
		arg:     Arg{Type: ArgTimepoint, Value: NewValue("18446744073709551616")},
		wantErr: "not a valid u64",
	},
	"duration negative": {
		arg:     Arg{Type: ArgDuration, Value: NewValue("-1")},
		wantErr: "not a valid u64",
	},
	"duration overflow": {
		arg:     Arg{Type: ArgDuration, Value: NewValue("18446744073709551616")},
		wantErr: "not a valid u64",
	},
}

func TestArgToScValRejectsBadInput(t *testing.T) {
	for name, tc := range badInputArgCases {
		t.Run(name, func(t *testing.T) {
			_, err := tc.arg.ToScVal()
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

// TestEveryRegisteredArgTypeHasATableCase is the guard on argTypeRegistry: an
// encoder registered without a table-driven case fails here, so a new type
// cannot land untested just because the switch it replaced is gone.
func TestEveryRegisteredArgTypeHasATableCase(t *testing.T) {
	covered := map[string]bool{}
	collect := func(arg Arg) {
		name := strings.ToLower(strings.TrimSpace(arg.Type))
		if name != "" {
			covered[name] = true
		}
	}

	for _, tc := range scalarArgCases {
		collect(argFromYAML(t, tc.yaml))
	}
	for _, tc := range int128ArgCases {
		collect(argFromYAML(t, tc.yaml))
	}
	for _, tc := range badInputArgCases {
		collect(tc.arg)
	}
	for _, tc := range structuredArgCases {
		collect(argFromYAML(t, tc.yaml))
	}

	for _, entry := range argTypeRegistry {
		assert.True(t, covered[entry.name],
			"Arg type %q is registered in argTypeRegistry but no table-driven case in args_test.go exercises it",
			entry.name)
	}
}

func TestArgsToScValsReportsFailingIndex(t *testing.T) {
	// With several constructor arguments, knowing which one is wrong matters.
	_, err := ArgsToScVals([]Arg{
		{Type: ArgU32, Value: NewValue("1")},
		{Type: ArgU32, Value: NewValue("not a number")},
	})
	assert.ErrorContains(t, err, "arg[1]")
}

func TestArgsToScValsEmpty(t *testing.T) {
	vals, err := ArgsToScVals(nil)
	require.NoError(t, err)
	assert.Empty(t, vals)
}

// ExampleParseArgFlag shows how a `deploy --arg` flag becomes the same Arg a
// config file would produce, and how a bad flag is rejected before any
// transaction is built.
func ExampleParseArgFlag() {
	arg, err := ParseArgFlag("u32:7")
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	val, err := arg.ToScVal()
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(arg.Type, val.Type)

	// The first colon splits type from value, so the value may contain more.
	arg, _ = ParseArgFlag("string:https://example.org")
	val, _ = arg.ToScVal()
	fmt.Println(arg.Type, *val.Str)

	// A flag with no type is rejected up front.
	_, err = ParseArgFlag(":7")
	fmt.Println(err != nil)

	// Output:
	// u32 ScValTypeScvU32
	// string https://example.org
	// true
}

func TestParseArgFlag(t *testing.T) {
	tests := map[string]struct {
		flag     string
		wantType xdr.ScValType
		check    func(t *testing.T, v xdr.ScVal)
	}{
		"u32": {
			flag:     "u32:7",
			wantType: xdr.ScValTypeScvU32,
			check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.Uint32(7), *v.U32) },
		},
		"u32 zero boundary": {
			flag:     "u32:0",
			wantType: xdr.ScValTypeScvU32,
			check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.Uint32(0), *v.U32) },
		},
		"u32 max boundary": {
			flag:     "u32:4294967295",
			wantType: xdr.ScValTypeScvU32,
			check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.Uint32(4294967295), *v.U32) },
		},
		"string with spaces": {
			flag:     "string:Example Token",
			wantType: xdr.ScValTypeScvString,
			check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.ScString("Example Token"), *v.Str) },
		},
		"value containing a colon": {
			// The first colon splits type from value, so URLs and timestamps
			// survive.
			flag:     "string:https://example.org",
			wantType: xdr.ScValTypeScvString,
			check:    func(t *testing.T, v xdr.ScVal) { assert.Equal(t, xdr.ScString("https://example.org"), *v.Str) },
		},
		"void without a value": {
			flag:     "void",
			wantType: xdr.ScValTypeScvVoid,
		},
		"bool": {
			flag:     "bool:true",
			wantType: xdr.ScValTypeScvBool,
			check:    func(t *testing.T, v xdr.ScVal) { assert.True(t, *v.B) },
		},
		"large integer beyond float precision": {
			// The shell passes the digits; SoroForge reads them as text, so no
			// precision is lost on the way in.
			flag:     `u128:170141183460469231731687303715884105727`,
			wantType: xdr.ScValTypeScvU128,
		},
		"xdr escape hatch": {
			flag:     "xdr:AAAAAQ==", // base64 ScVal: SCV_VOID
			wantType: xdr.ScValTypeScvVoid,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			arg, err := ParseArgFlag(tc.flag)
			require.NoError(t, err)

			val, err := arg.ToScVal()
			require.NoError(t, err)
			assert.Equal(t, tc.wantType, val.Type)
			if tc.check != nil {
				tc.check(t, val)
			}
		})
	}
}

func TestParseArgFlagRejectsBadInput(t *testing.T) {
	tests := map[string]struct {
		flag    string
		wantErr string
	}{
		"empty input": {
			flag:    "",
			wantErr: "missing type",
		},
		"whitespace only": {
			flag:    "   ",
			wantErr: "missing type",
		},
		"missing type": {
			flag:    ":7",
			wantErr: "missing type",
		},
		"missing value": {
			flag:    "u32",
			wantErr: "missing value",
		},
		"unknown type": {
			flag:    "f64:1",
			wantErr: "unsupported type",
		},
		"invalid value": {
			flag:    "u32:not a number",
			wantErr: "not a valid u32",
		},
		"nested vec needs the file form": {
			flag:    "vec:[1]",
			wantErr: "vec: expected a list of args",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := ParseArgFlag(tc.flag)
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

// ExampleParseArgsJSON shows the `--args-file` form: a JSON array of typed
// arguments decoded and validated in one step, including the nested vec and map
// shapes a constructor can take.
func ExampleParseArgsJSON() {
	raw := []byte(`[
		{"type": "u32", "value": 7},
		{"type": "string", "value": "SoroForge"},
		{"type": "vec", "value": [{"type": "bool", "value": true}]}
	]`)

	args, err := ParseArgsJSON(raw)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(len(args))
	for _, arg := range args {
		fmt.Println(arg.Type)
	}

	// Every entry is validated before a command begins, and a failure names
	// the offending index rather than leaving the reader to count entries.
	_, err = ParseArgsJSON([]byte(`[{"type": "u32", "value": "seven"}]`))
	fmt.Println(strings.HasPrefix(err.Error(), "arg[0]: "))

	// Output:
	// 3
	// u32
	// string
	// vec
	// true
}

func TestParseArgsJSONSupportsNestedForms(t *testing.T) {
	// The JSON file form is where nested vec and map arguments are used, so it
	// must accept exactly the shapes soroforge.yaml accepts.
	args, err := ParseArgsJSON([]byte(`[
		{"type": "u32", "value": 7},
		{"type": "string", "value": "SoroForge"},
		{"type": "vec", "value": [{"type": "bool", "value": true}]},
		{"type": "map", "value": [
			{"key": {"type": "symbol", "value": "decimals"},
			 "value": {"type": "u32", "value": 7}}
		]}
	]`))
	require.NoError(t, err)
	require.Len(t, args, 4)

	vals, err := ArgsToScVals(args)
	require.NoError(t, err)

	assert.Equal(t, xdr.Uint32(7), *vals[0].U32)
	assert.Equal(t, xdr.ScString("SoroForge"), *vals[1].Str)

	require.Equal(t, xdr.ScValTypeScvVec, vals[2].Type)
	require.NotNil(t, vals[2].Vec)
	items := **vals[2].Vec
	require.Len(t, items, 1)
	assert.True(t, *items[0].B)

	require.Equal(t, xdr.ScValTypeScvMap, vals[3].Type)
	require.NotNil(t, vals[3].Map)
	entries := **vals[3].Map
	require.Len(t, entries, 1)
	assert.Equal(t, xdr.ScSymbol("decimals"), *entries[0].Key.Sym)
	assert.Equal(t, xdr.Uint32(7), *entries[0].Val.U32)
}

func TestParseArgsJSONKeepsLargeIntegersExact(t *testing.T) {
	// JSON numbers beyond float64's exact range would be rounded before
	// ToScVal ever saw them if they were decoded as floats.
	args, err := ParseArgsJSON([]byte(`[{"type": "u64", "value": 18446744073709551615}]`))
	require.NoError(t, err)

	val, err := args[0].ToScVal()
	require.NoError(t, err)
	assert.Equal(t, xdr.Uint64(18446744073709551615), *val.U64)
}

func TestParseArgsJSONRejectsBadInput(t *testing.T) {
	tests := map[string]struct {
		raw     string
		wantErr string
	}{
		"not an array": {
			raw:     `{"type": "u32", "value": 1}`,
			wantErr: "cannot unmarshal object",
		},
		"malformed json": {
			raw:     `[`,
			wantErr: "unexpected EOF",
		},
		"unknown field": {
			raw:     `[{"type": "u32", "value": 1, "typo": true}]`,
			wantErr: "unknown field",
		},
		"invalid value": {
			raw:     `[{"type": "u32", "value": "not a number"}]`,
			wantErr: "arg[0]",
		},
		"trailing data": {
			raw:     `[] []`,
			wantErr: "trailing data",
		},
		"empty input": {
			raw:     ``,
			wantErr: "EOF",
		},
		"whitespace only": {
			raw:     "   \n\t ",
			wantErr: "EOF",
		},
		"missing type": {
			raw:     `[{"value": 1}]`,
			wantErr: "arg[0]",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := ParseArgsJSON([]byte(tc.raw))
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

// ExampleParseArgsFile shows the `deploy --args-file` form: a JSON file on disk
// holding the same typed arguments an inline `--arg` would pass, including the
// nested vec and map shapes only the file form can express. Parsing and
// validation happen here, so a bad file is rejected before any transaction is
// built.
func ExampleParseArgsFile() {
	dir, err := os.MkdirTemp("", "args-file-example")
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	defer os.RemoveAll(dir)

	// The path is resolved against the working directory, because the operator
	// named the file on the command line.
	path := filepath.Join(dir, "args.json")
	raw := []byte(`[
		{"type": "u32", "value": 7},
		{"type": "string", "value": "SoroForge"},
		{"type": "vec", "value": [{"type": "bool", "value": true}]}
	]`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		fmt.Println("error:", err)
		return
	}

	args, err := ParseArgsFile(path)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(len(args))
	for _, arg := range args {
		fmt.Println(arg.Type)
	}

	// A missing file is reported with the path it was given, so the operator
	// can see which file failed to read.
	_, err = ParseArgsFile(filepath.Join(dir, "absent.json"))
	fmt.Println(strings.HasPrefix(err.Error(), "read args file"))

	// Output:
	// 3
	// u32
	// string
	// vec
	// true
}

func TestParseArgsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "args.json")
	require.NoError(t, os.WriteFile(path, []byte(`[{"type": "u32", "value": 7}]`), 0o600))

	args, err := ParseArgsFile(path)
	require.NoError(t, err)
	require.Len(t, args, 1)
	val, err := args[0].ToScVal()
	require.NoError(t, err)
	assert.Equal(t, xdr.Uint32(7), *val.U32)
}

func TestParseArgsFileReportsBadPath(t *testing.T) {
	_, err := ParseArgsFile(filepath.Join(t.TempDir(), "absent.json"))
	assert.ErrorContains(t, err, "read args file")
}

func TestParseArgsFileEdgeCases(t *testing.T) {
	tests := map[string]struct {
		content string
		wantLen int
		wantErr string
	}{
		"empty array": {
			content: `[]`,
			wantLen: 0,
		},
		"empty file": {
			content: ``,
			wantErr: "EOF",
		},
		"invalid json": {
			content: `{`,
			wantErr: "unexpected EOF",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "args.json")
			require.NoError(t, os.WriteFile(path, []byte(tc.content), 0o600))

			args, err := ParseArgsFile(path)
			if tc.wantErr != "" {
				assert.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Len(t, args, tc.wantLen)
		})
	}
}

func TestArgsToJSONRoundTrips(t *testing.T) {
	// What gets recorded with a deployment must parse back into the same
	// values, including nested forms.
	original := []Arg{
		{Type: ArgU32, Value: NewValue("7")},
		{Type: ArgVec, Value: NewValue([]any{
			map[string]any{"type": "bool", "value": true},
		})},
	}
	encoded, err := ArgsToJSON(original)
	require.NoError(t, err)
	assert.Contains(t, encoded, `"type":"u32"`)

	decoded, err := ParseArgsJSON([]byte(encoded))
	require.NoError(t, err)

	want, err := ArgsToScVals(original)
	require.NoError(t, err)
	got, err := ArgsToScVals(decoded)
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestArgsToJSONKeepsArgsFileNumbersNumeric(t *testing.T) {
	// Recording is what lets a deploy be reproduced later, so an argument
	// written as a JSON number in an --args-file must be recorded as a number,
	// exactly as the same value passed with --arg would be.
	args, err := ParseArgsJSON([]byte(`[
		{"type": "u32", "value": 9},
		{"type": "vec", "value": [{"type": "u64", "value": 18446744073709551615}]}
	]`))
	require.NoError(t, err)

	encoded, err := ArgsToJSON(args)
	require.NoError(t, err)
	assert.JSONEq(t, `[
		{"type": "u32", "value": 9},
		{"type": "vec", "value": [{"type": "u64", "value": 18446744073709551615}]}
	]`, encoded)
	assert.Contains(t, encoded, `"value":18446744073709551615`,
		"a u64 beyond float64's exact range must be recorded exactly")
}

func TestArgsToJSONEmpty(t *testing.T) {
	encoded, err := ArgsToJSON(nil)
	require.NoError(t, err)
	assert.Empty(t, encoded)
}

// ExampleParseAddress shows the two address forms a config accepts — a G...
// account and a C... contract — each parsed into the ScAddress a Soroban
// argument needs.
func ExampleParseAddress() {
	// Both addresses are encoded from the same 32 zero bytes so the example
	// prints the same output on every run; any real keypair or deployed
	// contract ID parses the same way.
	raw := make([]byte, 32)
	account, err := strkey.Encode(strkey.VersionByteAccountID, raw)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	contract, err := strkey.Encode(strkey.VersionByteContract, raw)
	if err != nil {
		fmt.Println("error:", err)
		return
	}

	for _, s := range []string{account, contract} {
		addr, err := ParseAddress(s)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		fmt.Println(addr.Type)
	}

	// Surrounding whitespace is trimmed, so a value copied out of a YAML file
	// or a terminal parses as-is.
	addr, err := ParseAddress("  " + account + "\n")
	fmt.Println(err == nil, addr.Type == xdr.ScAddressTypeScAddressTypeAccount)

	// Anything else is rejected, naming the two accepted forms.
	_, err = ParseAddress("not-an-address")
	fmt.Println(err)

	// Output:
	// ScAddressTypeScAddressTypeAccount
	// ScAddressTypeScAddressTypeContract
	// true true
	// address "not-an-address": expected a G... account or C... contract address
}

func TestParseAddress(t *testing.T) {
	account := keypair.MustRandom().Address()

	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i)
	}
	contract, err := strkey.Encode(strkey.VersionByteContract, raw)
	require.NoError(t, err)

	tests := map[string]struct {
		address  string
		wantType xdr.ScAddressType
		wantErr  string
	}{
		"account G address": {
			address:  account,
			wantType: xdr.ScAddressTypeScAddressTypeAccount,
		},
		"contract C address": {
			address:  contract,
			wantType: xdr.ScAddressTypeScAddressTypeContract,
		},
		"surrounding whitespace is trimmed": {
			address:  "  " + account + "\n",
			wantType: xdr.ScAddressTypeScAddressTypeAccount,
		},
		"empty input": {
			wantErr: "expected a G... account or C... contract address",
		},
		"not an address": {
			address: "not-an-address",
			wantErr: "expected a G... account or C... contract address",
		},
		"truncated contract address": {
			address: "CAAAA",
			wantErr: "contract address",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			addr, err := ParseAddress(tc.address)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantType, addr.Type)
			if tc.wantType == xdr.ScAddressTypeScAddressTypeAccount {
				assert.NotNil(t, addr.AccountId)
			} else {
				assert.NotNil(t, addr.ContractId)
			}
		})
	}
}

func TestParseSalt(t *testing.T) {
	t.Run("valid 32 bytes", func(t *testing.T) {
		salt, err := ParseSalt("00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
		require.NoError(t, err)
		assert.Equal(t, byte(0x00), salt[0])
		assert.Equal(t, byte(0xff), salt[31])
	})

	t.Run("0x prefix accepted", func(t *testing.T) {
		_, err := ParseSalt("0x00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
		require.NoError(t, err)
	})

	t.Run("wrong length rejected", func(t *testing.T) {
		_, err := ParseSalt("00112233")
		assert.ErrorContains(t, err, "32 bytes")
	})

	t.Run("non-hex rejected", func(t *testing.T) {
		_, err := ParseSalt("zz")
		assert.ErrorContains(t, err, "not valid hex")
	})

	edgeCases := []struct {
		name    string
		input   string
		wantErr string
	}{
		{
			name:    "empty input rejected",
			input:   "",
			wantErr: "32 bytes",
		},
		{
			name:    "whitespace only rejected",
			input:   "   ",
			wantErr: "32 bytes",
		},
		{
			name:    "odd-length hex rejected",
			input:   "001",
			wantErr: "not valid hex",
		},
		{
			name:  "surrounding whitespace trimmed",
			input: "  0x00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff  ",
		},
	}
	for _, tc := range edgeCases {
		t.Run(tc.name, func(t *testing.T) {
			salt, err := ParseSalt(tc.input)
			if tc.wantErr != "" {
				assert.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, byte(0x00), salt[0])
			assert.Equal(t, byte(0xff), salt[31])
		})
	}
}

func ExampleParseSalt() {
	salt, err := ParseSalt("0x00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Printf("%x\n", salt)

	// Output:
	// 00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff
}

func uint32Ptr(v uint32) *xdr.Uint32 {
	x := xdr.Uint32(v)
	return &x
}

// ExampleParseCLIArg shows the two forms a single command-line argument may
// take: the compact type:value form, and the full YAML/JSON object form that
// nested values need.
func ExampleParseCLIArg() {
	arg, err := ParseCLIArg("u32:7")
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	val, err := arg.ToScVal()
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Printf("%s %d %s\n", arg.Type, *val.U32, val.Type)

	// The full form carries a vec, which the compact form cannot express.
	nested, err := ParseCLIArg("{type: vec, value: [{type: u32, value: 1}, {type: u32, value: 2}]}")
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	nestedVal, err := nested.ToScVal()
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Printf("%s %d %s\n", nested.Type, len(**nestedVal.Vec), nestedVal.Type)

	// A malformed argument is rejected here, before a transaction is built.
	_, err = ParseCLIArg("u32:not_a_number")
	fmt.Println(err != nil)

	// Output:
	// u32 7 ScValTypeScvU32
	// vec 2 ScValTypeScvVec
	// true
}

func TestParseCLIArg(t *testing.T) {
	tests := []struct {
		input   string
		wantTyp string
	}{
		{"u32:7", ArgU32},
		{"i32:-10", ArgI32},
		{"u64:100", ArgU64},
		{"i64:-100", ArgI64},
		{"u128:1000", ArgU128},
		{"i128:-1000", ArgI128},
		{"bool:true", ArgBool},
		{"bool:false", ArgBool},
		{"string:hello", ArgString},
		{"string:\"hello world\"", ArgString},
		{"symbol:transfer", ArgSymbol},
		{"bytes:deadbeef", ArgBytes},
		{"address:GAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAWHF", ArgAddress},
		{"void", ArgVoid},
		{"{type: u32, value: 42}", ArgU32},
		{"{type: vec, value: [{type: u32, value: 1}, {type: u32, value: 2}]}", ArgVec},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			arg, err := ParseCLIArg(tc.input)
			require.NoError(t, err)
			assert.Equal(t, tc.wantTyp, arg.Type)
			_, err = arg.ToScVal()
			require.NoError(t, err)
		})
	}

	t.Run("invalid arguments", func(t *testing.T) {
		_, err := ParseCLIArg("")
		assert.Error(t, err)

		_, err = ParseCLIArg("u32:not_a_number")
		assert.Error(t, err)

		_, err = ParseCLIArg("invalidformat")
		assert.Error(t, err)
	})
}

// ExampleParseCLIArgs converts a whole argument list at once, which is what a
// command's --arg flags become. A single bad entry is reported by position, so
// a long command line stays debuggable.
func ExampleParseCLIArgs() {
	args, err := ParseCLIArgs([]string{"u32:7", "string:hello", "void"})
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	for _, arg := range args {
		fmt.Println(arg.Type)
	}

	// The middle entry is the bad one.
	_, err = ParseCLIArgs([]string{"u32:7", "nonsense", "void"})
	fmt.Println(strings.HasPrefix(err.Error(), "arg[1]: "))

	// Output:
	// u32
	// string
	// void
	// true
}

func TestParseCLIArgs(t *testing.T) {
	tests := []struct {
		name      string
		input     []string
		wantLen   int
		wantTypes []string
		wantErr   string
	}{
		{
			name:      "valid mixed types",
			input:     []string{"u32:7", "string:test", "void"},
			wantLen:   3,
			wantTypes: []string{ArgU32, ArgString, ArgVoid},
		},
		{
			name:    "empty slice",
			input:   []string{},
			wantLen: 0,
		},
		{
			name:    "nil slice",
			input:   nil,
			wantLen: 0,
		},
		{
			name:      "boundary empty string value",
			input:     []string{"string:", "u32:0"},
			wantLen:   2,
			wantTypes: []string{ArgString, ArgU32},
		},
		{
			name:    "invalid arg at index 1",
			input:   []string{"u32:7", "bad"},
			wantErr: "arg[1]",
		},
		{
			name:    "empty arg string",
			input:   []string{""},
			wantErr: "arg[0]",
		},
		{
			name:    "unknown type",
			input:   []string{"u99:1"},
			wantErr: "arg[0]",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			args, err := ParseCLIArgs(tc.input)
			if tc.wantErr != "" {
				assert.ErrorContains(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, args, tc.wantLen)
			for i, wantType := range tc.wantTypes {
				assert.Equal(t, wantType, args[i].Type)
			}
		})
	}
}

func TestArgToScVal256BitIntegers(t *testing.T) {
	tests := map[string]struct {
		yaml     string
		wantHiHi any
		wantHiLo xdr.Uint64
		wantLoHi xdr.Uint64
		wantLoLo xdr.Uint64
	}{
		"u256 zero": {
			yaml:     `{type: u256, value: "0"}`,
			wantHiHi: xdr.Uint64(0), wantHiLo: 0, wantLoHi: 0, wantLoLo: 0,
		},
		"u256 low word only": {
			yaml:     `{type: u256, value: "18446744073709551615"}`,
			wantHiHi: xdr.Uint64(0), wantHiLo: 0, wantLoHi: 0, wantLoLo: 18446744073709551615,
		},
		"u256 spans multiple words": {
			yaml:     `{type: u256, value: "340282366920938463463374607431768211456"}`, // 2^128
			wantHiHi: xdr.Uint64(0), wantHiLo: 1, wantLoHi: 0, wantLoLo: 0,
		},
		"u256 maximum": {
			// 2^256 - 1
			yaml:     `{type: u256, value: "115792089237316195423570985008687907853269984665640564039457584007913129639935"}`,
			wantHiHi: xdr.Uint64(18446744073709551615), wantHiLo: 18446744073709551615,
			wantLoHi: 18446744073709551615, wantLoLo: 18446744073709551615,
		},
		"i256 zero": {
			yaml:     `{type: i256, value: "0"}`,
			wantHiHi: xdr.Int64(0), wantHiLo: 0, wantLoHi: 0, wantLoLo: 0,
		},
		"i256 positive one": {
			yaml:     `{type: i256, value: "1"}`,
			wantHiHi: xdr.Int64(0), wantHiLo: 0, wantLoHi: 0, wantLoLo: 1,
		},
		"i256 negative one": {
			// Two's complement: -1 is all bits set
			yaml:     `{type: i256, value: "-1"}`,
			wantHiHi: xdr.Int64(-1), wantHiLo: 18446744073709551615,
			wantLoHi: 18446744073709551615, wantLoLo: 18446744073709551615,
		},
		"i256 maximum": {
			// 2^255 - 1
			yaml:     `{type: i256, value: "57896044618658097711785492504343953926634992332820282019728792003956564819967"}`,
			wantHiHi: xdr.Int64(9223372036854775807), wantHiLo: 18446744073709551615,
			wantLoHi: 18446744073709551615, wantLoLo: 18446744073709551615,
		},
		"i256 minimum": {
			// -2^255
			yaml:     `{type: i256, value: "-57896044618658097711785492504343953926634992332820282019728792003956564819968"}`,
			wantHiHi: xdr.Int64(-9223372036854775808), wantHiLo: 0, wantLoHi: 0, wantLoLo: 0,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			val, err := argFromYAML(t, tc.yaml).ToScVal()
			require.NoError(t, err)

			switch want := tc.wantHiHi.(type) {
			case xdr.Uint64:
				require.NotNil(t, val.U256)
				assert.Equal(t, want, val.U256.HiHi)
				assert.Equal(t, tc.wantHiLo, val.U256.HiLo)
				assert.Equal(t, tc.wantLoHi, val.U256.LoHi)
				assert.Equal(t, tc.wantLoLo, val.U256.LoLo)
			case xdr.Int64:
				require.NotNil(t, val.I256)
				assert.Equal(t, want, val.I256.HiHi)
				assert.Equal(t, tc.wantHiLo, val.I256.HiLo)
				assert.Equal(t, tc.wantLoHi, val.I256.LoHi)
				assert.Equal(t, tc.wantLoLo, val.I256.LoLo)
			}

			_, err = xdr.MarshalBase64(val)
			require.NoError(t, err)
		})
	}
}

func TestArgToScVal256BitUnquotedRejection(t *testing.T) {
	// Unquoted integers for 256-bit numbers must be rejected to prevent YAML rounding.
	docs := []string{
		`{type: u256, value: 123456789012345678901234567890}`,
		`{type: i256, value: 123456789012345678901234567890}`,
		`{type: u256, value: 42}`,
		`{type: i256, value: 42}`,
	}
	for _, doc := range docs {
		_, err := argFromYAML(t, doc).ToScVal()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "quoted strings in YAML")
	}
}

// TestArgJSONRoundTrip verifies that Arg marshals to JSON and back without
// data loss, including the Value field's custom JSON encoding (#383).
func TestArgJSONRoundTrip(t *testing.T) {
	t.Parallel()
	original := Arg{Type: ArgU32, Value: NewValue("7")}
	data, err := json.Marshal(original)
	require.NoError(t, err)
	var got Arg
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, original.Type, got.Type)
	assert.Equal(t, original.ContractRef, got.ContractRef)
	wantVal, err := original.ToScVal()
	require.NoError(t, err)
	gotVal, err := got.ToScVal()
	require.NoError(t, err)
	assert.Equal(t, wantVal, gotVal)
}

// TestMapEntryJSONRoundTrip verifies that MapEntry marshals to JSON and back
// without data loss (#384).
func TestMapEntryJSONRoundTrip(t *testing.T) {
	t.Parallel()
	original := MapEntry{
		Key:   Arg{Type: ArgSymbol, Value: NewValue("name")},
		Value: Arg{Type: ArgString, Value: NewValue("SoroForge")},
	}
	data, err := json.Marshal(original)
	require.NoError(t, err)
	var got MapEntry
	require.NoError(t, json.Unmarshal(data, &got))
	assert.Equal(t, original.Key.Type, got.Key.Type)
	assert.Equal(t, original.Value.Type, got.Value.Type)
	wantKey, err := original.Key.ToScVal()
	require.NoError(t, err)
	gotKey, err := got.Key.ToScVal()
	require.NoError(t, err)
	assert.Equal(t, wantKey, gotKey)
	wantVal, err := original.Value.ToScVal()
	require.NoError(t, err)
	gotVal, err := got.Value.ToScVal()
	require.NoError(t, err)
	assert.Equal(t, wantVal, gotVal)
}
