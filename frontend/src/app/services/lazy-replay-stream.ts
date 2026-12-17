import { Observable, ReplaySubject, Subscription } from 'rxjs';

export interface LazyReplayStreamConfig<T> {
  /**
   * Registers the underlying listener and returns its native unsubscribe.
   * Invoked lazily when the first consumer acquires the stream.
   */
  register: (emit: (value: T) => void) => () => void;
  /** Number of values replayed to late subscribers (defaults to 1). */
  bufferSize?: number;
}

/**
 * Replay stream whose native listener only lives while at least one consumer
 * holds an acquisition. Releasing the last consumer tears down the listener and
 * completes the shared subject; the next acquisition creates a fresh pair.
 */
export class LazyReplayStream<T> {
  private subject: ReplaySubject<T> | null = null;
  private unsubscribe: (() => void) | null = null;
  private refCount = 0;

  readonly observable: Observable<T>;

  constructor(private readonly config: LazyReplayStreamConfig<T>) {
    this.observable = new Observable<T>((subscriber) => {
      const release = this.acquire();
      const subscription = this.subject!.subscribe({
        next: (value) => subscriber.next(value),
        error: (error) => subscriber.error(error),
        complete: () => subscriber.complete(),
      });

      return () => {
        try {
          subscription.unsubscribe();
        } catch {
          // ignore
        }
        release();
      };
    });
  }

  /** Emits into the active shared subject, if any. */
  next(value: T): void {
    this.subject?.next(value);
  }

  /**
   * Acquires the stream, lazily creating the subject and registering the
   * native listener on the first acquisition. Returns a release function;
   * releasing the last consumer unsubscribes, completes and clears state.
   */
  acquire(): () => void {
    if (!this.subject) {
      const subject = new ReplaySubject<T>(this.config.bufferSize ?? 1);
      this.subject = subject;
      this.unsubscribe = this.config.register((value) => {
        if (this.subject === subject) {
          subject.next(value);
        }
      });
    }

    this.refCount += 1;

    return () => {
      this.refCount -= 1;
      if (this.refCount <= 0) {
        try {
          this.unsubscribe?.();
        } catch {
          // ignore
        }
        this.unsubscribe = null;
        try {
          this.subject?.complete();
        } catch {
          // ignore
        }
        this.subject = null;
        this.refCount = 0;
      }
    };
  }

  /**
   * Subscribes a next-only callback to the active subject. The caller must
   * already hold an acquisition (see `acquire()`).
   */
  subscribeToSubject(callback: (value: T) => void): () => void {
    const subscription: Subscription = this.subject!.subscribe(callback);

    return () => {
      try {
        subscription.unsubscribe();
      } catch {
        // ignore
      }
    };
  }
}
