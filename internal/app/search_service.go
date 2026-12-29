package app

import (
	"context"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/search"
)

// SearchService exposes the local Library Search index: user-chosen roots,
// incremental indexing, bounded FTS5 queries and index clearing. It is not a
// tool: its inputs are folders and its state is the local SQLite index.
type SearchService struct {
	service *search.Service
	runtime *Runtime
}

// NewSearchService builds the search service wired to the app runtime and the
// Wails event bus.
func NewSearchService(runtime *Runtime) *SearchService {
	return &SearchService{
		service: search.NewService(search.Config{Bus: WailsBus{}}),
		runtime: runtime,
	}
}

func (s *SearchService) unavailable() *models.SearchError {
	return &models.SearchError{
		Code:    "SEARCH_UNAVAILABLE",
		Message: "The search service is not available.",
	}
}

func (s *SearchService) parentContext() context.Context {
	if s != nil && s.runtime != nil {
		return s.runtime.ContextOrBackground()
	}

	return context.Background()
}

// GetSearchStatus returns the live/last run state and persisted summary.
func (s *SearchService) GetSearchStatus() models.SearchIndexStatusResponse {
	if s == nil || s.service == nil {
		issue := s.unavailable()
		return models.SearchIndexStatusResponse{Message: issue.Message, Warnings: []string{}, Error: issue}
	}

	return s.service.GetStatus()
}

// ListSearchRoots lists the folders configured for indexing.
func (s *SearchService) ListSearchRoots() models.SearchRootsResponse {
	if s == nil || s.service == nil {
		issue := s.unavailable()
		return models.SearchRootsResponse{Message: issue.Message, Roots: []models.SearchRoot{}, Error: issue}
	}

	return s.service.ListRoots()
}

// AddSearchRoot validates and persists one folder.
func (s *SearchService) AddSearchRoot(dir string) models.SearchRootActionResponse {
	if s == nil || s.service == nil {
		issue := s.unavailable()
		return models.SearchRootActionResponse{Message: issue.Message, Error: issue}
	}

	return s.service.AddRoot(dir)
}

// RemoveSearchRoot removes a folder and every indexed file beneath it.
func (s *SearchService) RemoveSearchRoot(rootID int64) models.SearchActionResponse {
	if s == nil || s.service == nil {
		issue := s.unavailable()
		return models.SearchActionResponse{Message: issue.Message, Error: issue}
	}
	result := s.service.RemoveRoot(rootID)
	return models.SearchActionResponse{
		Success: result.Success,
		Message: result.Message,
		Error:   result.Error,
	}
}

// StartSearchIndex starts an incremental (or forced full) indexing run.
func (s *SearchService) StartSearchIndex(forceFull bool) models.SearchIndexStartResponse {
	if s == nil || s.service == nil {
		issue := s.unavailable()
		return models.SearchIndexStartResponse{Message: issue.Message, Error: issue}
	}
	return s.service.StartIndex(s.parentContext(), forceFull)
}

// CancelSearchIndex asks the active indexing run to stop.
func (s *SearchService) CancelSearchIndex() models.SearchActionResponse {
	if s == nil || s.service == nil {
		issue := s.unavailable()
		return models.SearchActionResponse{Message: issue.Message, Error: issue}
	}

	return s.service.CancelIndex()
}

// SearchDocuments runs one bounded full-text query with optional filters.
func (s *SearchService) SearchDocuments(request models.SearchRequest) models.SearchResponse {
	if s == nil || s.service == nil {
		issue := s.unavailable()
		return models.SearchResponse{Hits: []models.SearchHit{}, Message: issue.Message, Error: issue}
	}

	return s.service.Search(request)
}

// ClearSearchIndex deletes every root, indexed file and extracted document.
func (s *SearchService) ClearSearchIndex() models.SearchActionResponse {
	if s == nil || s.service == nil {
		issue := s.unavailable()
		return models.SearchActionResponse{Message: issue.Message, Error: issue}
	}

	return s.service.ClearIndex()
}
