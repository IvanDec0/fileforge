package search

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"fileforge-desktop/internal/models"
)

const (
	// SnippetHighlightStart and SnippetHighlightEnd wrap matched tokens in
	// snippets. They are control characters so extracted text (which is
	// sanitized) can never contain them; the UI renders them as text spans.
	SnippetHighlightStart = "\x01"
	SnippetHighlightEnd   = "\x02"

	DefaultSearchLimit = 50
	MaxSearchLimit     = 200
	MaxSearchOffset    = 10_000
	MaxQueryRunes      = 512
	MaxQueryTerms      = 16
	MaxTotalCount      = 10_000
	MaxSnippetRunes    = 600
	snippetTokenCount  = 24
)

type parsedQuery struct {
	Positive []string
	Negative []string
}

// parseSearchQuery turns free-form input into bounded quoted terms and phrases.
// Default AND semantics apply across terms; "quotes" keep phrases together and
// a leading minus negates a term or phrase.
func parseSearchQuery(raw string) (parsedQuery, *Error) {
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r == 0:
			return ' '
		case r == '\n' || r == '\r' || r == '\t':
			return ' '
		case r < 0x20 || r == 0x7f:
			return ' '
		default:
			return r
		}
	}, raw)
	trimmed := strings.TrimSpace(cleaned)
	if trimmed == "" {
		return parsedQuery{}, &Error{Code: CodeQueryEmpty, Message: "Enter a search term."}
	}
	if utf8.RuneCountInString(trimmed) > MaxQueryRunes {
		return parsedQuery{}, &Error{
			Code:    CodeQueryTooLong,
			Message: fmt.Sprintf("Search queries are limited to %d characters.", MaxQueryRunes),
		}
	}

	runes := []rune(trimmed)
	var parsed parsedQuery
	for index := 0; index < len(runes); {
		for index < len(runes) && unicode.IsSpace(runes[index]) {
			index++
		}
		if index >= len(runes) {
			break
		}
		negated := false
		if runes[index] == '-' && index+1 < len(runes) && !unicode.IsSpace(runes[index+1]) {
			next := runes[index+1]
			if next == '"' || unicode.IsLetter(next) || unicode.IsNumber(next) {
				negated = true
				index++
			}
		}
		if index >= len(runes) {
			break
		}

		var term string
		if runes[index] == '"' {
			index++
			var builder strings.Builder
			for index < len(runes) {
				if runes[index] == '"' {
					if index+1 < len(runes) && runes[index+1] == '"' {
						builder.WriteRune('"')
						index += 2
						continue
					}
					index++
					break
				}
				builder.WriteRune(runes[index])
				index++
			}
			term = strings.TrimSpace(builder.String())
		} else {
			start := index
			for index < len(runes) && !unicode.IsSpace(runes[index]) && runes[index] != '"' {
				index++
			}
			term = strings.TrimSpace(string(runes[start:index]))
		}
		if term == "" || !hasSearchToken(term) {
			// Empty pairs and punctuation-only terms ("""", "---", "***")
			// carry no searchable token and are ignored instead of producing
			// an FTS5 empty phrase that can never match.
			continue
		}
		if negated {
			parsed.Negative = append(parsed.Negative, term)
		} else {
			parsed.Positive = append(parsed.Positive, term)
		}
		if len(parsed.Positive)+len(parsed.Negative) > MaxQueryTerms {
			return parsedQuery{}, &Error{
				Code:    CodeQueryInvalid,
				Message: fmt.Sprintf("Use at most %d search terms.", MaxQueryTerms),
			}
		}
	}
	if len(parsed.Positive) == 0 {
		if len(parsed.Negative) == 0 {
			return parsedQuery{}, &Error{Code: CodeQueryEmpty, Message: "Enter a search term."}
		}
		return parsedQuery{}, &Error{
			Code:    CodeQueryInvalid,
			Message: "A search needs at least one positive term.",
		}
	}

	return parsed, nil
}

func hasSearchToken(term string) bool {
	for _, r := range term {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return true
		}
	}
	return false
}

func ftsQuote(term string) string {
	return `"` + strings.ReplaceAll(term, `"`, `""`) + `"`
}

func (q parsedQuery) matchExpression() string {
	var builder strings.Builder
	if len(q.Positive) == 1 {
		builder.WriteString(ftsQuote(q.Positive[0]))
	} else {
		builder.WriteString("(")
		for index, term := range q.Positive {
			if index > 0 {
				builder.WriteString(" AND ")
			}
			builder.WriteString(ftsQuote(term))
		}
		builder.WriteString(")")
	}
	if len(q.Negative) > 0 {
		builder.WriteString(" NOT (")
		for index, term := range q.Negative {
			if index > 0 {
				builder.WriteString(" OR ")
			}
			builder.WriteString(ftsQuote(term))
		}
		builder.WriteString(")")
	}

	return builder.String()
}

type searchFilters struct {
	clauses []string
	args    []any
}

func buildSearchFilters(ctx context.Context, store *Store, request models.SearchRequest) (searchFilters, *Error) {
	filters := searchFilters{}
	if len(request.Kinds) > 0 {
		seen := make(map[string]struct{})
		kinds := make([]string, 0, len(request.Kinds))
		for _, raw := range request.Kinds {
			kind := strings.ToLower(strings.TrimSpace(raw))
			if kind == "" {
				continue
			}
			if !validKind(kind) {
				return filters, &Error{Code: CodeFilterInvalid, Message: fmt.Sprintf("Unknown document kind %q.", raw)}
			}
			if _, ok := seen[kind]; ok {
				continue
			}
			seen[kind] = struct{}{}
			kinds = append(kinds, kind)
		}
		if len(kinds) > 0 {
			placeholders := make([]string, len(kinds))
			for index, kind := range kinds {
				placeholders[index] = "?"
				filters.args = append(filters.args, kind)
			}
			filters.clauses = append(filters.clauses, "f.kind IN ("+strings.Join(placeholders, ", ")+")")
		}
	}
	if len(request.Extensions) > 0 {
		seen := make(map[string]struct{})
		extensions := make([]string, 0, len(request.Extensions))
		for _, raw := range request.Extensions {
			if strings.TrimSpace(raw) == "" {
				continue
			}
			ext := normalizeExtension(raw)
			if ext == "" {
				return filters, &Error{Code: CodeFilterInvalid, Message: fmt.Sprintf("Invalid extension filter %q.", raw)}
			}
			if _, ok := seen[ext]; ok {
				continue
			}
			seen[ext] = struct{}{}
			extensions = append(extensions, ext)
		}
		if len(extensions) > 0 {
			placeholders := make([]string, len(extensions))
			for index, ext := range extensions {
				placeholders[index] = "?"
				filters.args = append(filters.args, ext)
			}
			filters.clauses = append(filters.clauses, "f.ext IN ("+strings.Join(placeholders, ", ")+")")
		}
	}
	if request.RootID != nil {
		if *request.RootID <= 0 {
			return filters, &Error{Code: CodeFilterInvalid, Message: "Choose a valid indexed folder."}
		}
		var found int
		if err := store.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM roots WHERE id = ?`, *request.RootID).Scan(&found); err != nil {
			return filters, storeError("check root filter", err)
		}
		if found == 0 {
			return filters, &Error{Code: CodeRootNotFound, Message: "The selected indexed folder no longer exists."}
		}
		filters.clauses = append(filters.clauses, "f.root_id = ?")
		filters.args = append(filters.args, *request.RootID)
	}
	if folder := strings.TrimSpace(request.Folder); folder != "" {
		cleaned := filepath.Clean(folder)
		prefix := cleaned
		separator := string(os.PathSeparator)
		if !strings.HasSuffix(prefix, separator) {
			prefix += separator
		}
		filters.clauses = append(filters.clauses, "(f.path = ? OR substr(f.path, 1, ?) = ?)")
		filters.args = append(filters.args, cleaned, utf8.RuneCountInString(prefix), prefix)
	}
	if request.MinSizeBytes != nil {
		if *request.MinSizeBytes < 0 {
			return filters, &Error{Code: CodeFilterInvalid, Message: "The minimum size cannot be negative."}
		}
		filters.clauses = append(filters.clauses, "f.size_bytes >= ?")
		filters.args = append(filters.args, *request.MinSizeBytes)
	}
	if request.MaxSizeBytes != nil {
		if *request.MaxSizeBytes < 0 {
			return filters, &Error{Code: CodeFilterInvalid, Message: "The maximum size cannot be negative."}
		}
		filters.clauses = append(filters.clauses, "f.size_bytes <= ?")
		filters.args = append(filters.args, *request.MaxSizeBytes)
	}
	if request.MinSizeBytes != nil && request.MaxSizeBytes != nil && *request.MinSizeBytes > *request.MaxSizeBytes {
		return filters, &Error{Code: CodeFilterInvalid, Message: "The minimum size cannot be larger than the maximum size."}
	}

	return filters, nil
}

func validKind(kind string) bool {
	switch kind {
	case models.SearchKindText, models.SearchKindHTML, models.SearchKindEPUB,
		models.SearchKindDOCX, models.SearchKindPDF, models.SearchKindSubtitle:
		return true
	default:
		return false
	}
}

// Search runs one bounded full-text query. Raw user input is parsed and every
// term is quoted before it reaches FTS5, so punctuation and FTS operators in
// input can never cause a syntax error.
func (s *Store) Search(ctx context.Context, request models.SearchRequest) (models.SearchResponse, *Error) {
	response := models.SearchResponse{
		Hits:   []models.SearchHit{},
		Limit:  DefaultSearchLimit,
		Offset: 0,
	}
	if err := s.checkOpen(); err != nil {
		return response, err
	}

	parsed, queryErr := parseSearchQuery(request.Query)
	if queryErr != nil {
		return response, queryErr
	}
	filters, filterErr := buildSearchFilters(ctx, s, request)
	if filterErr != nil {
		return response, filterErr
	}

	limit := request.Limit
	if limit <= 0 {
		limit = DefaultSearchLimit
	}
	if limit > MaxSearchLimit {
		limit = MaxSearchLimit
	}
	offset := request.Offset
	if offset < 0 {
		offset = 0
	}
	if offset > MaxSearchOffset {
		offset = MaxSearchOffset
	}
	response.Limit = limit
	response.Offset = offset

	match := parsed.matchExpression()
	where := "WHERE docs MATCH ? AND f.state = 'indexed'"
	if len(filters.clauses) > 0 {
		where += " AND " + strings.Join(filters.clauses, " AND ")
	}

	countArgs := make([]any, 0, 2+len(filters.args))
	countArgs = append(countArgs, match)
	countArgs = append(countArgs, filters.args...)
	countArgs = append(countArgs, MaxTotalCount+1)
	countQuery := `SELECT COUNT(*) FROM (SELECT 1 FROM docs JOIN files f ON f.id = docs.rowid ` + where + ` LIMIT ?)`
	var total int
	if err := s.readDB.QueryRowContext(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		if ctx.Err() != nil {
			return response, &Error{Code: CodeCancelled, Message: "The search was cancelled."}
		}
		return response, storeError("count matches", err)
	}
	if total > MaxTotalCount {
		total = MaxTotalCount
		response.TotalCapped = true
	}

	query := `SELECT
			f.id, f.root_id, f.path, f.name, f.kind, f.ext,
			f.size_bytes, f.mtime_ns, f.text_bytes, f.truncated,
			snippet(docs, 1, ?, ?, '…', ` + fmt.Sprintf("%d", snippetTokenCount) + `),
			bm25(docs, 4.0, 1.0) AS rank
		FROM docs JOIN files f ON f.id = docs.rowid
		` + where + `
		ORDER BY rank ASC, f.mtime_ns DESC, f.path ASC
		LIMIT ? OFFSET ?`
	args := make([]any, 0, 2+1+len(filters.args)+2)
	args = append(args, SnippetHighlightStart, SnippetHighlightEnd)
	args = append(args, match)
	args = append(args, filters.args...)
	args = append(args, limit, offset)

	rows, err := s.readDB.QueryContext(ctx, query, args...)
	if err != nil {
		if ctx.Err() != nil {
			return response, &Error{Code: CodeCancelled, Message: "The search was cancelled."}
		}
		return response, storeError("run search", err)
	}
	defer rows.Close()

	hits := make([]models.SearchHit, 0, minInt(limit, 64))
	for rows.Next() {
		var hit models.SearchHit
		var mtimeNS int64
		var truncated int
		if err := rows.Scan(
			&hit.ID,
			&hit.RootID,
			&hit.Path,
			&hit.Name,
			&hit.Kind,
			&hit.Extension,
			&hit.SizeBytes,
			&mtimeNS,
			&hit.TextBytes,
			&truncated,
			&hit.Snippet,
			&hit.Rank,
		); err != nil {
			return response, storeError("scan match", err)
		}
		hit.Truncated = truncated != 0
		hit.ModifiedAt = mtimeNS / int64(time.Millisecond)
		hit.Snippet = trimSnippet(hit.Snippet, MaxSnippetRunes)
		hits = append(hits, hit)
	}
	if err := rows.Err(); err != nil {
		if ctx.Err() != nil {
			return response, &Error{Code: CodeCancelled, Message: "The search was cancelled."}
		}
		return response, storeError("iterate matches", err)
	}

	response.Success = true
	response.Hits = hits
	response.Total = total
	if len(hits) == 0 {
		response.Message = "No matches found."
	} else {
		response.Message = fmt.Sprintf("Showing %d of %d matches.", len(hits), total)
	}

	return response, nil
}

// trimSnippet bounds the snippet runes, replaces line breaks with spaces and
// keeps highlight markers balanced. Extracted text cannot contain marker
// characters because sanitizeText strips control characters.
func trimSnippet(snippet string, maxRunes int) string {
	if snippet == "" {
		return ""
	}
	runes := []rune(snippet)
	var builder strings.Builder
	highlighted := false
	written := 0
	truncated := false
	for _, r := range runes {
		switch r {
		case '\x01':
			if !highlighted {
				builder.WriteRune(r)
				highlighted = true
			}
			continue
		case '\x02':
			if highlighted {
				builder.WriteRune(r)
				highlighted = false
			}
			continue
		case '\n', '\r', '\t':
			r = ' '
		}
		if written >= maxRunes {
			truncated = true
			break
		}
		builder.WriteRune(r)
		written++
	}
	if highlighted {
		builder.WriteString(SnippetHighlightEnd)
	}
	if truncated && utf8.RuneCountInString(snippet) > maxRunes {
		builder.WriteString("…")
	}

	return builder.String()
}
