import { afterEach, vi } from 'vitest';

// Keep spies and fake timers isolated between specs now that they share one
// browser origin.
afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});
