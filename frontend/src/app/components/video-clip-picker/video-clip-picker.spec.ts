import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  type MockedObject,
  vi,
} from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { VideoClipPicker, type ClipSelection } from './video-clip-picker';
import { I18nService } from '../../services/i18n.service';
import { MediaSourceResponse, Wails } from '../../services/wails';
import { detectChanges, whenStable } from '../../../testing/fixture';
import { flushMicrotasks } from '../../../testing/flush';

describe('VideoClipPicker', () => {
  let fixture: ComponentFixture<VideoClipPicker>;
  let component: VideoClipPicker;
  let wailsSpy: MockedObject<Wails>;

  function deferred<T>(): {
    promise: Promise<T>;
    resolve: (value: T) => void;
  } {
    let resolve!: (value: T) => void;
    const promise = new Promise<T>((res) => {
      resolve = res;
    });
    return { promise, resolve };
  }

  function mediaResponse(
    overrides: Partial<MediaSourceResponse> = {},
  ): MediaSourceResponse {
    return {
      success: true,
      url: '/media/token',
      message: 'ok',
      ...overrides,
    };
  }

  async function setPath(path: string): Promise<void> {
    fixture.componentRef.setInput('path', path);
    detectChanges(fixture);
    await whenStable(fixture);
  }

  function timelineRect(width = 300, left = 0): DOMRect {
    return {
      left,
      top: 0,
      width,
      height: 20,
      right: left + width,
      bottom: 20,
      x: left,
      y: 0,
      toJSON: () => ({}),
    } as DOMRect;
  }

  function timeline(): HTMLElement {
    return fixture.nativeElement.querySelector('.timeline') as HTMLElement;
  }

  function selections(): ClipSelection[] {
    const emitted: ClipSelection[] = [];
    component.selectionChange.subscribe((selection) =>
      emitted.push(selection),
    );
    return emitted;
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    wailsSpy = {
      registerMediaPath: vi.fn().mockName('Wails.registerMediaPath'),
    } as unknown as MockedObject<Wails>;
    wailsSpy.registerMediaPath.mockResolvedValue(mediaResponse());

    await TestBed.configureTestingModule({
      imports: [VideoClipPicker],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(VideoClipPicker);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
  });

  it('formats clock values and rejects invalid seconds', () => {
    expect(component.formatClock(null)).toBe('0:00');
    expect(component.formatClock(Number.NaN)).toBe('0:00');
    expect(component.formatClock(-1)).toBe('0:00');
    expect(component.formatClock(0)).toBe('0:00');
    expect(component.formatClock(59.9)).toBe('0:59');
    expect(component.formatClock(61.2)).toBe('1:01');
    expect(component.formatClock(3600)).toBe('1:00:00');
    expect(component.formatClock(3661.9)).toBe('1:01:01');
  });

  it('derives selection percentages and clamps the effective end', () => {
    component.mediaDuration.set(100);
    component.currentTime.set(50);
    component.start = 25;
    component.end = 75;

    expect(component.duration()).toBe(100);
    expect(component.effectiveEnd()).toBe(75);
    expect(component.selectionStartPercent()).toBe(25);
    expect(component.selectionEndPercent()).toBe(75);
    expect(component.selectionWidthPercent()).toBe(50);
    expect(component.playheadPercent()).toBe(50);

    component.end = null;
    expect(component.effectiveEnd()).toBe(100);
    expect(component.selectionEndPercent()).toBe(100);
    expect(component.selectionWidthPercent()).toBe(75);

    component.end = Number.NaN;
    expect(component.effectiveEnd()).toBe(100);

    component.end = 150;
    expect(component.effectiveEnd()).toBe(100);

    component.end = -10;
    expect(component.effectiveEnd()).toBe(0);
    expect(component.selectionEndPercent()).toBe(0);
    expect(component.selectionWidthPercent()).toBe(0);

    component.mediaDuration.set(null);
    component.end = 200;
    expect(component.duration()).toBe(0);
    expect(component.effectiveEnd()).toBe(200);
    expect(component.selectionStartPercent()).toBe(0);
    expect(component.selectionEndPercent()).toBe(0);
    expect(component.playheadPercent()).toBe(0);
  });

  it('loads a trimmed media path and skips blank paths', async () => {
    expect(wailsSpy.registerMediaPath).not.toHaveBeenCalled();

    await setPath('  /tmp/clip.mp4  ');
    expect(wailsSpy.registerMediaPath).toHaveBeenCalledWith('/tmp/clip.mp4');
    expect(component.mediaUrl()).toBe('/media/token');
    expect(component.videoError()).toBe('');

    fixture.componentRef.setInput('end', 12);
    detectChanges(fixture);
    await whenStable(fixture);
    expect(wailsSpy.registerMediaPath).toHaveBeenCalledTimes(1);

    await setPath('   ');
    expect(component.mediaUrl()).toBeNull();
    expect(wailsSpy.registerMediaPath).toHaveBeenCalledTimes(1);
  });

  it('ignores a stale media response when the path changes mid-request', async () => {
    const first = deferred<MediaSourceResponse>();
    const second = deferred<MediaSourceResponse>();
    wailsSpy.registerMediaPath
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(second.promise);

    const errors: string[] = [];
    component.errorChange.subscribe((message) => errors.push(message));

    fixture.componentRef.setInput('path', '/tmp/a.mp4');
    detectChanges(fixture);
    fixture.componentRef.setInput('path', '/tmp/b.mp4');
    detectChanges(fixture);
    expect(wailsSpy.registerMediaPath.mock.calls).toEqual([
      ['/tmp/a.mp4'],
      ['/tmp/b.mp4'],
    ]);

    second.resolve(mediaResponse({ url: '/media/b' }));
    await flushMicrotasks();
    expect(component.mediaUrl()).toBe('/media/b');

    first.resolve(mediaResponse({ url: '/media/a' }));
    await flushMicrotasks();
    expect(component.mediaUrl()).toBe('/media/b');
    expect(component.videoError()).toBe('');
    expect(errors).toEqual([]);
  });

  it('ignores a pending media response after the component is destroyed', async () => {
    const pending = deferred<MediaSourceResponse>();
    wailsSpy.registerMediaPath.mockReturnValueOnce(pending.promise);
    const errors: string[] = [];
    component.errorChange.subscribe((message) => errors.push(message));

    fixture.componentRef.setInput('path', '/tmp/a.mp4');
    detectChanges(fixture);
    component.ngOnDestroy();
    pending.resolve(mediaResponse({ url: '/media/a' }));
    await flushMicrotasks();

    expect(component.mediaUrl()).toBeNull();
    expect(component.videoError()).toBe('');
    expect(errors).toEqual([]);
  });

  it('reports preview failures for failed responses, rejections and empty URLs', async () => {
    const errors: string[] = [];
    component.errorChange.subscribe((message) => errors.push(message));

    wailsSpy.registerMediaPath.mockResolvedValueOnce(
      mediaResponse({ success: false, url: '', message: 'nope' }),
    );
    await setPath('/tmp/a.mp4');
    expect(component.mediaUrl()).toBeNull();
    expect(component.videoError()).toBe('This video cannot be previewed.');
    expect(errors).toEqual(['This video cannot be previewed.']);

    wailsSpy.registerMediaPath.mockRejectedValueOnce(new Error('boom'));
    await setPath('/tmp/b.mp4');
    expect(errors).toHaveLength(2);

    wailsSpy.registerMediaPath.mockResolvedValueOnce(
      mediaResponse({ success: true, url: '', message: 'ok' }),
    );
    await setPath('/tmp/c.mp4');
    expect(errors).toHaveLength(3);

    detectChanges(fixture);
    expect(
      fixture.nativeElement.querySelector('.video-fallback').textContent,
    ).toContain('This video cannot be previewed.');
  });

  it('uses the primary URL without a fallback and errors only once', async () => {
    await setPath('/tmp/clip.mp4');
    expect(component.mediaUrl()).toBe('/media/token');

    const errors: string[] = [];
    component.errorChange.subscribe((message) => errors.push(message));

    component.onVideoError();
    expect(component.mediaUrl()).toBeNull();
    expect(component.videoReady()).toBe(false);
    expect(component.isPlaying()).toBe(false);
    expect(component.videoError()).toBe('This video cannot be previewed.');
    expect(errors).toEqual(['This video cannot be previewed.']);

    component.onVideoError();
    expect(errors).toHaveLength(1);
  });

  it('prefers the loopback fallback and retries the secondary URL once', async () => {
    wailsSpy.registerMediaPath.mockResolvedValue(
      mediaResponse({
        url: '/media/token',
        fallbackUrl: 'http://127.0.0.1:4567/media/token',
      }),
    );
    const loadSpy = vi
      .spyOn(HTMLMediaElement.prototype, 'load')
      .mockImplementation(() => undefined);
    const errors: string[] = [];
    component.errorChange.subscribe((message) => errors.push(message));

    await setPath('/tmp/clip.mp4');
    expect(component.mediaUrl()).toBe('http://127.0.0.1:4567/media/token');
    expect(component.videoError()).toBe('');

    component.onVideoError();
    expect(component.mediaUrl()).toBe('/media/token');
    expect(component.videoError()).toBe('');
    expect(component.videoReady()).toBe(false);
    await whenStable(fixture);
    expect(loadSpy).toHaveBeenCalledTimes(1);
    expect(errors).toEqual([]);

    component.onVideoError();
    await whenStable(fixture);
    expect(component.mediaUrl()).toBeNull();
    expect(component.videoError()).toBe('This video cannot be previewed.');
    expect(errors).toEqual(['This video cannot be previewed.']);
    expect(loadSpy).toHaveBeenCalledTimes(1);
  });

  it('keeps an absolute HTTP primary and fails over to its fallback', async () => {
    wailsSpy.registerMediaPath.mockResolvedValue(
      mediaResponse({
        url: 'http://127.0.0.1:4567/media/token',
        fallbackUrl: 'http://127.0.0.1:9999/media/token',
      }),
    );

    await setPath('/tmp/clip.mp4');
    expect(component.mediaUrl()).toBe('http://127.0.0.1:4567/media/token');

    component.onVideoError();
    await whenStable(fixture);
    expect(component.mediaUrl()).toBe('http://127.0.0.1:9999/media/token');
    expect(component.videoError()).toBe('');

    component.onVideoError();
    expect(component.mediaUrl()).toBeNull();
    expect(component.videoError()).toBe('This video cannot be previewed.');
  });

  it('uses valid metadata for duration and ignores invalid values', () => {
    const durations: number[] = [];
    component.durationChange.subscribe((value) => durations.push(value));

    component.onVideoMetadata({ target: null } as unknown as Event);
    component.onVideoMetadata({
      target: { duration: Number.NaN },
    } as unknown as Event);
    component.onVideoMetadata({ target: { duration: 0 } } as unknown as Event);
    component.onVideoMetadata({ target: { duration: -5 } } as unknown as Event);
    expect(component.videoReady()).toBe(false);
    expect(component.mediaDuration()).toBeNull();
    expect(durations).toEqual([]);

    component.onVideoMetadata({
      target: { duration: 12.5 },
    } as unknown as Event);
    expect(component.mediaDuration()).toBe(12.5);
    expect(component.duration()).toBe(12.5);
    expect(component.videoReady()).toBe(true);
    expect(durations).toEqual([12.5]);
  });

  it('tracks current time and playback state events', () => {
    component.onTimeUpdate({ target: null } as unknown as Event);
    expect(component.currentTime()).toBe(0);

    component.onTimeUpdate({
      target: { currentTime: Number.NaN },
    } as unknown as Event);
    expect(component.currentTime()).toBe(0);

    component.onTimeUpdate({
      target: { currentTime: -3 },
    } as unknown as Event);
    expect(component.currentTime()).toBe(0);

    component.onTimeUpdate({
      target: { currentTime: 4.5 },
    } as unknown as Event);
    expect(component.currentTime()).toBe(4.5);

    component.onVideoPlay();
    expect(component.isPlaying()).toBe(true);
    component.onVideoPause();
    expect(component.isPlaying()).toBe(false);
    component.onVideoPlay();
    component.onVideoEnded();
    expect(component.isPlaying()).toBe(false);
  });

  it('plays the selection and pauses at its end boundary', () => {
    const playSpy = vi
      .spyOn(HTMLMediaElement.prototype, 'play')
      .mockResolvedValue(undefined);
    component.mediaDuration.set(30);
    component.start = 5;
    component.end = 10;

    component.playSelection();
    expect(component.currentTime()).toBe(5);
    expect(playSpy).toHaveBeenCalledTimes(1);

    const pause = vi.fn();
    component.onTimeUpdate({
      target: { currentTime: 10, pause },
    } as unknown as Event);
    expect(pause).toHaveBeenCalledTimes(1);
    expect(component.currentTime()).toBe(10);

    component.onTimeUpdate({
      target: { currentTime: 12, pause },
    } as unknown as Event);
    expect(component.currentTime()).toBe(12);
    expect(pause).toHaveBeenCalledTimes(1);
  });

  it('does not play a selection without a duration or a range', () => {
    const playSpy = vi
      .spyOn(HTMLMediaElement.prototype, 'play')
      .mockResolvedValue(undefined);

    component.playSelection();
    expect(playSpy).not.toHaveBeenCalled();

    component.mediaDuration.set(10);
    component.minRange = 0;
    component.start = 5;
    component.end = 5;
    component.playSelection();
    expect(playSpy).not.toHaveBeenCalled();
    expect(component.currentTime()).toBe(0);
  });

  it('toggles play and respects missing media, errors and the paused state', async () => {
    const playSpy = vi
      .spyOn(HTMLMediaElement.prototype, 'play')
      .mockResolvedValue(undefined);
    const pauseSpy = vi
      .spyOn(HTMLMediaElement.prototype, 'pause')
      .mockImplementation(() => undefined);

    component.togglePlay();
    expect(playSpy).not.toHaveBeenCalled();

    component.mediaUrl.set('/media/token');
    component.videoError.set('unavailable');
    component.togglePlay();
    expect(playSpy).not.toHaveBeenCalled();

    component.videoError.set('');
    component.togglePlay();
    expect(playSpy).toHaveBeenCalledTimes(1);

    const video = fixture.nativeElement.querySelector(
      'video',
    ) as HTMLVideoElement;
    Object.defineProperty(video, 'paused', {
      configurable: true,
      get: () => false,
    });
    component.togglePlay();
    expect(pauseSpy).toHaveBeenCalledTimes(1);

    playSpy.mockRejectedValueOnce(new Error('blocked'));
    Object.defineProperty(video, 'paused', {
      configurable: true,
      get: () => true,
    });
    component.togglePlay();
    await flushMicrotasks();
    expect(component.isPlaying()).toBe(false);
  });

  it('sets start and end from the playhead with min-range clamping', () => {
    const emitted = selections();

    component.setStartHere();
    expect(emitted).toEqual([]);

    component.mediaDuration.set(30);
    component.start = 0;
    component.end = null;
    component.currentTime.set(5);
    component.setStartHere();
    expect(emitted.at(-1)).toEqual({ start: 5, end: 30 });

    component.currentTime.set(29.9);
    component.setStartHere();
    expect(emitted.at(-1)?.start).toBeCloseTo(29.5, 5);
    expect(emitted.at(-1)?.end).toBe(30);

    component.currentTime.set(-2);
    component.setStartHere();
    expect(emitted.at(-1)).toEqual({ start: 0, end: 30 });

    component.start = 5;
    component.currentTime.set(2);
    component.setEndHere();
    expect(emitted.at(-1)?.start).toBe(5);
    expect(emitted.at(-1)?.end).toBeCloseTo(5.5, 5);

    component.currentTime.set(25);
    component.setEndHere();
    expect(emitted.at(-1)).toEqual({ start: 5, end: 25 });

    component.currentTime.set(99);
    component.setEndHere();
    expect(emitted.at(-1)).toEqual({ start: 5, end: 30 });

    component.mediaDuration.set(0.2);
    component.start = 0;
    component.end = null;
    component.currentTime.set(0.1);
    component.setStartHere();
    expect(emitted.at(-1)).toEqual({ start: 0, end: 0.2 });
  });

  it('seeks on timeline pointerdown and ignores invalid geometry', () => {
    const trackSpy = vi
      .spyOn(timeline(), 'getBoundingClientRect')
      .mockReturnValue(timelineRect(200, 100));

    const noDuration = new PointerEvent('pointerdown', {
      clientX: 150,
      cancelable: true,
    });
    component.onTimelinePointerDown(noDuration);
    expect(component.currentTime()).toBe(0);

    component.mediaDuration.set(10);

    const middle = new PointerEvent('pointerdown', {
      clientX: 150,
      cancelable: true,
    });
    component.onTimelinePointerDown(middle);
    expect(middle.defaultPrevented).toBe(true);
    expect(component.currentTime()).toBe(2.5);

    component.onTimelinePointerDown(
      new PointerEvent('pointerdown', { clientX: -50, cancelable: true }),
    );
    expect(component.currentTime()).toBe(0);

    component.onTimelinePointerDown(
      new PointerEvent('pointerdown', { clientX: 500, cancelable: true }),
    );
    expect(component.currentTime()).toBe(10);

    trackSpy.mockReturnValue(timelineRect(0, 100));
    const zeroWidth = new PointerEvent('pointerdown', {
      clientX: 150,
      cancelable: true,
    });
    component.onTimelinePointerDown(zeroWidth);
    expect(zeroWidth.defaultPrevented).toBe(false);
    expect(component.currentTime()).toBe(10);
  });

  it('drags start and end handles and removes the window listeners', () => {
    const emitted = selections();
    vi.spyOn(timeline(), 'getBoundingClientRect').mockReturnValue(
      timelineRect(),
    );

    component.onHandlePointerDown(
      new PointerEvent('pointerdown', {
        clientX: 0,
        cancelable: true,
      }),
      'start',
    );
    window.dispatchEvent(new PointerEvent('pointermove', { clientX: 100 }));
    expect(emitted).toEqual([]);

    component.mediaDuration.set(30);
    component.start = 5;
    component.end = 20;

    component.onHandlePointerDown(
      new PointerEvent('pointerdown', {
        clientX: 10,
        cancelable: true,
      }),
      'start',
    );
    window.dispatchEvent(new PointerEvent('pointermove', { clientX: 100 }));
    expect(emitted.at(-1)).toEqual({ start: 10, end: 20 });

    window.dispatchEvent(new PointerEvent('pointermove', { clientX: 450 }));
    expect(emitted.at(-1)?.start).toBeCloseTo(19.5, 5);
    expect(emitted.at(-1)?.end).toBe(20);

    const timelineDown = new PointerEvent('pointerdown', {
      clientX: 30,
      cancelable: true,
    });
    component.onTimelinePointerDown(timelineDown);
    expect(timelineDown.defaultPrevented).toBe(false);
    expect(component.currentTime()).toBe(0);

    window.dispatchEvent(new PointerEvent('pointerup'));
    const countAfterStartDrag = emitted.length;
    window.dispatchEvent(new PointerEvent('pointermove', { clientX: 50 }));
    expect(emitted).toHaveLength(countAfterStartDrag);

    component.onHandlePointerDown(
      new PointerEvent('pointerdown', {
        clientX: 200,
        cancelable: true,
      }),
      'end',
    );
    window.dispatchEvent(new PointerEvent('pointermove', { clientX: 100 }));
    expect(emitted.at(-1)).toEqual({ start: 5, end: 10 });

    window.dispatchEvent(new PointerEvent('pointermove', { clientX: 0 }));
    expect(emitted.at(-1)?.start).toBe(5);
    expect(emitted.at(-1)?.end).toBeCloseTo(5.5, 5);

    window.dispatchEvent(new PointerEvent('pointercancel'));
    const countAfterEndDrag = emitted.length;
    window.dispatchEvent(new PointerEvent('pointermove', { clientX: 200 }));
    expect(emitted).toHaveLength(countAfterEndDrag);
  });

  it('adjusts handles with arrow keys, shift steps and clamping', () => {
    const emitted = selections();

    component.mediaDuration.set(30);
    component.start = 5;
    component.end = 20;

    const ignored = new KeyboardEvent('keydown', {
      key: 'Enter',
      cancelable: true,
    });
    component.onHandleKeydown(ignored, 'start');
    expect(ignored.defaultPrevented).toBe(false);
    expect(emitted).toEqual([]);

    const right = new KeyboardEvent('keydown', {
      key: 'ArrowRight',
      cancelable: true,
    });
    component.onHandleKeydown(right, 'start');
    expect(right.defaultPrevented).toBe(true);
    expect(emitted.at(-1)?.start).toBeCloseTo(5.1, 5);
    expect(emitted.at(-1)?.end).toBe(20);

    component.onHandleKeydown(
      new KeyboardEvent('keydown', { key: 'ArrowUp' }),
      'start',
    );
    expect(emitted.at(-1)?.start).toBeCloseTo(5.1, 5);

    component.onHandleKeydown(
      new KeyboardEvent('keydown', { key: 'ArrowLeft' }),
      'start',
    );
    expect(emitted.at(-1)?.start).toBeCloseTo(4.9, 5);

    component.onHandleKeydown(
      new KeyboardEvent('keydown', { key: 'ArrowDown' }),
      'start',
    );
    expect(emitted.at(-1)?.start).toBeCloseTo(4.9, 5);

    component.onHandleKeydown(
      new KeyboardEvent('keydown', { key: 'ArrowRight', shiftKey: true }),
      'start',
    );
    expect(emitted.at(-1)?.start).toBeCloseTo(6, 5);

    component.onHandleKeydown(
      new KeyboardEvent('keydown', { key: 'ArrowLeft' }),
      'end',
    );
    expect(emitted.at(-1)?.end).toBeCloseTo(19.9, 5);

    component.onHandleKeydown(
      new KeyboardEvent('keydown', { key: 'ArrowDown' }),
      'end',
    );
    expect(emitted.at(-1)?.end).toBeCloseTo(19.9, 5);

    component.onHandleKeydown(
      new KeyboardEvent('keydown', { key: 'ArrowRight' }),
      'end',
    );
    expect(emitted.at(-1)?.end).toBeCloseTo(20.1, 5);

    component.onHandleKeydown(
      new KeyboardEvent('keydown', { key: 'ArrowUp' }),
      'end',
    );
    expect(emitted.at(-1)?.end).toBeCloseTo(20.1, 5);

    component.onHandleKeydown(
      new KeyboardEvent('keydown', { key: 'ArrowLeft', shiftKey: true }),
      'end',
    );
    expect(emitted.at(-1)?.end).toBeCloseTo(19, 5);

    component.start = 19.8;
    component.end = 20;
    component.onHandleKeydown(
      new KeyboardEvent('keydown', { key: 'ArrowRight', shiftKey: true }),
      'start',
    );
    expect(emitted.at(-1)?.start).toBeCloseTo(19.5, 5);
    expect(emitted.at(-1)?.end).toBe(20);
  });

  it('renders the localized copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const group = fixture.nativeElement.querySelector(
      '[role="group"]',
    ) as HTMLElement;
    expect(group.getAttribute('aria-label')).toBe(
      'Selección del fragmento de video',
    );
    expect(fixture.nativeElement.textContent).toContain(
      'Arrastra los controles o usa las flechas.',
    );
  });
});
