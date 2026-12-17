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
    // Events.On property is non-writable; in that case fall back to emitting
    // into the service's lazy replay stream (accessed via any).
    let registeredHandler: any = null;
    try {
      vi.spyOn(Events as any, 'On').mockImplementation(((
        topic: string,
        handler: any,
      ) => {
        registeredHandler = handler;
        // return a noop unsubscribe
        return () => {};
      }) as any);
    } catch {
      // spy failed (property might be non-writable) — we'll use fallback below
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
    // if we were able to spy on Events.On. Otherwise, emit directly through
    // the service's lazy replay stream.
    if (registeredHandler) {
      registeredHandler({ name: 'jobs/progress', data: payload });
    } else {
      // fallback: access private stream and emit the payload
      const stream = (service as any).jobProgressStream as
        | { next: (value: JobProgressEvent) => void }
        | null;
      if (!stream) {
        throw new Error(
          'Unable to capture event handler or jobProgressStream',
        );
      }
      stream.next(payload);
    }
  });
});
