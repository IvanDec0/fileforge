package toolchain

import "fileforge-desktop/internal/models"

func (s *Service) currentPercent() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.state.percent
}

func (s *Service) progress(phase string, percent int, message string, indeterminate bool) {
	if percent < 0 {
		percent = 0
	}
	if percent > readyPercent {
		percent = readyPercent
	}

	s.mu.Lock()
	if !s.state.installing {
		s.mu.Unlock()

		return
	}
	s.state.phase = phase
	s.state.percent = percent
	s.state.detail = message
	s.mu.Unlock()

	s.emitEvent(models.ToolchainInstallEvent{
		Phase:         phase,
		Percent:       percent,
		Indeterminate: indeterminate,
		Message:       message,
	})
}

// progressRange maps byte progress into a percent range, emitting only when the
// percent changes. An unknown total stays at the range start and percents are
// marked indeterminate.
func (s *Service) progressRange(phase, message string, startPercent, endPercent int) func(downloaded, total int64) {
	lastPercent := -1

	return func(downloaded, total int64) {
		if total <= 0 {
			if lastPercent != startPercent {
				lastPercent = startPercent
				s.progress(phase, startPercent, message, true)
			}

			return
		}

		percent := startPercent
		if downloaded > 0 {
			percent = startPercent + int(float64(downloaded)/float64(total)*float64(endPercent-startPercent))
		}
		if percent < startPercent {
			percent = startPercent
		}
		if percent > endPercent {
			percent = endPercent
		}
		if percent <= lastPercent {
			// A retried download restarts its byte count; keep the UI
			// monotonic instead of rewinding the progress bar.
			return
		}

		lastPercent = percent
		s.progress(phase, percent, message, false)
	}
}

func (s *Service) failureStatus(message string) models.ToolchainStatus {
	status := s.statusSnapshot(false)
	status.Success = false
	status.Message = message
	status.Error = message

	return status
}

func (s *Service) emitEvent(event models.ToolchainInstallEvent) {
	if s == nil || s.emit == nil {
		return
	}

	defer func() {
		// A broken event bridge must never abort an install.
		_ = recover()
	}()

	s.emit(event)
}
