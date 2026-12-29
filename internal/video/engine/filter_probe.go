package engine

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"fileforge-desktop/internal/platform/execx"
)

// FilterLister returns the video filter names an ffmpeg build exposes.
type FilterLister interface {
	List(ctx context.Context) (map[string]struct{}, error)
}

// FilterListerFunc adapts a function to FilterLister for tests.
type FilterListerFunc func(context.Context) (map[string]struct{}, error)

func (f FilterListerFunc) List(ctx context.Context) (map[string]struct{}, error) {
	return f(ctx)
}

// ExecFilterLister asks ffmpeg for its filter list. It is the only place the
// video domain runs `ffmpeg -filters`.
type ExecFilterLister struct{}

// List runs `ffmpeg -hide_banner -filters` and parses the available filter names.
func (ExecFilterLister) List(ctx context.Context) (map[string]struct{}, error) {
	var stdout strings.Builder
	result, err := execx.Run(ctx, execx.Command{
		Path: "ffmpeg",
		Args: []string{"-hide_banner", "-filters"},
		Stdout: func(line string) {
			stdout.WriteString(line)
			stdout.WriteByte('\n')
		},
		StderrTailLines: 40,
		StderrTailBytes: 8 * 1024,
	})
	if err != nil {
		cause := err
		var execErr *execx.Error
		if errors.As(err, &execErr) && execErr.Err != nil {
			cause = execErr.Err
		}

		return nil, &VideoError{
			Code:    ErrorCodeRuntimeUnavailable,
			Message: fmt.Sprintf("ffmpeg filter list could not be read (%s)", strings.TrimSpace(result.Stderr)),
			Cause:   cause,
		}
	}

	return ParseVideoFilterList(stdout.String()), nil
}

// ParseVideoFilterList extracts filter names from `ffmpeg -filters` output. A
// filter line has a capability flag column, the filter name and an input/output
// signature such as "V->V"; header and legend lines do not.
func ParseVideoFilterList(output string) map[string]struct{} {
	filters := make(map[string]struct{})
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		if !strings.Contains(fields[2], "->") {
			continue
		}
		name := strings.TrimSpace(fields[1])
		if name == "" {
			continue
		}
		filters[name] = struct{}{}
	}

	return filters
}

// FilterProbe caches the ffmpeg filter list for the process lifetime. A
// successful probe is reused; a failed probe is retried on the next call so a
// transient startup failure does not poison the app until restart.
type FilterProbe struct {
	mu      sync.Mutex
	loaded  bool
	filters map[string]struct{}
	lister  FilterLister
}

// NewFilterProbe builds a probe. A nil lister uses the real ffmpeg binary.
func NewFilterProbe(lister FilterLister) *FilterProbe {
	return &FilterProbe{lister: lister}
}

var (
	defaultVideoFilterProbeOnce sync.Once
	defaultVideoFilterProbe     *FilterProbe
)

// DefaultVideoFilterProbe returns the process-wide probe so `ffmpeg -filters`
// runs once even when several video tools ask for the filter list.
func DefaultVideoFilterProbe() *FilterProbe {
	defaultVideoFilterProbeOnce.Do(func() {
		defaultVideoFilterProbe = NewFilterProbe(ExecFilterLister{})
	})

	return defaultVideoFilterProbe
}

func resolveVideoFilterProbe(probe *FilterProbe) *FilterProbe {
	if probe != nil {
		return probe
	}

	return DefaultVideoFilterProbe()
}

// Has reports whether one filter is available in the cached list.
func (p *FilterProbe) Has(ctx context.Context, filter string) (bool, error) {
	filters, err := p.load(ctx)
	if err != nil {
		return false, err
	}
	_, ok := filters[strings.TrimSpace(filter)]

	return ok, nil
}

// Missing returns the requested filters that are absent, preserving order.
func (p *FilterProbe) Missing(ctx context.Context, filters []string) ([]string, error) {
	available, err := p.load(ctx)
	if err != nil {
		return nil, err
	}

	missing := make([]string, 0)
	for _, filter := range filters {
		if _, ok := available[strings.TrimSpace(filter)]; !ok {
			missing = append(missing, filter)
		}
	}

	return missing, nil
}

func (p *FilterProbe) load(ctx context.Context) (map[string]struct{}, error) {
	if p == nil {
		return nil, &VideoError{Code: ErrorCodeRuntimeUnavailable, Message: "filter probe is not configured"}
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.loaded {
		return p.filters, nil
	}

	lister := p.lister
	if lister == nil {
		lister = ExecFilterLister{}
	}
	filters, err := lister.List(ctx)
	if err != nil {
		return nil, err
	}

	p.filters = filters
	p.loaded = true

	return filters, nil
}

// EnsureEnhanceFilters checks every required filter and returns a typed
// unavailable error naming the missing filters.
func EnsureEnhanceFilters(ctx context.Context, probe *FilterProbe, filters []string) *VideoError {
	if len(filters) == 0 {
		return nil
	}

	missing, err := resolveVideoFilterProbe(probe).Missing(ctx, filters)
	if err != nil {
		var videoErr *VideoError
		if errors.As(err, &videoErr) && videoErr != nil {
			return &VideoError{Code: videoErr.Code, Message: videoErr.Message, Cause: err}
		}

		return &VideoError{Code: ErrorCodeRuntimeUnavailable, Message: "ffmpeg filter availability could not be checked: " + err.Error(), Cause: err}
	}
	if len(missing) > 0 {
		return &VideoError{
			Code:    ErrorCodeVideoEnhanceFilterUnavailable,
			Message: fmt.Sprintf("this ffmpeg build is missing video filters: %s", strings.Join(missing, ", ")),
		}
	}

	return nil
}
