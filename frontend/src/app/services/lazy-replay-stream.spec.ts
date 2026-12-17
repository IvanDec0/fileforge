import { describe, expect, it, vi } from 'vitest';

import { LazyReplayStream } from './lazy-replay-stream';

describe('LazyReplayStream', () => {
  it('registers lazily and replays the last value while active', () => {
    let emit: ((value: number) => void) | null = null;
    const unsubscribe = vi.fn();
    const register = vi.fn((callback: (value: number) => void) => {
      emit = callback;
      return () => {
        unsubscribe();
      };
    });
    const stream = new LazyReplayStream<number>({ register });

    expect(register).not.toHaveBeenCalled();

    const first: number[] = [];
    const second: number[] = [];
    const firstSub = stream.observable.subscribe((value) => first.push(value));
    expect(register).toHaveBeenCalledTimes(1);

    emit!(1);
    emit!(2);
    expect(first).toEqual([1, 2]);

    const secondSub = stream.observable.subscribe((value) =>
      second.push(value),
    );
    expect(register).toHaveBeenCalledTimes(1);
    expect(second).toEqual([2]);

    firstSub.unsubscribe();
    expect(unsubscribe).not.toHaveBeenCalled();

    emit!(3);
    expect(second).toEqual([2, 3]);

    secondSub.unsubscribe();
    expect(unsubscribe).toHaveBeenCalledTimes(1);

    // Releasing the last consumer tears down the listener; a new subscription
    // registers a fresh listener and subject with no replay of the old value.
    let nextEmit: ((value: number) => void) | null = null;
    register.mockImplementationOnce((callback: (value: number) => void) => {
      nextEmit = callback;
      return () => {};
    });

    const third: number[] = [];
    const thirdSub = stream.observable.subscribe((value) => third.push(value));
    expect(register).toHaveBeenCalledTimes(2);
    expect(third).toEqual([]);

    // A stale handler from the old registration cannot feed the new subject.
    emit!(99);
    expect(third).toEqual([]);

    nextEmit!(4);
    expect(third).toEqual([4]);
    thirdSub.unsubscribe();
  });

  it('refcounts acquisitions and swallows native unsubscribe errors', () => {
    const unsubscribe = vi.fn(() => {
      throw new Error('cleanup failed');
    });
    const register = vi.fn(() => unsubscribe);
    const stream = new LazyReplayStream<number>({ register });

    stream.next(1);

    const releaseFirst = stream.acquire();
    const releaseSecond = stream.acquire();
    expect(register).toHaveBeenCalledTimes(1);

    releaseFirst();
    expect(unsubscribe).not.toHaveBeenCalled();

    releaseSecond();
    expect(unsubscribe).toHaveBeenCalledTimes(1);

    // next() is a no-op while inactive.
    stream.next(2);

    const releaseThird = stream.acquire();
    expect(register).toHaveBeenCalledTimes(2);
    releaseThird();
    expect(unsubscribe).toHaveBeenCalledTimes(2);
  });

  it('forwards next-only callbacks through subscribeToSubject', () => {
    let emit: ((value: string) => void) | null = null;
    const register = vi.fn((callback: (value: string) => void) => {
      emit = callback;
      return () => {};
    });
    const stream = new LazyReplayStream<string>({ register });

    const values: string[] = [];
    const release = stream.acquire();
    const unsubscribe = stream.subscribeToSubject((value) =>
      values.push(value),
    );

    emit!('progress');
    expect(values).toEqual(['progress']);

    unsubscribe();
    emit!('ignored');
    expect(values).toEqual(['progress']);
    release();
  });
});
