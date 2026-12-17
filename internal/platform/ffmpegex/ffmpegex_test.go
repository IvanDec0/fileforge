package ffmpegex

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"fileforge-desktop/internal/platform/execx"
)

func TestWithGlobalArgsPrependsFlagsWithoutMutatingCallerSlice(t *testing.T) {
	args := make([]string, 2, 8)
	args[0] = "-i"
	args[1] = "input.mp4"
	original := slices.Clone(args)

	got := WithGlobalArgs(args)
	want := append(slices.Clone(GlobalArgs), original...)
	if !slices.Equal(got, want) {
		t.Fatalf("WithGlobalArgs() = %v, want %v", got, want)
	}
	if !slices.Equal(args, original) {
		t.Fatalf("WithGlobalArgs mutated caller slice: got %v, want %v", args, original)
	}
	if empty := WithGlobalArgs(nil); !slices.Equal(empty, GlobalArgs) {
		t.Fatalf("WithGlobalArgs(nil) = %v, want %v", empty, GlobalArgs)
	}

	got[0] = "-changed"
	if GlobalArgs[0] != "-hide_banner" {
		t.Fatalf("WithGlobalArgs aliased GlobalArgs: %v", GlobalArgs)
	}
	if !slices.Equal(args, original) {
		t.Fatalf("mutating result changed caller slice: got %v, want %v", args, original)
	}
}

func TestTempOutputPath(t *testing.T) {
	t.Run("returns unique removed sibling with same extension", func(t *testing.T) {
		dir := t.TempDir()
		output := filepath.Join(dir, "clip.mp4")

		first, err := TempOutputPath(output)
		if err != nil {
			t.Fatalf("TempOutputPath() error = %v", err)
		}
		second, err := TempOutputPath(output)
		if err != nil {
			t.Fatalf("TempOutputPath() second call error = %v", err)
		}

		for _, candidate := range []string{first, second} {
			if filepath.Dir(candidate) != dir {
				t.Fatalf("temp path dir = %q, want %q", filepath.Dir(candidate), dir)
			}
			if filepath.Ext(candidate) != ".mp4" {
				t.Fatalf("temp path ext = %q, want .mp4", filepath.Ext(candidate))
			}
			if candidate == output {
				t.Fatalf("temp path equals destination %q", output)
			}
			if _, err := os.Stat(candidate); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("placeholder %q was not removed: %v", candidate, err)
			}
		}
		if first == second {
			t.Fatalf("TempOutputPath returned duplicate path %q", first)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read temp dir: %v", err)
		}
		if len(entries) != 0 {
			t.Fatalf("temp dir has leftover entries: %v", entries)
		}
	})

	t.Run("rejects empty path", func(t *testing.T) {
		for _, output := range []string{"", "   ", "\t\n"} {
			got, err := TempOutputPath(output)
			if err == nil {
				t.Fatalf("TempOutputPath(%q) error = nil, want error", output)
			}
			if got != "" {
				t.Fatalf("TempOutputPath(%q) = %q, want empty", output, got)
			}
			if !strings.Contains(err.Error(), "output path is required") {
				t.Fatalf("TempOutputPath(%q) error = %q, want required message", output, err)
			}
		}
	})

	t.Run("errors when directory is missing", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing", "clip.mp4")
		if got, err := TempOutputPath(missing); err == nil {
			t.Fatalf("TempOutputPath(%q) = %q, want error", missing, got)
		}
	})
}

func TestPublishOutput(t *testing.T) {
	t.Run("creates parent directory", func(t *testing.T) {
		dir := t.TempDir()
		temp := filepath.Join(dir, "temp.bin")
		mustWriteTestFile(t, temp, "encoded")
		output := filepath.Join(dir, "nested", "deeper", "out.mp4")

		if err := PublishOutput(temp, output); err != nil {
			t.Fatalf("PublishOutput() error = %v", err)
		}
		data, err := os.ReadFile(output)
		if err != nil {
			t.Fatalf("read published output: %v", err)
		}
		if string(data) != "encoded" {
			t.Fatalf("published output = %q, want %q", data, "encoded")
		}
		if _, err := os.Stat(temp); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("temp file %q still exists after publish: %v", temp, err)
		}
	})

	t.Run("replaces existing destination", func(t *testing.T) {
		dir := t.TempDir()
		output := filepath.Join(dir, "out.mp4")
		mustWriteTestFile(t, output, "old")
		temp := filepath.Join(dir, "temp.mp4")
		mustWriteTestFile(t, temp, "new")

		if err := PublishOutput(temp, output); err != nil {
			t.Fatalf("PublishOutput() error = %v", err)
		}
		data, err := os.ReadFile(output)
		if err != nil {
			t.Fatalf("read replaced output: %v", err)
		}
		if string(data) != "new" {
			t.Fatalf("replaced output = %q, want %q", data, "new")
		}
		if _, err := os.Stat(temp); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("temp file %q still exists after publish: %v", temp, err)
		}
	})

	t.Run("rejects empty output path", func(t *testing.T) {
		dir := t.TempDir()
		temp := filepath.Join(dir, "temp.mp4")
		mustWriteTestFile(t, temp, "keep")

		for _, output := range []string{"", "   "} {
			err := PublishOutput(temp, output)
			if err == nil {
				t.Fatalf("PublishOutput(%q) error = nil, want error", output)
			}
			if !strings.Contains(err.Error(), "output path is required") {
				t.Fatalf("PublishOutput(%q) error = %q, want required message", output, err)
			}
		}
		data, err := os.ReadFile(temp)
		if err != nil {
			t.Fatalf("temp file was removed on rejected publish: %v", err)
		}
		if string(data) != "keep" {
			t.Fatalf("temp file content = %q, want %q", data, "keep")
		}
	})

	t.Run("reports missing temp file", func(t *testing.T) {
		dir := t.TempDir()
		output := filepath.Join(dir, "nested", "out.mp4")
		if err := PublishOutput(filepath.Join(dir, "missing.tmp"), output); err == nil {
			t.Fatal("PublishOutput() error = nil, want error for missing temp file")
		}
	})
}

func TestRemoveTempOutput(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "temp.mp4")
	mustWriteTestFile(t, existing, "temp")

	RemoveTempOutput(existing)
	if _, err := os.Stat(existing); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp file still exists after removal: %v", err)
	}

	RemoveTempOutput(filepath.Join(dir, "missing.mp4"))
	RemoveTempOutput("")
	RemoveTempOutput("   ")
}

func TestCommandRunError(t *testing.T) {
	t.Run("nil error returns nil", func(t *testing.T) {
		if err := CommandRunError(execx.Result{ExitCode: 1, Stderr: "ignored"}, nil); err != nil {
			t.Fatalf("CommandRunError(..., nil) = %v, want nil", err)
		}
	})

	t.Run("wraps plain cause and trims stderr", func(t *testing.T) {
		cause := errors.New("boom")
		err := CommandRunError(execx.Result{Stderr: "  decoder failed\n"}, cause)
		if err == nil {
			t.Fatal("CommandRunError() error = nil, want error")
		}
		if !errors.Is(err, cause) {
			t.Fatalf("error %v does not wrap cause", err)
		}
		if got, want := err.Error(), "command failed: boom (decoder failed)"; got != want {
			t.Fatalf("error = %q, want %q", got, want)
		}
	})

	t.Run("unwraps execx error cause", func(t *testing.T) {
		cause := errors.New("exit status 1")
		execErr := &execx.Error{
			Path:     "ffmpeg",
			ExitCode: 1,
			Err:      cause,
			Stderr:   "execx detail",
		}
		err := CommandRunError(execx.Result{Stderr: "  result detail \n"}, execErr)
		if err == nil {
			t.Fatal("CommandRunError() error = nil, want error")
		}
		if !errors.Is(err, cause) {
			t.Fatalf("error %v does not wrap execx cause", err)
		}
		if got, want := err.Error(), "command failed: exit status 1 (result detail)"; got != want {
			t.Fatalf("error = %q, want %q", got, want)
		}
	})

	t.Run("wraps execx error without cause directly", func(t *testing.T) {
		execErr := &execx.Error{Path: "ffmpeg", ExitCode: 1}
		err := CommandRunError(execx.Result{}, execErr)
		if err == nil {
			t.Fatal("CommandRunError() error = nil, want error")
		}
		if !errors.Is(err, execErr) {
			t.Fatalf("error %v does not wrap execx error", err)
		}
	})
}

func mustWriteTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
