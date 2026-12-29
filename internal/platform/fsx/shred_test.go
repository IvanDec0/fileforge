package fsx

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type cancelAfterChecks struct {
	context.Context
	allowed int
}

func (c *cancelAfterChecks) Err() error {
	if c.allowed <= 0 {
		return context.Canceled
	}
	c.allowed--

	return nil
}

func TestShredRegularFileOverwritesTruncatesAndRemoves(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.bin")
	original := bytes.Repeat([]byte("secret"), 1024)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	written, err := ShredRegularFile(context.Background(), path, 2)
	if err != nil {
		t.Fatalf("ShredRegularFile: %v", err)
	}
	if want := int64(len(original) * 2); written != want {
		t.Fatalf("bytes written = %d, want %d", written, want)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("shredded file must be removed, got %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("random rename left entries behind: %v", entries)
	}
}

func TestShredRegularFileRefusesSymlinkWithoutTouchingTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte("keep me"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	if _, err := ShredRegularFile(context.Background(), link, 1); !errors.Is(err, ErrShredSymlink) {
		t.Fatalf("err = %v, want ErrShredSymlink", err)
	}
	content, err := os.ReadFile(target)
	if err != nil || string(content) != "keep me" {
		t.Fatalf("symlink target changed: %q err=%v", content, err)
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("symlink itself must be untouched: %v", err)
	}
}

func TestShredRegularFileRefusesDirectory(t *testing.T) {
	dir := t.TempDir()
	if _, err := ShredRegularFile(context.Background(), dir, 1); !errors.Is(err, ErrShredDirectory) {
		t.Fatalf("err = %v, want ErrShredDirectory", err)
	}
}

func TestShredRegularFileHonorsCancellationBetweenChunks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large.bin")
	original := bytes.Repeat([]byte{0x42}, ShredChunkSize*3)
	if err := os.WriteFile(path, original, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	ctx := &cancelAfterChecks{Context: context.Background(), allowed: 2}
	written, err := ShredRegularFile(ctx, path, 1)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if written != ShredChunkSize {
		t.Fatalf("bytes written before cancellation = %d, want %d", written, ShredChunkSize)
	}
	info, statErr := os.Stat(path)
	if statErr != nil {
		t.Fatalf("cancelled shred must leave the file in place: %v", statErr)
	}
	if info.Size() != int64(len(original)) {
		t.Fatalf("cancelled shred must not truncate the file, size = %d", info.Size())
	}
	content, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read partial: %v", readErr)
	}
	if bytes.Equal(content[:ShredChunkSize], original[:ShredChunkSize]) {
		t.Fatal("the first chunk should have been overwritten before cancellation")
	}
	if !bytes.Equal(content[ShredChunkSize:], original[ShredChunkSize:]) {
		t.Fatal("chunks after cancellation should stay untouched")
	}
}
