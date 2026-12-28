package models

// MetadataIssue is a typed per-file metadata inspection or scrub problem.
type MetadataIssue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// MetadataItem is one bounded key/value finding inside a metadata category.
type MetadataItem struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// MetadataCategory groups metadata findings under a stable category ID.
// Count is the total number of findings, even when Items is capped. Risk marks
// privacy-sensitive categories. Retained marks categories the scrubber keeps
// on purpose (for example PDF page labels and output intents).
type MetadataCategory struct {
	ID       string         `json:"id"`
	Count    int            `json:"count"`
	Items    []MetadataItem `json:"items"`
	Risk     bool           `json:"risk,omitempty"`
	Retained bool           `json:"retained,omitempty"`
}

// MetadataInspectResult is the normalized inspection report for one file.
type MetadataInspectResult struct {
	Path           string             `json:"path"`
	Name           string             `json:"name"`
	Format         string             `json:"format"`
	Supported      bool               `json:"supported"`
	ScrubSupported bool               `json:"scrubSupported"`
	Clean          bool               `json:"clean"`
	Categories     []MetadataCategory `json:"categories"`
	Warnings       []string           `json:"warnings"`
	Error          *MetadataIssue     `json:"error,omitempty"`
}

// MetadataInspectResponse is the Wails response for inspecting a path batch.
type MetadataInspectResponse struct {
	Success bool                    `json:"success"`
	Message string                  `json:"message"`
	Results []MetadataInspectResult `json:"results"`
}
