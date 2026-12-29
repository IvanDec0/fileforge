package subtitles

// Parse dispatches to the parser for format. Unknown formats return a typed
// invalid-format error rather than panicking.
func Parse(data []byte, format Format, opts ParseOptions) (*Document, []Warning, error) {
	switch format {
	case SRTFormat:
		return ParseSRT(data, opts)
	case VTTFormat:
		return ParseVTT(data, opts)
	case ASSFormat:
		return ParseASS(data, opts)
	default:
		return nil, nil, newError(ErrorCodeInvalidFormat, "unsupported subtitle format", 0, nil)
	}
}
