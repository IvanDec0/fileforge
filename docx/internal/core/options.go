package core

// WithPageSize sets the default page dimensions.
func WithPageSize(size PageSize) Option {
	return func(c *Config) { c.PageSize = size }
}

// WithOrientation sets the default orientation.
func WithOrientation(orientation Orientation) Option {
	return func(c *Config) { c.Orientation = orientation }
}

// WithMargins sets the default section margins.
func WithMargins(margins Margins) Option {
	return func(c *Config) { c.Margins = margins }
}

// WithMetadata sets initial document metadata.
func WithMetadata(meta Metadata) Option {
	return func(c *Config) { c.Metadata = meta }
}

// WithLanguage sets the document language.
func WithLanguage(language string) Option {
	return func(c *Config) { c.Language = language }
}

// WithDeterministicOutput controls deterministic ZIP timestamps.
func WithDeterministicOutput(enabled bool) Option {
	return func(c *Config) { c.Save.Deterministic = enabled }
}

// WithOpenOptions configures resource limits for opening packages.
func WithOpenOptions(opts OpenOptions) Option {
	return func(c *Config) { c.Open = opts }
}
