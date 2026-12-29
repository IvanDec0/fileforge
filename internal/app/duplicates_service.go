package app

import (
	"fileforge-desktop/internal/cleanup"
	"fileforge-desktop/internal/duplicates"
	"fileforge-desktop/internal/models"
)

// DuplicatesService exposes the read-only Library scanner and the explicit,
// undoable cleanup actions over its recent scans. It is not a tool: its inputs
// are folders, so it owns a scan registry instead of a job engine.
type DuplicatesService struct {
	service *duplicates.Service
	cleanup *cleanup.Service
	runtime *Runtime
}

// StartScan validates a request, starts a background scan and returns its id.
func (s *DuplicatesService) StartScan(request models.DuplicateScanRequest) models.DuplicateStartResponse {
	if s.service == nil {
		return models.DuplicateStartResponse{Success: false, Message: "the duplicate scanner is not available"}
	}
	// Wails cancels the bound-method context as soon as the RPC returns, so the
	// scan is parented on the application lifetime instead.
	return s.service.StartScan(s.runtime.ContextOrBackground(), request)
}

// PreviewScan validates a request and reports the effective limits without
// reading any folder, so the form can warn before a run.
func (s *DuplicatesService) PreviewScan(request models.DuplicateScanRequest) models.DuplicateScanPlanResponse {
	if s.service == nil {
		return models.DuplicateScanPlanResponse{Success: false, Message: "the duplicate scanner is not available", Warnings: []string{}}
	}

	return s.service.PreviewScan(request)
}

// GetScan returns one scan snapshot, including its groups and warnings.
func (s *DuplicatesService) GetScan(scanID string) models.DuplicateScanStatusResponse {
	if s.service == nil {
		return models.DuplicateScanStatusResponse{Success: false, Message: "the duplicate scanner is not available"}
	}

	return s.service.GetScan(scanID)
}

// CancelScan asks a running scan to stop. Nothing on disk is affected.
func (s *DuplicatesService) CancelScan(scanID string) models.DuplicateScanActionResponse {
	if s.service == nil {
		return models.DuplicateScanActionResponse{Success: false, Message: "the duplicate scanner is not available"}
	}

	return s.service.CancelScan(scanID)
}

// GetDiskUsageChildren returns the bounded direct children of one folder in a
// retained diskUsage scan for lazy treemap drill-down. It never touches disk.
func (s *DuplicatesService) GetDiskUsageChildren(scanID string, path string) models.DuplicateScanDiskUsageChildrenResponse {
	if s.service == nil {
		return models.DuplicateScanDiskUsageChildrenResponse{
			Success:  false,
			Message:  "the duplicate scanner is not available",
			Code:     models.DiskUsageCodeScanNotReady,
			Children: []models.DuplicateScanDiskUsageNode{},
		}
	}

	return s.service.GetDiskUsageChildren(scanID, path)
}

// ListScans lists the retained scans, newest first.
func (s *DuplicatesService) ListScans() models.DuplicateScanListResponse {
	if s.service == nil {
		return models.DuplicateScanListResponse{Success: false, Message: "the duplicate scanner is not available", Scans: []models.DuplicateScanState{}}
	}

	return s.service.ListScans()
}

// PlanCleanup validates a cleanup request against a recent scan and returns a
// read-only dry run with counts, bytes, a bounded preview and warnings. It
// never touches disk.
func (s *DuplicatesService) PlanCleanup(request models.CleanupRequest) models.CleanupPlanResponse {
	if s.cleanup == nil {
		return models.CleanupPlanResponse{
			Success:  false,
			Code:     models.CleanupCodeUnavailable,
			Message:  "the cleanup service is not available",
			Action:   models.CleanupActionTrash,
			Items:    []models.CleanupItem{},
			Warnings: []models.CleanupWarning{},
			MaxItems: cleanup.MaxCleanupItems,
		}
	}

	return s.cleanup.Plan(request)
}

// ExecuteCleanup re-validates a cleanup request and moves the selected files
// to the app Trash (removing still-empty folders), recording a history entry
// that RestoreJob can undo.
func (s *DuplicatesService) ExecuteCleanup(request models.CleanupRequest) models.CleanupExecuteResponse {
	if s.cleanup == nil {
		return models.CleanupExecuteResponse{
			Success:  false,
			Code:     models.CleanupCodeUnavailable,
			Message:  "the cleanup service is not available",
			Action:   models.CleanupActionTrash,
			Trashed:  []models.CleanupItem{},
			Skipped:  []models.CleanupSkippedItem{},
			Warnings: []models.CleanupWarning{},
			MaxItems: cleanup.MaxCleanupItems,
		}
	}

	return s.cleanup.Execute(request)
}
