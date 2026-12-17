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
import { Subject } from 'rxjs';

import { VideoAudioSync } from './video-audio-sync';
import { I18nService } from '../../services/i18n.service';
import { toolOptionsStorageKey } from '../../services/preferences.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobProgressEvent,
  JobRequest,
  MediaPeaksResponse,
  MediaProbeResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

const VIDEO = '/tmp/in/clip.mp4';
const SOURCE = '/tmp/in/rec.wav';
const OTHER_SOURCE = '/tmp/in/room.mp3';

describe('VideoAudioSync', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<VideoAudioSync>;
  let component: VideoAudioSync;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function probe(path: string): MediaProbeResponse {
    if (path.endsWith('.mp4')) {
      return {
        success: true,
        message: 'ok',
        path,
        durationSeconds: 600,
        width: 1920,
        height: 1080,
        videoCodec: 'h264',
        audioCodec: 'aac',
        frameRate: 30,
        hasVideo: true,
        hasAudio: true,
      };
    }
    return {
      success: true,
      message: 'ok',
      path,
      durationSeconds: 120,
      width: 0,
      height: 0,
      videoCodec: '',
      audioCodec: 'pcm_s16le',
      frameRate: 0,
      hasVideo: false,
      hasAudio: true,
    };
  }

  function peaks(request: {
    startSeconds: number;
    spanSeconds: number;
  }): MediaPeaksResponse {
    return {
      success: true,
      message: 'ok',
      durationSeconds: 600,
      startSeconds: request.startSeconds,
      spanSeconds: request.spanSeconds,
      hasAudio: true,
      min: [-0.5, -0.25, 0, 0.1],
      max: [0.5, 0.25, 0.05, 0.1],
    };
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath: VIDEO,
          outputPath: '/tmp/in/clip_synced.mp4',
          outputKind: 'file',
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: {
        mode: request.options['mode'],
        originalAudio: request.options['originalAudio'],
        originalGainDb: request.options['originalGainDb'],
        sourceGainDb: request.options['sourceGainDb'],
        audioBitrateKbps: request.options['audioBitrateKbps'],
        normalize: request.options['normalize'],
        durationSeconds: 600,
        frameRate: 30,
        container: 'mp4',
      },
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: name.split('.').pop() ?? '',
      sizeBytes: 4096,
      durationSeconds: 600,
      kind: 'video',
      exists: true,
    };
  }

  function event(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function checked(value: boolean): Event {
    return { target: { checked: value } } as unknown as Event;
  }

  async function settle(): Promise<void> {
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(400);
    await vi.advanceTimersByTimeAsync(0);
  }

  async function selectVideoAndSource(): Promise<void> {
    component.onVideoPaths([VIDEO]);
    await settle();
    component.onAudioPaths([SOURCE]);
    await settle();
  }

  function lastRunRequest(): JobRequest {
    return vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
  }

  function storedValues(): Record<string, unknown> {
    const raw = localStorage.getItem(
      toolOptionsStorageKey('tool.video.audio_sync'),
    );
    if (!raw) {
      return {};
    }
    return (
      (
        JSON.parse(raw) as {
          values?: Record<string, unknown>;
        }
      ).values ?? {}
    );
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
    wailsSpy = {
      planJob: vi.fn().mockName('Wails.planJob'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
      runJob: vi.fn().mockName('Wails.runJob'),
      getJobStatus: vi.fn().mockName('Wails.getJobStatus'),
      cancelJob: vi.fn().mockName('Wails.cancelJob'),
      openPath: vi.fn().mockName('Wails.openPath'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
      openMultipleFilesDialog: vi
        .fn()
        .mockName('Wails.openMultipleFilesDialog'),
      openDirectoryDialog: vi.fn().mockName('Wails.openDirectoryDialog'),
      registerMediaPath: vi.fn().mockName('Wails.registerMediaPath'),
      isRuntimeAvailable: vi.fn().mockName('Wails.isRuntimeAvailable'),
      listTools: vi.fn().mockName('Wails.listTools'),
      validateJob: vi.fn().mockName('Wails.validateJob'),
      probeMedia: vi.fn().mockName('Wails.probeMedia'),
      analyzeMediaPeaks: vi.fn().mockName('Wails.analyzeMediaPeaks'),
      detectMediaSync: vi.fn().mockName('Wails.detectMediaSync'),
      renderSyncPreview: vi.fn().mockName('Wails.renderSyncPreview'),
    } as unknown as MockedObject<Wails>;

    jobProgressSubject = new Subject<JobProgressEvent>();
    (
      wailsSpy as unknown as {
        jobProgress$: unknown;
      }
    ).jobProgress$ = jobProgressSubject.asObservable();

    wailsSpy.planJob.mockImplementation((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map(fileInfo),
      }),
    );
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue({
      success: true,
      message: 'missing',
      found: false,
    });
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancelled',
      jobId: 'job-1',
    });
    wailsSpy.openPath.mockResolvedValue({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
    wailsSpy.registerMediaPath.mockResolvedValue({
      success: true,
      url: '/media/token',
      message: 'ok',
    });
    wailsSpy.isRuntimeAvailable.mockReturnValue(true);
    wailsSpy.listTools.mockResolvedValue({
      success: true,
      message: 'ok',
      tools: [],
    });
    wailsSpy.validateJob.mockResolvedValue({
      success: true,
      message: 'ok',
      valid: true,
    });
    wailsSpy.probeMedia.mockImplementation((path: string) =>
      Promise.resolve(probe(path)),
    );
    wailsSpy.analyzeMediaPeaks.mockImplementation((request) =>
      Promise.resolve(peaks(request)),
    );
    wailsSpy.detectMediaSync.mockResolvedValue({
      success: true,
      message: 'Sync measured.',
      offsetSeconds: 3.276,
      confidence: 0.87,
      driftPpm: null,
      windows: [
        {
          label: 'head',
          anchorSeconds: 60,
          offsetSeconds: 3.27,
          confidence: 0.9,
          residualMs: -1.2,
        },
        {
          label: 'middle',
          anchorSeconds: 300,
          offsetSeconds: 3.276,
          confidence: 0.88,
          residualMs: 0,
        },
        {
          label: 'tail',
          anchorSeconds: 540,
          offsetSeconds: 3.282,
          confidence: 0.84,
          residualMs: 6.4,
        },
      ],
      notes: [],
      referenceDurationSeconds: 600,
      sourceDurationSeconds: 120,
    });
    wailsSpy.renderSyncPreview.mockResolvedValue({
      success: true,
      message: 'ok',
      url: '/media/preview',
      fallbackUrl: 'http://127.0.0.1:4567/media/preview',
    });

    await TestBed.configureTestingModule({
      imports: [VideoAudioSync],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(VideoAudioSync);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts empty with the replace mode and no plan', () => {
    expect(component.mode()).toBe('replace');
    expect(component.videoPath()).toBe('');
    expect(component.audioSources()).toEqual([]);
    expect(component.segments()).toEqual([]);
    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe('Add a video to start.');
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  });

  it('probes the video, loads both waveforms and fills the offset after detect', async () => {
    component.onVideoPaths([VIDEO]);
    await settle();

    expect(component.videoPath()).toBe(VIDEO);
    expect(component.durationSeconds()).toBe(600);
    expect(component.frameRate()).toBe(30);
    expect(wailsSpy.probeMedia).toHaveBeenCalledWith(VIDEO);
    expect(wailsSpy.analyzeMediaPeaks).toHaveBeenCalled();
    expect(component.referencePeaks()?.min.length).toBe(4);

    component.onAudioPaths([SOURCE]);
    await settle();

    expect(component.audioSources().map((source) => source.path)).toEqual([
      SOURCE,
    ]);
    expect(component.activeSourcePath()).toBe(SOURCE);
    expect(component.sourcePeaks()?.max.length).toBe(4);
    const requests = vi
      .mocked(wailsSpy.analyzeMediaPeaks)
      .mock.calls.map(([request]) => request.path);
    expect(requests).toContain(SOURCE);

    void component.detect();
    await settle();

    expect(wailsSpy.detectMediaSync).toHaveBeenCalledWith({
      referencePath: VIDEO,
      sourcePath: SOURCE,
      maxOffsetSeconds: 0,
      windowSeconds: 10,
    });
    expect(component.offsetSeconds()).toBe(3.276);
    expect(component.offsetMs()).toBe(3276);
    expect(component.confidenceLevel()).toBe('high');
    expect(component.confidencePercent()).toBe(87);
    expect(component.residuals().length).toBe(3);
    expect(component.residuals()[2].text).toBe('+6 ms');
    expect(component.residuals()[2].warn).toBe(true);

    detectChanges(fixture);
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('High confidence');
    expect(text).toContain('+6 ms');
  });

  it('blocks the export on low confidence until the ear check is ticked', async () => {
    wailsSpy.detectMediaSync.mockResolvedValue({
      success: true,
      message: 'Sync measured.',
      offsetSeconds: 0.4,
      confidence: 0.22,
      driftPpm: null,
      windows: [],
      notes: [],
      referenceDurationSeconds: 600,
      sourceDurationSeconds: 120,
    });

    await selectVideoAndSource();
    void component.detect();
    await settle();

    expect(component.confidenceLevel()).toBe('low');
    expect(component.confidenceLabel()).toBe('Could not measure');
    expect(component.earCheckRequired()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe(
      'Tick "I checked the sync by ear" to export a low-confidence result.',
    );

    detectChanges(fixture);
    expect(fixture.nativeElement.textContent).toContain(
      'I checked the sync by ear',
    );

    component.onEarCheckChange(checked(true));
    expect(component.canRun()).toBe(true);
    await settle();
  });

  it('keeps the manual offset editable and shows the message when detect fails', async () => {
    wailsSpy.detectMediaSync.mockResolvedValue({
      success: false,
      message: 'The files could not be analyzed.',
      offsetSeconds: 0,
      confidence: 0,
      driftPpm: null,
      windows: [],
      notes: [],
      referenceDurationSeconds: 0,
      sourceDurationSeconds: 0,
    });

    await selectVideoAndSource();
    component.onOffsetInput(event('1500'));
    expect(component.offsetSeconds()).toBe(1.5);

    void component.detect();
    await settle();

    expect(component.detectState()).toBe('failed');
    expect(component.detectMessage()).toBe('The files could not be analyzed.');
    expect(component.offsetSeconds()).toBe(1.5);

    detectChanges(fixture);
    const input = fixture.nativeElement.querySelector(
      '#sync-offset-ms',
    ) as HTMLInputElement;
    expect(input.disabled).toBe(false);
    expect(input.value).toBe('1500');
    expect(fixture.nativeElement.textContent).toContain(
      'The files could not be analyzed.',
    );
  });

  it('switches modes without dropping the loaded media', async () => {
    await selectVideoAndSource();

    component.setMode('sections');

    expect(component.mode()).toBe('sections');
    expect(component.videoPath()).toBe(VIDEO);
    expect(component.audioSources().length).toBe(1);
    expect(component.fileItems().length).toBe(1);
    await settle();
  });

  it('keeps one source in replace mode and a list in sections mode', async () => {
    component.onAudioPaths([SOURCE]);
    await settle();
    component.onAudioPaths([OTHER_SOURCE]);
    await settle();

    expect(component.audioSources().map((source) => source.path)).toEqual([
      OTHER_SOURCE,
    ]);

    component.setMode('sections');
    component.onAudioPaths([SOURCE]);
    await settle();

    expect(component.audioSources().length).toBe(2);
    expect(component.isSourceUsed(SOURCE)).toBe(false);

    component.removeAudioSource(OTHER_SOURCE);
    await settle();

    expect(component.audioSources().map((source) => source.path)).toEqual([
      SOURCE,
    ]);
  });

  it('refuses to run with an invalid segment row', async () => {
    component.setMode('sections');
    component.onVideoPaths([VIDEO]);
    await settle();
    component.onAudioPaths([SOURCE]);
    await settle();

    component.currentTime.set(10);
    component.addSegmentAtPlayhead();
    await settle();

    expect(component.segments().length).toBe(1);
    expect(component.segmentsValid()).toBe(true);

    component.onSegmentNumberInput(0, 'videoEnd', event('5'));
    await settle();

    expect(component.segmentIssues().length).toBeGreaterThan(0);
    expect(component.segmentIssueFor(0)).toBe('End must be after start.');
    expect(component.segmentsValid()).toBe(false);
    expect(component.canRun()).toBe(false);

    void component.run();
    await settle();
    expect(wailsSpy.runJob).not.toHaveBeenCalled();

    detectChanges(fixture);
    expect(fixture.nativeElement.textContent).toContain(
      'End must be after start.',
    );
  });

  it('builds the exact replace request without an output path', async () => {
    await selectVideoAndSource();

    component.onOffsetInput(event('2500'));
    component.onSourceStartInput(event('0.25'));
    component.onSourceGainInput(event('-3'));
    component.onBitrateChange(event('192'));
    component.onNormalizeChange(checked(true));
    await settle();

    void component.run();
    await settle();

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = lastRunRequest();
    expect(request.toolId).toBe('tool.video.audio_sync');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual([VIDEO]);
    expect(request.options).toEqual({
      mode: 'replace',
      sourcePath: SOURCE,
      offsetSeconds: 2.5,
      sourceStartSeconds: 0.25,
      originalAudio: 'remove',
      originalGainDb: -18,
      sourceGainDb: -3,
      audioBitrateKbps: 192,
      normalize: true,
    });
    expect('outputPath' in request.options).toBe(false);
  });

  it('builds the exact sections request', async () => {
    component.setMode('sections');
    component.onVideoPaths([VIDEO]);
    await settle();
    component.onAudioPaths([SOURCE]);
    await settle();

    component.currentTime.set(12.5);
    component.addSegmentAtPlayhead();
    await settle();

    component.setOriginalAudio('duck');
    component.onOriginalGainInput(event('-21'));
    await settle();

    void component.run();
    await settle();

    const request = lastRunRequest();
    expect(request.options).toEqual({
      mode: 'sections',
      originalAudio: 'duck',
      originalGainDb: -21,
      sourceGainDb: 0,
      audioBitrateKbps: 256,
      normalize: false,
      segments: [
        {
          videoStart: 12.5,
          videoEnd: 17.5,
          sourcePath: SOURCE,
          sourceStart: 0,
          gainDb: 0,
          fadeMs: 15,
        },
      ],
    });
    expect('sourcePath' in request.options).toBe(false);
  });

  it('surfaces the render failure message', async () => {
    wailsSpy.renderSyncPreview.mockResolvedValue({
      success: false,
      message: 'ffmpeg is not available.',
      url: '',
    });

    await selectVideoAndSource();
    void component.renderPreview();
    await settle();

    expect(component.renderLoading()).toBe(false);
    expect(component.renderPreviewUrl()).toBeNull();
    expect(component.renderMessage()).toBe('ffmpeg is not available.');
  });

  it('plays the rendered preview through the preferred URL', async () => {
    await selectVideoAndSource();
    void component.renderPreview();
    await settle();

    expect(wailsSpy.renderSyncPreview).toHaveBeenCalled();
    const request = vi.mocked(wailsSpy.renderSyncPreview).mock
      .lastCall![0] as unknown as Record<string, unknown>;
    expect(request['videoPath']).toBe(VIDEO);
    expect(request['spanSeconds']).toBe(8);
    expect(request['mode']).toBe('replace');
    expect(request['sourcePath']).toBe(SOURCE);

    // The dev server serves the webview, so the loopback fallback wins.
    expect(component.renderPreviewUrl()).toBe(
      'http://127.0.0.1:4567/media/preview',
    );
  });

  it('shows the drift line and switches to sections from it', async () => {
    wailsSpy.detectMediaSync.mockResolvedValue({
      success: true,
      message: 'Sync measured.',
      offsetSeconds: 0.1,
      confidence: 0.9,
      driftPpm: 94,
      windows: [],
      notes: [],
      referenceDurationSeconds: 600,
      sourceDurationSeconds: 120,
    });

    await selectVideoAndSource();
    void component.detect();
    await settle();

    expect(component.driftLine()).toBe(
      '+94 ppm — long recordings drift; re-sync by sections',
    );

    component.switchToSections();
    expect(component.mode()).toBe('sections');
    await settle();
  });

  it('remembers the mode and output options, never the media or offsets', async () => {
    await selectVideoAndSource();
    component.setOriginalAudio('duck');
    component.onBitrateChange(event('320'));
    component.onNormalizeChange(checked(true));
    component.onOffsetInput(event('2500'));
    await settle();

    void component.run();
    await settle();

    const stored = storedValues();
    expect(stored['mode']).toBe('replace');
    expect(stored['originalAudio']).toBe('duck');
    expect(stored['audioBitrateKbps']).toBe(320);
    expect(stored['normalize']).toBe(true);
    expect(stored['frameSnap']).toBe(true);
    expect('sourcePath' in stored).toBe(false);
    expect('offsetSeconds' in stored).toBe(false);
    expect('segments' in stored).toBe(false);
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Audio en video',
    );
    expect(element.textContent).toContain('Reemplazar');
    expect(element.textContent).toContain('Fuentes de audio');
  });
});
