package cache

import (
	"encoding/hex"
	"testing"
)

func TestGeneratePreviewCacheKeyDeterministicHex(t *testing.T) {
	key := GeneratePreviewCacheKey(
		"/tmp/input.pdf",
		1_700_000_000,
		4096,
		PageRange{Start: 1, End: 3},
		0,
		1200,
		1600,
		"png",
		85,
	)
	again := GeneratePreviewCacheKey(
		"/tmp/input.pdf",
		1_700_000_000,
		4096,
		PageRange{Start: 1, End: 3},
		0,
		1200,
		1600,
		"png",
		85,
	)

	if key != again {
		t.Fatalf("same inputs produced different keys: %q != %q", key, again)
	}
	if len(key) != 64 {
		t.Fatalf("key length = %d, want 64", len(key))
	}
	if _, err := hex.DecodeString(key); err != nil {
		t.Fatalf("key %q is not hex: %v", key, err)
	}
}

func TestGeneratePreviewCacheKeyChangesWithEveryInput(t *testing.T) {
	type input struct {
		fileID  string
		modTime int64
		size    int64
		page    PageRange
		offset  int
		width   int
		height  int
		format  string
		quality int
	}
	base := input{
		fileID:  "/tmp/input.pdf",
		modTime: 1_700_000_000,
		size:    4096,
		page:    PageRange{Start: 1, End: 3},
		offset:  0,
		width:   1200,
		height:  1600,
		format:  "png",
		quality: 85,
	}
	key := func(in input) string {
		return GeneratePreviewCacheKey(
			in.fileID,
			in.modTime,
			in.size,
			in.page,
			in.offset,
			in.width,
			in.height,
			in.format,
			in.quality,
		)
	}

	type variant struct {
		name string
		in   input
	}
	var variants []variant
	mutate := func(name string, apply func(*input)) {
		changed := base
		apply(&changed)
		variants = append(variants, variant{name: name, in: changed})
	}
	mutate("fileID", func(in *input) { in.fileID = "/tmp/other.pdf" })
	mutate("modTime", func(in *input) { in.modTime++ })
	mutate("size", func(in *input) { in.size++ })
	mutate("range start", func(in *input) { in.page.Start = 2 })
	mutate("range end", func(in *input) { in.page.End = 4 })
	mutate("offset", func(in *input) { in.offset = 1 })
	mutate("width", func(in *input) { in.width = 1201 })
	mutate("height", func(in *input) { in.height = 1601 })
	mutate("format", func(in *input) { in.format = "jpg" })
	mutate("quality", func(in *input) { in.quality = 86 })

	baseKey := key(base)
	seen := map[string]string{baseKey: "base"}
	for _, v := range variants {
		got := key(v.in)
		if got == baseKey {
			t.Fatalf("changing %s did not change the key", v.name)
		}
		if previous, exists := seen[got]; exists {
			t.Fatalf("changing %s produced the same key as %s", v.name, previous)
		}
		seen[got] = v.name
	}
}
