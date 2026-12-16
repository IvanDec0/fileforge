import type { ComponentFixture } from '@angular/core/testing';

import { flushMicrotasks } from './flush';

/**
 * Forces a fixture to pick up direct property mutations made by legacy specs.
 *
 * In zoneless TestBed, `fixture.detectChanges()` only refreshes dirty views.
 * Assigning a plain field does not schedule a check, so mark the fixture host
 * dirty first; this keeps the original "force this fixture" contract while
 * leaving the fixture API itself untouched.
 */
export function detectChanges<T>(
  fixture: ComponentFixture<T>,
  checkNoChanges = true,
): void {
  fixture.changeDetectorRef.markForCheck();
  fixture.detectChanges(checkNoChanges);
}

/**
 * Waits for Angular to settle and drains promise chains started by mocked
 * services. Zone-based `fixture.whenStable()` also waited for pending
 * microtasks; zoneless TestBed only tracks Angular's own pending tasks.
 */
export async function whenStable<T>(
  fixture: ComponentFixture<T>,
): Promise<void> {
  await fixture.whenStable();
  await flushMicrotasks();
}
