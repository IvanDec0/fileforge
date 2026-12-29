package app

import (
	"fileforge-desktop/internal/metadata"
	"fileforge-desktop/internal/models"
)

// MetadataService exposes read-only metadata inspection for queued files. It
// never writes, and every file is reported individually so an unsupported or
// malformed file does not hide the rest of the batch.
type MetadataService struct{}

// NewMetadataService builds the read-only metadata inspection service.
func NewMetadataService() *MetadataService {
	return &MetadataService{}
}

// InspectMetadata returns one normalized metadata report per path. Missing,
// unsupported, encrypted and malformed files carry a typed per-file Error.
func (s *MetadataService) InspectMetadata(paths []string) models.MetadataInspectResponse {
	return models.MetadataInspectResponse{
		Success: true,
		Message: "metadata inspected",
		Results: metadata.InspectFiles(paths),
	}
}
