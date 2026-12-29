package models

// RedactPreviewOptions carries the redaction targets used for a read-only
// preview. It mirrors the option keys of tool.pdf.redact.
type RedactPreviewOptions struct {
	Terms                         string `json:"terms"`
	UseRegex                      bool   `json:"useRegex"`
	Regions                       string `json:"regions"`
	Pages                         string `json:"pages"`
	StripHiddenLayers             bool   `json:"stripHiddenLayers"`
	RemoveUnsupportedImages       bool   `json:"removeUnsupportedImages"`
	RemoveUnsupportedInlineImages bool   `json:"removeUnsupportedInlineImages"`
}

// RedactPreviewIssue is a typed preview problem.
type RedactPreviewIssue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// RedactPreviewMatch is one bounded text-level match from pdfedit.FindMatches.
type RedactPreviewMatch struct {
	Page       int     `json:"page"`
	Target     int     `json:"target"`
	StartGlyph int     `json:"startGlyph"`
	EndGlyph   int     `json:"endGlyph"`
	Text       string  `json:"text"`
	X1         float64 `json:"x1"`
	Y1         float64 `json:"y1"`
	X2         float64 `json:"x2"`
	Y2         float64 `json:"y2"`
}

// RedactPreviewFile is the preview report for one PDF. Matches are bounded and
// MatchCount reports the real total.
type RedactPreviewFile struct {
	Path        string               `json:"path"`
	Name        string               `json:"name"`
	PageCount   int                  `json:"pageCount"`
	TargetCount int                  `json:"targetCount"`
	MatchCount  int                  `json:"matchCount"`
	Truncated   bool                 `json:"truncated"`
	Matches     []RedactPreviewMatch `json:"matches"`
	Pages       []int                `json:"pages"`
	Warnings    []string             `json:"warnings"`
	Error       *RedactPreviewIssue  `json:"error,omitempty"`
}

// RedactPreviewResponse is the Wails response for previewing redaction targets.
type RedactPreviewResponse struct {
	Success bool                `json:"success"`
	Message string              `json:"message"`
	Results []RedactPreviewFile `json:"results"`
	Error   *RedactPreviewIssue `json:"error,omitempty"`
}
