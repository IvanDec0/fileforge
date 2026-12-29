package search

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/platform/fsx"

	"fileforge-desktop/internal/models"
)

func BenchmarkSearchQuery(b *testing.B) {
	path := filepath.Join(b.TempDir(), "search_index.db")
	store, openErr := Open(path)
	if openErr != nil {
		b.Fatal(openErr)
	}
	b.Cleanup(func() {
		_ = store.Close()
	})
	ctx := context.Background()
	rootDir := b.TempDir()
	root, addErr := store.AddRoot(ctx, rootDir)
	if addErr != nil {
		b.Fatal(addErr)
	}
	const documents = 2000
	records := make([]FileRecord, 0, documents)
	for index := 0; index < documents; index++ {
		text := fmt.Sprintf("document %d common alpha beta gamma delta epsilon unique%d lorem ipsum dolor sit amet", index, index%50)
		if index%7 == 0 {
			text += " rarestterm"
		}
		name := fmt.Sprintf("doc-%04d.txt", index)
		records = append(records, FileRecord{
			RootID:    root.ID,
			Path:      filepath.Join(rootDir, name),
			PathKey:   fsx.HostPathKey(filepath.Join(rootDir, name)),
			Name:      name,
			Ext:       "txt",
			Kind:      models.SearchKindText,
			SizeBytes: int64(len(text)),
			MTimeNS:   int64(index),
			TextBytes: int64(len(text)),
			State:     models.SearchFileStateIndexed,
			IndexedAt: 1,
			Text:      text,
		})
	}
	for start := 0; start < len(records); start += 500 {
		end := start + 500
		if end > len(records) {
			end = len(records)
		}
		if err := store.UpsertBatch(ctx, records[start:end]); err != nil {
			b.Fatal(err)
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		response, searchErr := store.Search(ctx, models.SearchRequest{Query: "rarestterm alpha", Limit: 50})
		if searchErr != nil {
			b.Fatal(searchErr)
		}
		if len(response.Hits) == 0 {
			b.Fatal("benchmark query returned no hits")
		}
	}
}

func BenchmarkIndexSyntheticDocuments(b *testing.B) {
	ctx := context.Background()
	rootDir := b.TempDir()
	const documents = 300
	for index := 0; index < documents; index++ {
		content := fmt.Sprintf("Synthetic document %d with searchable words alpha beta gamma and a unique token unique%d.", index, index)
		name := fmt.Sprintf("doc-%04d.txt", index)
		if err := os.WriteFile(filepath.Join(rootDir, name), []byte(content), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	storePath := filepath.Join(b.TempDir(), "search_index.db")
	store, err := Open(storePath)
	if err != nil {
		b.Fatal(err)
	}
	defer func() {
		_ = store.Close()
	}()
	if _, addErr := store.AddRoot(ctx, rootDir); addErr != nil {
		b.Fatal(addErr)
	}
	indexer := &Indexer{
		Store:     store,
		Extractor: NewExtractor(),
		Workers:   4,
		BatchSize: 250,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i > 0 {
			b.StopTimer()
			if clearErr := store.Clear(ctx); clearErr != nil {
				b.Fatal(clearErr)
			}
			if _, addErr := store.AddRoot(ctx, rootDir); addErr != nil {
				b.Fatal(addErr)
			}
			b.StartTimer()
		}
		result, runErr := indexer.Run(ctx, true, nil)
		if runErr != nil {
			b.Fatal(runErr)
		}
		if result.Totals.FilesIndexed != documents {
			b.Fatalf("indexed = %d, want %d", result.Totals.FilesIndexed, documents)
		}
	}
	b.StopTimer()
	response, searchErr := store.Search(ctx, models.SearchRequest{Query: "unique299"})
	if searchErr != nil || len(response.Hits) != 1 {
		b.Fatalf("search after benchmark = %+v err=%v", response, searchErr)
	}
	if !strings.Contains(response.Hits[0].Snippet, "unique299") {
		b.Fatalf("snippet missing token: %q", response.Hits[0].Snippet)
	}
}
