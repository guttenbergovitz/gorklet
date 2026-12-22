package server

import "testing"

// BenchmarkEtagOf1MB measures the per-request ETag cost on a 1 MB variant. PLAN.md
// cites this number when it keeps the per-request hash.
func BenchmarkEtagOf1MB(b *testing.B) {
	data := make([]byte, 1<<20)
	b.SetBytes(int64(len(data)))
	for i := 0; i < b.N; i++ {
		_ = etagOf(data)
	}
}
