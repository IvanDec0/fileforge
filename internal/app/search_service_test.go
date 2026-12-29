package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/testutil"
)

func TestSearchServiceIndexSearchAndClear(t *testing.T) {
	bundle := newTestApp(t)
	if bundle.Search == nil {
		t.Fatal("Search service is not wired into the app bundle")
	}

	rootDir := t.TempDir()
	testutil.WriteFile(t, filepath.Join(rootDir, "alpha.txt"), []byte("alpha needle content"))
	testutil.WriteFile(t, filepath.Join(rootDir, "beta.md"), []byte("beta other content"))

	added := bundle.Search.AddSearchRoot(rootDir)
	if !added.Success || added.Root == nil {
		t.Fatalf("AddSearchRoot = %+v", added)
	}
	roots := bundle.Search.ListSearchRoots()
	if !roots.Success || len(roots.Roots) != 1 || roots.Roots[0].Path != rootDir {
		t.Fatalf("ListSearchRoots = %+v", roots)
	}

	started := bundle.Search.StartSearchIndex(false)
	if !started.Success || started.RunID == "" {
		t.Fatalf("StartSearchIndex = %+v", started)
	}
	var state models.SearchIndexState
	testutil.Eventually(t, 10*time.Second, 5*time.Millisecond, func() bool {
		status := bundle.Search.GetSearchStatus()
		if !status.Success || status.State == nil || status.State.RunID != started.RunID {
			return false
		}
		if status.State.Status == models.JobStatusQueued || status.State.Status == models.JobStatusRunning {
			return false
		}
		state = *status.State
		return true
	})
	if state.Status != models.JobStatusSuccess || state.Totals.FilesIndexed != 2 {
		t.Fatalf("terminal state = %+v", state)
	}

	search := bundle.Search.SearchDocuments(models.SearchRequest{Query: "needle"})
	if !search.Success || len(search.Hits) != 1 || search.Hits[0].Name != "alpha.txt" {
		t.Fatalf("SearchDocuments = %+v", search)
	}
	if invalid := bundle.Search.SearchDocuments(models.SearchRequest{Query: ""}); invalid.Success || invalid.Error == nil || invalid.Error.Code != "SEARCH_QUERY_EMPTY" {
		t.Fatalf("empty query = %+v", invalid)
	}

	status := bundle.Search.GetSearchStatus()
	if !status.Success || status.Summary.Roots != 1 || status.Summary.IndexedFiles != 2 {
		t.Fatalf("status = %+v", status)
	}

	cleared := bundle.Search.ClearSearchIndex()
	if !cleared.Success {
		t.Fatalf("ClearSearchIndex = %+v", cleared)
	}
	after := bundle.Search.GetSearchStatus()
	if !after.Success || after.Summary.Files != 0 || after.Summary.Roots != 0 {
		t.Fatalf("status after clear = %+v", after)
	}
	if noRoots := bundle.Search.StartSearchIndex(false); noRoots.Success || noRoots.Error == nil || noRoots.Error.Code != "SEARCH_NO_ROOTS" {
		t.Fatalf("StartSearchIndex without roots = %+v", noRoots)
	}

	// Removing a configured root also removes its files.
	again := bundle.Search.AddSearchRoot(rootDir)
	if !again.Success || again.Root == nil {
		t.Fatalf("AddSearchRoot again = %+v", again)
	}
	removed := bundle.Search.RemoveSearchRoot(again.Root.ID)
	if !removed.Success {
		t.Fatalf("RemoveSearchRoot = %+v", removed)
	}
	if missing := bundle.Search.RemoveSearchRoot(again.Root.ID); missing.Success || missing.Error == nil || missing.Error.Code != "SEARCH_ROOT_NOT_FOUND" {
		t.Fatalf("RemoveSearchRoot missing = %+v", missing)
	}

	if _, err := os.Stat(filepath.Join(rootDir, "alpha.txt")); err != nil {
		t.Fatalf("search must never modify source files: %v", err)
	}
}

func TestAppBundleExposesSearchService(t *testing.T) {
	bundle := newTestApp(t)
	if bundle.Search == nil || bundle.Search.service == nil {
		t.Fatal("Search service backend is not wired")
	}
	if _, ok := toolWindowRoutes["/search"]; ok {
		t.Fatal("/search is a special page, not a tool window route")
	}
}
