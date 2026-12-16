package preview

import "testing"

func TestPreviewWorkerCountTracksCPUsWithBounds(t *testing.T) {
	tests := []struct {
		cpus int
		want int
	}{
		{cpus: 1, want: 2},
		{cpus: 2, want: 2},
		{cpus: 4, want: 2},
		{cpus: 6, want: 3},
		{cpus: 8, want: 4},
		{cpus: 32, want: 4},
	}
	for _, test := range tests {
		if got := previewWorkerCount(test.cpus); got != test.want {
			t.Fatalf("previewWorkerCount(%d) = %d, want %d", test.cpus, got, test.want)
		}
	}
}

func TestApplyPreviewDefaultsUsesWorkerBudget(t *testing.T) {
	cfg := applyPreviewDefaults(Config{Workers: 3})
	if cfg.Workers != 3 {
		t.Fatalf("explicit workers = %d, want 3", cfg.Workers)
	}
	defaults := applyPreviewDefaults(Config{})
	if defaults.Workers < defaultPreviewMinWorkers || defaults.Workers > defaultPreviewMaxWorkers {
		t.Fatalf("default workers = %d, want [%d,%d]", defaults.Workers, defaultPreviewMinWorkers, defaultPreviewMaxWorkers)
	}
}
