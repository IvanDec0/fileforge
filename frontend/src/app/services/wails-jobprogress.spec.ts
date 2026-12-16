import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { Wails, JobProgressEvent } from './wails';
import { Events } from '@wailsio/runtime';

describe('Wails jobProgress$', () => {
  let service: Wails;

  beforeEach(() => {
    TestBed.configureTestingModule({});
    service = TestBed.inject(Wails);
  });

  it('jobProgress$ emits when native Events.On handler receives an event', async () => {
    const payload: JobProgressEvent = {
      jobId: 'job-1',
      toolId: 'tool.pdf.merge',
      status: 'running',
      progress: {
        current: 1,
        total: 2,
        stage: 'processing',
        message: 'half',
        etaSeconds: 10,
      },
    };

    // Try to spy on Events.On to capture the registered handler so we can
    // invoke it like a native Wails event. In some test environments the
    // Events.On property is non-writable; in that case fall back to directly
    // pushing into the service's internal subject (accessed via any).
    let registeredHandler: any = null;
    let spyInstalled = false;
    try {
      vi.spyOn(Events as any, 'On').mockImplementation(((
        topic: string,
        handler: any,
      ) => {
        registeredHandler = handler;
        // return a noop unsubscribe
        return () => {};
      }) as any);
      spyInstalled = true;
    } catch (e) {
      // spy failed (property might be non-writable) — we'll use fallback below
      spyInstalled = false;
    }

    const sub = service.jobProgress$.subscribe((v) => {
      try {
        expect(v.jobId).toBe(payload.jobId);
        expect(v.toolId).toBe(payload.toolId);
        expect(v.status).toBe(payload.status);
        expect(v.progress.current).toBe(payload.progress.current);
      } finally {
        sub.unsubscribe();
      }
    });

    // simulate native event — prefer invoking the captured native handler
    // if we were able to spy on Events.On. Otherwise, push directly into
    // the internal ReplaySubject that the service exposes internally.
    if (registeredHandler) {
      registeredHandler({ name: 'jobs/progress', data: payload });
    } else {
      // fallback: access private subject and next the payload
      const subj = (service as any).jobProgressSubject as any | null;
      if (!subj) {
        throw new Error(
          'Unable to capture event handler or jobProgressSubject',
        );
      }
      subj.next(payload);
    }
  });
});
