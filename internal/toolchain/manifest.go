package toolchain

import (
	"context"
	"encoding/json"
	"os"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/netguard"
	"fileforge-desktop/internal/platform/fsx"
)

// manifest is the informational install record. Status still verifies the
// files directly, so a stale or missing manifest never marks components ready.
type manifest struct {
	Version      int                 `json:"version"`
	GeneratedAt  string              `json:"generatedAt"`
	Model        string              `json:"model"`
	OCRLanguages []string            `json:"ocrLanguages"`
	Components   []manifestComponent `json:"components"`
}

type manifestComponent struct {
	ID      string `json:"id"`
	Path    string `json:"path,omitempty"`
	Version string `json:"version,omitempty"`
}

func writeManifest(root, model string, languages []string, components []models.ToolchainComponent) error {
	record := manifest{
		Version:      1,
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		Model:        model,
		OCRLanguages: append([]string{}, languages...),
		Components:   make([]manifestComponent, 0, len(components)),
	}
	for _, component := range components {
		if !component.Ready {
			continue
		}

		record.Components = append(record.Components, manifestComponent{
			ID:      component.ID,
			Path:    component.Path,
			Version: component.Version,
		})
	}

	payload, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')

	return fsx.WriteAtomic(manifestFilePath(root), payload, 0o644)
}

func readManifest(path string) (manifest, error) {
	var record manifest

	payload, err := os.ReadFile(path)
	if err != nil {
		return record, err
	}
	if err := json.Unmarshal(payload, &record); err != nil {
		return manifest{}, err
	}

	return record, nil
}

const (
	// condaRegistryHost and pypiRegistryHost are the package indexes the
	// installer children contact. Their CDNs (anaconda.org, files.pythonhosted.org)
	// may serve the bytes; FileForge can only attribute the index it asked the
	// child to use, not the child's actual byte stream.
	condaRegistryHost = "conda.anaconda.org"
	pypiRegistryHost  = "pypi.org"
)

// runRegistryCommand gates and records a package installation child. Offline
// mode refuses it before the process starts; an allowed install is recorded as
// an attributed child-process operation, never with a byte count.
func (s *Service) runRegistryCommand(ctx context.Context, registryHost, name string, args []string, environment []string) ([]byte, error) {
	if offlineErr := netguard.EnsureOnline("tool-install", registryHost); offlineErr != nil {
		return nil, offlineErr
	}
	netguard.RecordChildProcess(ctx, "https://"+registryHost, netguard.PurposeToolDownload)

	return s.runner.Run(ctx, name, args, environment)
}
