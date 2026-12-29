package search

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
)

type queryFixture struct {
	store *Store
	r1    models.SearchRoot
	r2    models.SearchRoot
	dir1  string
	dir2  string
}

func newQueryFixture(t *testing.T) queryFixture {
	t.Helper()
	store := newTestStore(t)
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	r1, err := store.AddRoot(context.Background(), dir1)
	if err != nil {
		t.Fatalf("add r1: %v", err)
	}
	r2, err := store.AddRoot(context.Background(), dir2)
	if err != nil {
		t.Fatalf("add r2: %v", err)
	}

	records := []FileRecord{
		testRecord(r1.ID, dir1, "a.txt", models.SearchKindText, "alpha beta gamma", 100),
		testRecord(r1.ID, dir1, "alpha.html", models.SearchKindHTML, "nothing here", 200),
		testRecord(r1.ID, filepath.Join(dir1, "sub"), "c.pdf", models.SearchKindPDF, "alpha delta", 300),
		testRecord(r2.ID, dir2, "d.docx", models.SearchKindDOCX, "beta only alpha phrase here", 400),
		testRecord(r2.ID, dir2, "e.srt", models.SearchKindSubtitle, "alpha café résumé", 500),
	}
	for index := range records {
		records[index].MTimeNS = int64(1_700_000_000_000_000_000 + index*1_000_000)
	}
	if upsertErr := store.UpsertBatch(context.Background(), records); upsertErr != nil {
		t.Fatalf("UpsertBatch: %v", upsertErr)
	}

	return queryFixture{store: store, r1: r1, r2: r2, dir1: dir1, dir2: dir2}
}

func TestSearchRankingSnippetAndFields(t *testing.T) {
	fixture := newQueryFixture(t)
	response, searchErr := fixture.store.Search(context.Background(), models.SearchRequest{Query: "alpha"})
	if searchErr != nil {
		t.Fatalf("Search: %v", searchErr)
	}
	if !response.Success || len(response.Hits) != 5 || response.Total != 5 {
		t.Fatalf("response = %+v", response)
	}
	if response.Limit != DefaultSearchLimit || response.Offset != 0 {
		t.Fatalf("limit/offset = %d/%d", response.Limit, response.Offset)
	}
	byName := make(map[string]models.SearchHit, len(response.Hits))
	for _, hit := range response.Hits {
		byName[hit.Name] = hit
	}
	titleMatch := byName["alpha.html"]
	contentMatch := byName["a.txt"]
	if titleMatch.Rank >= contentMatch.Rank {
		t.Fatalf("title match rank %v should beat content match rank %v", titleMatch.Rank, contentMatch.Rank)
	}
	if response.Hits[0].Name != "alpha.html" {
		t.Fatalf("first hit = %q, want title match alpha.html", response.Hits[0].Name)
	}
	a := byName["a.txt"]
	if a.Kind != models.SearchKindText || a.Extension != "txt" || a.SizeBytes != 100 || a.RootID != fixture.r1.ID {
		t.Fatalf("a hit = %+v", a)
	}
	if a.ModifiedAt == 0 {
		t.Fatalf("a modifiedAt = 0")
	}
	wantHighlight := SnippetHighlightStart + "alpha" + SnippetHighlightEnd
	if !strings.Contains(a.Snippet, wantHighlight) {
		t.Fatalf("snippet = %q, want highlight around alpha", a.Snippet)
	}
	if strings.Contains(a.Snippet, "<") || strings.Contains(a.Snippet, ">") {
		t.Fatalf("snippet unexpectedly contains HTML: %q", a.Snippet)
	}
}

func TestSearchFiltersPaginationAndLimits(t *testing.T) {
	fixture := newQueryFixture(t)
	ctx := context.Background()

	cases := []struct {
		name      string
		request   models.SearchRequest
		wantNames []string
	}{
		{
			name:      "kind filter",
			request:   models.SearchRequest{Query: "alpha", Kinds: []string{models.SearchKindHTML}},
			wantNames: []string{"alpha.html"},
		},
		{
			name:      "extension filter with dot and case",
			request:   models.SearchRequest{Query: "alpha", Extensions: []string{".PDF", "pdf"}},
			wantNames: []string{"c.pdf"},
		},
		{
			name:      "root filter",
			request:   models.SearchRequest{Query: "alpha", RootID: &fixture.r2.ID},
			wantNames: []string{"d.docx", "e.srt"},
		},
		{
			name:      "folder prefix filter",
			request:   models.SearchRequest{Query: "alpha", Folder: filepath.Join(fixture.dir1, "sub")},
			wantNames: []string{"c.pdf"},
		},
		{
			name:      "min size filter",
			request:   models.SearchRequest{Query: "alpha", MinSizeBytes: int64Pointer(450)},
			wantNames: []string{"e.srt"},
		},
		{
			name:      "max size filter",
			request:   models.SearchRequest{Query: "alpha", MaxSizeBytes: int64Pointer(250)},
			wantNames: []string{"alpha.html", "a.txt"},
		},
		{
			name:      "size range filter",
			request:   models.SearchRequest{Query: "alpha", MinSizeBytes: int64Pointer(250), MaxSizeBytes: int64Pointer(410)},
			wantNames: []string{"c.pdf", "d.docx"},
		},
		{
			name:      "combined kind and extension",
			request:   models.SearchRequest{Query: "alpha", Kinds: []string{models.SearchKindText}, Extensions: []string{"md", "txt"}},
			wantNames: []string{"a.txt"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			response, searchErr := fixture.store.Search(ctx, tc.request)
			if searchErr != nil {
				t.Fatalf("Search: %v", searchErr)
			}
			names := make([]string, 0, len(response.Hits))
			for _, hit := range response.Hits {
				names = append(names, hit.Name)
			}
			if len(names) != len(tc.wantNames) {
				t.Fatalf("hits = %v, want %v (response=%+v)", names, tc.wantNames, response)
			}
			for _, want := range tc.wantNames {
				if !containsString(names, want) {
					t.Fatalf("hits = %v, missing %q", names, want)
				}
			}
		})
	}

	page, searchErr := fixture.store.Search(ctx, models.SearchRequest{Query: "alpha", Limit: 2, Offset: 1})
	if searchErr != nil {
		t.Fatal(searchErr)
	}
	if len(page.Hits) != 2 || page.Total != 5 || page.Limit != 2 || page.Offset != 1 {
		t.Fatalf("page = %+v", page)
	}
	if page.Hits[0].Name == page.Hits[1].Name {
		t.Fatalf("page duplicated a hit: %+v", page.Hits)
	}

	clamped, searchErr := fixture.store.Search(ctx, models.SearchRequest{Query: "alpha", Limit: 999, Offset: -4})
	if searchErr != nil {
		t.Fatal(searchErr)
	}
	if clamped.Limit != MaxSearchLimit || clamped.Offset != 0 {
		t.Fatalf("clamped limit/offset = %d/%d", clamped.Limit, clamped.Offset)
	}

	empty, searchErr := fixture.store.Search(ctx, models.SearchRequest{Query: "nonexistentterm"})
	if searchErr != nil {
		t.Fatal(searchErr)
	}
	if !empty.Success || len(empty.Hits) != 0 || empty.Total != 0 {
		t.Fatalf("empty result = %+v", empty)
	}
}

func TestSearchFiltersValidation(t *testing.T) {
	fixture := newQueryFixture(t)
	ctx := context.Background()
	missingRoot := int64(99999)

	cases := []struct {
		name     string
		request  models.SearchRequest
		wantCode string
	}{
		{name: "unknown kind", request: models.SearchRequest{Query: "alpha", Kinds: []string{"video"}}, wantCode: CodeFilterInvalid},
		{name: "invalid extension", request: models.SearchRequest{Query: "alpha", Extensions: []string{"bad/ext"}}, wantCode: CodeFilterInvalid},
		{name: "missing root", request: models.SearchRequest{Query: "alpha", RootID: &missingRoot}, wantCode: CodeRootNotFound},
		{name: "non-positive root", request: models.SearchRequest{Query: "alpha", RootID: int64Pointer(0)}, wantCode: CodeFilterInvalid},
		{name: "negative min size", request: models.SearchRequest{Query: "alpha", MinSizeBytes: int64Pointer(-1)}, wantCode: CodeFilterInvalid},
		{name: "negative max size", request: models.SearchRequest{Query: "alpha", MaxSizeBytes: int64Pointer(-1)}, wantCode: CodeFilterInvalid},
		{name: "min greater than max", request: models.SearchRequest{Query: "alpha", MinSizeBytes: int64Pointer(10), MaxSizeBytes: int64Pointer(5)}, wantCode: CodeFilterInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, searchErr := fixture.store.Search(ctx, tc.request)
			if searchErr == nil || searchErr.Code != tc.wantCode {
				t.Fatalf("err = %+v, want code %s", searchErr, tc.wantCode)
			}
		})
	}
}

func TestSearchQuerySyntaxDiacriticsAndSafety(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	rootDir := t.TempDir()
	root, addErr := store.AddRoot(ctx, rootDir)
	if addErr != nil {
		t.Fatal(addErr)
	}
	records := []FileRecord{
		testRecord(root.ID, rootDir, "one.txt", models.SearchKindText, "Café résumé alpha beta exact phrase here", 10),
		testRecord(root.ID, rootDir, "two.txt", models.SearchKindText, "alpha delta without the other word", 10),
		testRecord(root.ID, rootDir, "three.txt", models.SearchKindText, "beta gamma only", 10),
	}
	if upsertErr := store.UpsertBatch(ctx, records); upsertErr != nil {
		t.Fatal(upsertErr)
	}

	assertNames := func(query string, want ...string) {
		t.Helper()
		response, searchErr := store.Search(ctx, models.SearchRequest{Query: query})
		if searchErr != nil {
			t.Fatalf("query %q: %v", query, searchErr)
		}
		names := make([]string, 0, len(response.Hits))
		for _, hit := range response.Hits {
			names = append(names, hit.Name)
		}
		if len(names) != len(want) {
			t.Fatalf("query %q hits = %v, want %v", query, names, want)
		}
		for _, expected := range want {
			if !containsString(names, expected) {
				t.Fatalf("query %q hits = %v, missing %q", query, names, expected)
			}
		}
	}

	assertNames("cafe", "one.txt")
	assertNames("resume", "one.txt")
	assertNames("CAFÉ", "one.txt")
	assertNames("alpha beta", "one.txt")
	assertNames(`"alpha beta"`, "one.txt")
	assertNames(`"exact phrase"`, "one.txt")
	assertNames("alpha -beta", "two.txt")
	assertNames("beta -delta -other", "one.txt", "three.txt")
	assertNames("alpha OR beta") // OR is quoted as a term, so AND fails safely.
	assertNames(`alpha "beta`, "one.txt")
	assertNames("alpha", "one.txt", "two.txt")
	assertNames("alpha (beta) ---", "one.txt")

	errorCases := []struct {
		query    string
		wantCode string
	}{
		{query: "", wantCode: CodeQueryEmpty},
		{query: "   \t\n", wantCode: CodeQueryEmpty},
		{query: `""`, wantCode: CodeQueryEmpty},
		{query: `"`, wantCode: CodeQueryEmpty},
		{query: "---", wantCode: CodeQueryEmpty},
		{query: "*** ...", wantCode: CodeQueryEmpty},
		{query: "-beta", wantCode: CodeQueryInvalid},
		{query: strings.Repeat("a", MaxQueryRunes+1), wantCode: CodeQueryTooLong},
		{query: strings.Repeat("term ", MaxQueryTerms+1), wantCode: CodeQueryInvalid},
	}
	for _, tc := range errorCases {
		_, searchErr := store.Search(ctx, models.SearchRequest{Query: tc.query})
		if searchErr == nil || searchErr.Code != tc.wantCode {
			t.Fatalf("query %q err = %+v, want %s", tc.query, searchErr, tc.wantCode)
		}
	}
}

func TestSearchTotalCountIsCapped(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	rootDir := t.TempDir()
	root, addErr := store.AddRoot(ctx, rootDir)
	if addErr != nil {
		t.Fatal(addErr)
	}
	const totalRecords = MaxTotalCount + 5
	records := make([]FileRecord, 0, totalRecords)
	for index := 0; index < totalRecords; index++ {
		records = append(records, testRecord(root.ID, rootDir, fmt.Sprintf("doc-%05d.txt", index), models.SearchKindText, "sharedtoken body", 18))
	}
	for start := 0; start < len(records); start += 1000 {
		end := start + 1000
		if end > len(records) {
			end = len(records)
		}
		if upsertErr := store.UpsertBatch(ctx, records[start:end]); upsertErr != nil {
			t.Fatal(upsertErr)
		}
	}
	response, searchErr := store.Search(ctx, models.SearchRequest{Query: "sharedtoken", Limit: 5})
	if searchErr != nil {
		t.Fatalf("Search: %v", searchErr)
	}
	if len(response.Hits) != 5 || response.Total != MaxTotalCount || !response.TotalCapped {
		t.Fatalf("response total=%d capped=%v hits=%d, want total=%d capped=true hits=5", response.Total, response.TotalCapped, len(response.Hits), MaxTotalCount)
	}
}

func TestTrimSnippetBoundsAndBalancesMarkers(t *testing.T) {
	snippet := SnippetHighlightStart + "highlighted" + SnippetHighlightEnd + strings.Repeat(" long", 300)
	trimmed := trimSnippet(snippet, 40)
	runes := []rune(trimmed)
	if len(runes) > 40+3 { // ellipsis plus a balanced pair of markers
		t.Fatalf("trimmed rune length = %d (%q)", len(runes), trimmed)
	}
	visible := strings.ReplaceAll(strings.ReplaceAll(trimmed, SnippetHighlightStart, ""), SnippetHighlightEnd, "")
	if utf8RuneCount(strings.TrimSuffix(visible, "…")) > 40 {
		t.Fatalf("visible snippet exceeds bound: %q", trimmed)
	}
	if !strings.HasPrefix(trimmed, SnippetHighlightStart+"highlighted"+SnippetHighlightEnd) {
		t.Fatalf("trimmed lost leading highlight: %q", trimmed)
	}
	if !strings.HasSuffix(trimmed, "…") {
		t.Fatalf("trimmed should end with ellipsis: %q", trimmed)
	}

	open := trimSnippet(SnippetHighlightStart+strings.Repeat("x", 80), 10)
	if !strings.HasSuffix(stripTrailingEllipsis(open), SnippetHighlightEnd) {
		t.Fatalf("open highlight not closed: %q", open)
	}
	if strings.Contains(trimSnippet("a\nb\tc", 50), "\n") {
		t.Fatalf("newlines should collapse to spaces")
	}
}

func utf8RuneCount(value string) int { return len([]rune(value)) }

func stripTrailingEllipsis(value string) string {
	return strings.TrimSuffix(value, "…")
}

func int64Pointer(value int64) *int64 { return &value }

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
