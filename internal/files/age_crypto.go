package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
)

const (
	ageFileExtension  = "age"
	cryptoTempPattern = ".fileforge-crypto-*.tmp"
	cryptoCopyWeight  = 256 << 10
)

// cryptoOptionError builds the canonical error through the caller's code.
func cryptoOptionError(code, message string, details map[string]any) *models.JobError {
	return models.NewCanonicalJobError(code, message, details)
}

func cryptoInputMode(req models.JobRequest, optionCode string) *models.JobError {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" && mode != "batch" {
		return cryptoOptionError(optionCode, "mode must be single or batch", nil)
	}

	return nil
}

func cryptoStringOption(options map[string]any, key string, optionCode string) (string, bool, *models.JobError) {
	if options == nil {
		return "", false, nil
	}
	raw, exists := options[key]
	if !exists || raw == nil {
		return "", false, nil
	}
	value, ok := raw.(string)
	if !ok {
		return "", true, cryptoOptionError(optionCode, fmt.Sprintf("options.%s must be a string", key), nil)
	}

	return value, true, nil
}

func validateCryptoOutputDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return errors.New("not a directory")
	}
	probe, err := os.CreateTemp(dir, ".fileforge-crypto-probe-*")
	if err != nil {
		return err
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)

	return nil
}

func copyWithContext(ctx context.Context, dst io.Writer, src io.Reader, buf []byte) (int64, error) {
	var total int64
	for {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				return total, err
			}
		}
		read, readErr := src.Read(buf)
		if read > 0 {
			written, writeErr := dst.Write(buf[:read])
			total += int64(written)
			if writeErr != nil {
				return total, writeErr
			}
			if written != read {
				return total, io.ErrShortWrite
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return total, nil
			}
			return total, readErr
		}
	}
}

// recordingRecipient captures the file key age generates for one file so the
// tool can prove the written ciphertext decrypts before publishing it. The key
// lives only in memory for the item and is never persisted or logged.
type recordingRecipient struct {
	inner   age.Recipient
	fileKey []byte
}

func (r *recordingRecipient) capture(fileKey []byte) {
	r.fileKey = append([]byte(nil), fileKey...)
}

func (r *recordingRecipient) Wrap(fileKey []byte) ([]*age.Stanza, error) {
	r.capture(fileKey)

	return r.inner.Wrap(fileKey)
}

func (r *recordingRecipient) WrapWithLabels(fileKey []byte) ([]*age.Stanza, []string, error) {
	r.capture(fileKey)
	if withLabels, ok := r.inner.(age.RecipientWithLabels); ok {
		return withLabels.WrapWithLabels(fileKey)
	}
	stanzas, err := r.inner.Wrap(fileKey)

	return stanzas, nil, err
}

type decryptIdentitySet struct {
	identities []age.Identity
}

func loadDecryptIdentities(mode, password, identityPath string) (decryptIdentitySet, *models.JobError) {
	switch mode {
	case decryptModePassphrase:
		identity, err := age.NewScryptIdentity(password)
		if err != nil {
			return decryptIdentitySet{}, models.NewCanonicalJobError(ErrorCodeDecryptPasswordRequired, "options.password is required for passphrase mode", nil)
		}
		return decryptIdentitySet{identities: []age.Identity{identity}}, nil
	case decryptModeIdentity:
		file, err := os.Open(identityPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return decryptIdentitySet{}, models.NewCanonicalJobError(
					ErrorCodeDecryptIdentityNotFound,
					fmt.Sprintf("%s was not found", filepath.Base(identityPath)),
					map[string]any{"identityPath": identityPath},
				)
			}
			return decryptIdentitySet{}, models.NewCanonicalJobError(
				ErrorCodeDecryptIdentityInvalid,
				fmt.Sprintf("%s could not be read as an age identity file", filepath.Base(identityPath)),
				map[string]any{"identityPath": identityPath},
			)
		}
		defer file.Close()
		info, statErr := file.Stat()
		if statErr != nil || info.IsDir() {
			return decryptIdentitySet{}, models.NewCanonicalJobError(
				ErrorCodeDecryptIdentityInvalid,
				fmt.Sprintf("%s is not a readable age identity file", filepath.Base(identityPath)),
				map[string]any{"identityPath": identityPath},
			)
		}
		identities, parseErr := age.ParseIdentities(file)
		if parseErr != nil || len(identities) == 0 {
			details := map[string]any{"identityPath": identityPath}
			if parseErr != nil {
				details["reason"] = parseErr.Error()
			}
			return decryptIdentitySet{}, models.NewCanonicalJobError(
				ErrorCodeDecryptIdentityInvalid,
				fmt.Sprintf("%s is not a valid age identity file", filepath.Base(identityPath)),
				details,
			)
		}
		return decryptIdentitySet{identities: identities}, nil
	default:
		return decryptIdentitySet{}, models.NewCanonicalJobError(ErrorCodeDecryptModeInvalid, "mode must be passphrase or identity", nil)
	}
}

func ageInputHeaderValid(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := age.ExtractHeader(file); err != nil {
		return err
	}

	return nil
}

func encryptStem(path string) string {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		return base
	}

	return stem
}

func agePlannedEncryptOutput(inputPath, outputDir string, used map[string]struct{}) models.PlannedOutput {
	targetDir := strings.TrimSpace(outputDir)
	if targetDir == "" {
		targetDir = filepath.Dir(inputPath)
	}
	base := encryptStem(inputPath)
	outputPath, adjusted := outputplan.UniqueFilePath(filepath.Clean(targetDir), base, ageFileExtension, used)
	planned := models.PlannedOutput{
		InputPath:   inputPath,
		OutputPath:  outputPath,
		OutputKind:  "file",
		OutputCount: 1,
	}
	if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s.%s already exists. Saving as %s.", base, ageFileExtension, filepath.Base(outputPath)))
	}

	return planned
}

func ageOutputNameParts(inputPath string) (dir, base, ext, natural string) {
	dir = filepath.Dir(inputPath)
	rawBase := filepath.Base(inputPath)
	if strings.EqualFold(filepath.Ext(rawBase), "."+ageFileExtension) {
		stripped := rawBase[:len(rawBase)-len("."+ageFileExtension)]
		if stripped == "" {
			stripped = "file_decrypted"
		}
		ext = filepath.Ext(stripped)
		base = strings.TrimSuffix(stripped, ext)
		if base == "" {
			base = stripped
			ext = ""
		}
		return dir, base, ext, base + ext
	}
	extIn := filepath.Ext(rawBase)
	stem := strings.TrimSuffix(rawBase, extIn)
	if stem == "" {
		stem = rawBase
	}
	base = stem + "_decrypted"

	return dir, base, "", base
}

func agePlannedDecryptOutput(inputPath, outputDir string, used map[string]struct{}) models.PlannedOutput {
	dir, base, ext, natural := ageOutputNameParts(inputPath)
	targetDir := strings.TrimSpace(outputDir)
	if targetDir == "" {
		targetDir = dir
	}
	outputPath, adjusted := outputplan.UniqueFilePath(filepath.Clean(targetDir), base, ext, used)
	planned := models.PlannedOutput{
		InputPath:   inputPath,
		OutputPath:  outputPath,
		OutputKind:  "file",
		OutputCount: 1,
	}
	if adjusted {
		planned.Adjusted = true
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s already exists. Saving as %s.", natural, filepath.Base(outputPath)))
	}

	return planned
}

func ensureTargetFree(outputPath string) error {
	_, err := os.Lstat(outputPath)
	if err == nil {
		return os.ErrExist
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return err
}

func stageFilePermissions(info os.FileInfo) os.FileMode {
	if info != nil {
		if perm := info.Mode().Perm(); perm != 0 {
			return perm
		}
	}

	return 0o644
}

func publishStagedFile(stagedPath, outputPath string) error {
	if err := ensureTargetFree(outputPath); err != nil {
		return err
	}

	return os.Rename(stagedPath, outputPath)
}
