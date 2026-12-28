// Package demo holds the contract that `soroforge demo` deploys to testnet.
//
// Both builds are embedded so the demo needs no Rust toolchain. The source is
// in testdata/counter; to rebuild (needs the stellar CLI):
//
//	cd internal/demo/testdata/counter
//	stellar contract build --out-dir out1 && cp out1/counter.wasm v1.wasm
//	stellar contract build --features v2 --out-dir out2 && cp out2/counter.wasm v2.wasm
package demo

import _ "embed"

// CounterV1 is the first version of the demo contract.
//
//go:embed testdata/counter/v1.wasm
var CounterV1 []byte

// CounterV2 is the version the demo upgrades to.
//
//go:embed testdata/counter/v2.wasm
var CounterV2 []byte
