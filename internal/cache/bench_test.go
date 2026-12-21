package cache

import (
	"fmt"
	"testing"
	"time"

	"github.com/guttenbergovitz/gorklet/internal/spec"
)

// BenchmarkEvictSharded mirrors murklet's cache_evict benchmark: a 256-shard,
// source-bucketed tree of 1 KiB entries, where the budget forces about 10% out.
func BenchmarkEvictSharded(b *testing.B) {
	for _, count := range []int{1_000, 10_000} {
		b.Run(fmt.Sprintf("entries_%d", count), func(b *testing.B) {
			payload := make([]byte, 1024)
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				root := b.TempDir()
				base, err := NewFS(root, 1<<20)
				if err != nil {
					b.Fatal(err)
				}
				for n := 0; n < count; n++ {
					k := spec.Key("local", fmt.Sprintf("src-%d.jpg", n/4), spec.Spec{W: 10 + n%4, Format: spec.JPEG})
					if err := base.Put(k, payload); err != nil {
						b.Fatal(err)
					}
				}
				budget := int64(count) * 1024 * 9 / 10
				fs := base.WithRetention(0, budget)
				b.StartTimer()
				if _, err := fs.Evict(time.Now()); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
