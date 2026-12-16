package preview

import (
	"fmt"
	"testing"
	"time"
)

func BenchmarkNewPreviewCacheDefaultCap(b *testing.B) {
	dir := b.TempDir()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		cache, err := NewPreviewCache(100<<20, dir, 1<<30, 1<<20, 5*time.Minute)
		if err != nil {
			b.Fatal(err)
		}
		cache.Close()
	}
}

func BenchmarkPreviewCacheSmallEntryPutGet(b *testing.B) {
	cache, err := NewPreviewCache(100<<20, b.TempDir(), 1<<30, 1<<20, 5*time.Minute)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(cache.Close)

	const entries = 1024
	payload := make([]byte, 8<<10)
	keys := make([]string, entries)
	for i := range keys {
		keys[i] = fmt.Sprintf("thumb-%04d", i)
		if err := cache.Put(keys[i], payload, "image/webp"); err != nil {
			b.Fatal(err)
		}
	}
	cache.Wait()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		key := keys[i%entries]
		if err := cache.Put(key, payload, "image/webp"); err != nil {
			b.Fatal(err)
		}
		cache.Wait()
		_, _, _, _ = cache.Get(key)
	}
}
