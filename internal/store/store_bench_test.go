package store

import "testing"

func BenchmarkSanitizeKeyMaterial(b *testing.B) {
	const input = "failed to sign with SAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAB2KM on testnet"
	b.ReportAllocs()
	for b.Loop() {
		_ = SanitizeKeyMaterial(input)
	}
}
