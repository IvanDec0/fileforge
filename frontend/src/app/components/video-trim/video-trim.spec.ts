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

import { VideoTrim } from './video-trim';
import { DESTINATION_PRESETS } from '../../config/destination-presets';
import { I18nService } from '../../services/i18n.service';
import { toolOptionsStorageKey } from '../../services/preferences.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobProgressEvent,
  JobRequest,
  JobResult,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('VideoTrim', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<VideoTrim>;
  let component: VideoTrim;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const format = String(request.options['targetFormat'] ?? 'mp4');
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, `_trimmed.${format}`),
        outputKind: 'file',
        exists: true,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp',
      extension: name.split('.').pop() ?? '',
      sizeBytes: 2048,
      durationSeconds: 83,
      kind: 'video',
      exists: true,
    };
  }

  function runningStatus(jobId: string): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: false,
      message: 'running',
      toolId: 'tool.video.trim',
      status: 'running',
      progress: {
        current: 0,
        total: 1,
        stage: 'running',
        message: 'Trimming video',
      },
      items: [],
      startedAt: 1,
    };
    return { success: true, message: 'running', found: true, result };
  }

  function terminalStatus(
    jobId: string,
    inputPath: string,
    outputPath: string,
  ): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: true,
      message: 'done',
      toolId: 'tool.video.trim',
      status: 'success',
      progress: {
        current: 1,
        total: 1,
        stage: 'done',
        message: 'Finished',
      },
      items: [
        {
          inputPath,
          outputPath,
          outputs: [outputPath],
          success: true,
          message: 'Video trim successful',
        },
      ],
      startedAt: 1,
      endedAt: 2,
    };
    return { success: true, message: 'done', found: true, result };
  }

  function changeEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function inputEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function lastPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  function storedValues(): Record<string, unknown> {
    const raw = localStorage.getItem(toolOptionsStorageKey('tool.video.trim'));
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
      jobId: 'job-default',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockImplementation((jobId: string) =>
      Promise.resolve(runningStatus(jobId)),
    );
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

    await TestBed.configureTestingModule({
      imports: [VideoTrim],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(VideoTrim);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts with a zero start, an empty end and no plan', () => {
    expect(component.startInput()).toBe('0');
    expect(component.endInput()).toBe('');
    expect(component.timeError()).toBe('');
    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe('Add at least one video to trim.');
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  });

  it('shows the selected video duration and size in the queue', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.fileItems()[0].meta).toBe('2 KB · 1:23');
    expect(component.sourceDurationLabel()).toBe('1:23');
    expect(component.isBatch()).toBe(false);
    expect(component.actionHelper()).toBe('Set an end time to trim.');
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  });

  it('parses time inputs and sends the trim range in the plan', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.onEndInput(changeEvent('00:30'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.video.trim');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/clip.mov']);
    expect(request.options['startTime']).toBe(0);
    expect(request.options['endTime']).toBe(30);
    expect(request.options['targetFormat']).toBe('mp4');
    expect(request.options['qualityPreset']).toBe('medium');
    expect(request.options['trimMode']).toBe('auto');
    expect(component.primaryLabel()).toBe('Trim 1 video');
    expect(component.canRun()).toBe(true);
  });

  it('accepts MM:SS and HH:MM:SS on input and blur', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.onEndInput(changeEvent('1:23'));
    component.onEndBlur(changeEvent('1:23'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.endSeconds()).toBe(83);
    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['endTime']).toBe(83);

    component.onStartInput(changeEvent('00:10'));
    component.onEndInput(changeEvent('00:00:30'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['startTime']).toBe(10);
    expect(request.options['endTime']).toBe(30);
  });

  it('blocks invalid ranges with inline errors', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.onEndInput(changeEvent('0'));
    expect(component.timeError()).toBe('End must be after start.');
    expect(component.canRun()).toBe(false);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();

    component.onEndInput(changeEvent('abc'));
    expect(component.timeError()).toBe('Use a time like 00:30.');
    expect(component.canRun()).toBe(false);

    component.onStartInput(changeEvent('2:00'));
    component.onEndInput(changeEvent('2:30'));
    expect(component.timeError()).toBe('Start must be before the video ends.');
    expect(component.canRun()).toBe(false);
  });

  it('uses the preset and advanced trim mode in the plan', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.onEndInput(changeEvent('00:30'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.selectPreset('webm-balanced');
    await vi.advanceTimersByTimeAsync(0);

    component.onTrimModeChange(changeEvent('copy'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['targetFormat']).toBe('webm');
    expect(request.options['qualityPreset']).toBe('medium');
    expect(request.options['trimMode']).toBe('copy');
  });

  it('notes that a batch shares one time range', async () => {
    component.onPathsSelected(['/tmp/a.mp4', '/tmp/b.mkv']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.isBatch()).toBe(true);
    expect(fixture.nativeElement.textContent).toContain(
      'The time range applies to every video.',
    );
  });

  it('runs without a validate step and shows the terminal result', async () => {
    const inputPath = '/tmp/in/clip.mov';
    const outputPath = '/tmp/in/clip_trimmed.mp4';

    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-2',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('job-2', inputPath, outputPath),
    );

    component.onPathsSelected([inputPath]);
    await vi.advanceTimersByTimeAsync(0);
    component.onEndInput(changeEvent('00:30'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.video.trim');
    expect(request.options['endTime']).toBe(30);
    expect(wailsSpy.validateJob).not.toHaveBeenCalled();
    expect(component.isPolling()).toBe(false);
    expect(component.terminalJob()?.status).toBe('success');
    expect(component.outputInfos()[outputPath].sizeBytes).toBe(2048);

    detectChanges(fixture);
    expect(fixture.nativeElement.textContent).toContain('1 video converted');

    void component.onOpen(outputPath);
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.openPath).toHaveBeenCalledWith(outputPath);
  });

  it('uses the chosen output folder in the plan request', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    component.onEndInput(changeEvent('00:30'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.destinationLabel()).toBe('/tmp/out');

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.outputDir).toBe('/tmp/out');
  });

  it('registers only the first selected video for preview', async () => {
    component.onPathsSelected(['/tmp/a.mp4', '/tmp/b.mkv']);
    await vi.advanceTimersByTimeAsync(0);

    expect(vi.mocked(wailsSpy.registerMediaPath).mock.calls).toEqual([
      ['/tmp/a.mp4'],
    ]);
    expect(component.mediaUrl()).toBe('/media/token');
    expect(component.videoError()).toBe('');
  });

  it('prefers the loopback fallback when the webview is served by the dev server', async () => {
    wailsSpy.registerMediaPath.mockResolvedValue({
      success: true,
      url: '/media/token',
      fallbackUrl: 'http://127.0.0.1:4567/media/token',
      message: 'ok',
    });

    component.onPathsSelected(['/tmp/clip.mp4']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.mediaUrl()).toBe('http://127.0.0.1:4567/media/token');
    expect(component.videoError()).toBe('');
  });

  it('retries the secondary media URL once before showing the fallback', async () => {
    wailsSpy.registerMediaPath.mockResolvedValue({
      success: true,
      url: '/media/token',
      fallbackUrl: 'http://127.0.0.1:4567/media/token',
      message: 'ok',
    });

    component.onPathsSelected(['/tmp/clip.mp4']);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.mediaUrl()).toBe('http://127.0.0.1:4567/media/token');

    component.onVideoError();
    expect(component.mediaUrl()).toBe('/media/token');
    expect(component.videoError()).toBe('');

    component.onVideoError();
    expect(component.mediaUrl()).toBeNull();
    expect(component.videoError()).toContain('Video preview unavailable');
  });

  it('falls back to time-only mode when media registration fails', async () => {
    wailsSpy.registerMediaPath.mockResolvedValue({
      success: false,
      url: '',
      message: 'This file cannot be previewed.',
    });

    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.mediaUrl()).toBeNull();
    expect(component.videoError()).toContain('Video preview unavailable');
    expect(fixture.nativeElement.textContent).toContain(
      'Preview unavailable — times still work.',
    );
  });

  it('uses video metadata for the duration and defaults an empty end', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.endInput()).toBe('');

    component.onVideoMetadata({
      target: { duration: 42.4 },
    } as unknown as Event);

    expect(component.previewDuration()).toBe(42.4);
    expect(component.videoReady()).toBe(true);
    expect(component.endInput()).toBe('0:42.4');

    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['endTime']).toBe(42.4);
  });

  it('sets start and end from the current playhead', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    component.onVideoMetadata({
      target: { duration: 30 },
    } as unknown as Event);

    component.currentTime.set(5);
    component.setStartHere();
    component.currentTime.set(20);
    component.setEndHere();

    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.startInput()).toBe('0:05');
    expect(component.endInput()).toBe('0:20');

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['startTime']).toBe(5);
    expect(request.options['endTime']).toBe(20);
  });

  it('clamps a start past the end and never plans an invalid range', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    component.onVideoMetadata({
      target: { duration: 30 },
    } as unknown as Event);

    component.currentTime.set(20);
    component.setEndHere();
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.currentTime.set(25);
    component.setStartHere();

    expect(component.startSeconds()).toBeCloseTo(19.9, 5);
    expect(component.endSeconds()).toBe(20);
    expect(component.timeError()).toBe('');

    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['startTime'] as number).toBeCloseTo(19.9, 5);
    expect(request.options['endTime']).toBe(20);

    const planCalls = vi.mocked(wailsSpy.planJob).mock.calls.length;
    component.onStartInput(changeEvent('0:25'));
    expect(component.timeError()).toBe('End must be after start.');

    await vi.advanceTimersByTimeAsync(400);
    await vi.advanceTimersByTimeAsync(0);
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls);
  });

  it('plays the selection and pauses at the end', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    component.onVideoMetadata({
      target: { duration: 30 },
    } as unknown as Event);
    component.onStartInput(changeEvent('0:05'));
    component.onEndInput(changeEvent('0:10'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const playSpy = vi
      .spyOn(HTMLMediaElement.prototype, 'play')
      .mockResolvedValue(undefined);
    const pauseSpy = vi
      .spyOn(HTMLMediaElement.prototype, 'pause')
      .mockImplementation(() => undefined);

    component.playSelection();

    expect(component.currentTime()).toBe(5);
    expect(playSpy).toHaveBeenCalled();

    component.onTimeUpdate({
      target: { currentTime: 10 },
    } as unknown as Event);

    expect(pauseSpy).toHaveBeenCalled();
    expect(component.currentTime()).toBe(10);
  });

  it('warns when a batch clip is shorter than the chosen end', async () => {
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map((path, index) => ({
          ...fileInfo(path),
          durationSeconds: index === 0 ? 60 : 12,
        })),
      }),
    );

    component.onPathsSelected(['/tmp/long.mp4', '/tmp/short.mkv']);
    await vi.advanceTimersByTimeAsync(0);
    component.onEndInput(changeEvent('0:30'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.batchDurationWarning()).toBe(
      'The end is longer than "short.mkv" (0:12). The cut will stop at that clip\'s end.',
    );
    expect(fixture.nativeElement.textContent).toContain(
      'Previewing the first video. The range applies to all.',
    );
  });

  it('round-trips the advanced disclosure state', () => {
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const details = element.querySelector(
      'details.advanced',
    ) as HTMLDetailsElement;
    expect(details).toBeTruthy();
    expect(details.open).toBe(false);
    expect(component.advancedOpen()).toBe(false);

    details.open = true;
    details.dispatchEvent(new Event('toggle'));
    detectChanges(fixture);
    expect(component.advancedOpen()).toBe(true);

    component.advancedOpen.set(false);
    detectChanges(fixture);
    expect(details.open).toBe(false);

    component.advancedOpen.set(true);
    detectChanges(fixture);
    expect(details.open).toBe(true);
  });

  it('fills the target from a preset chip and forces a re-encode', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    component.onEndInput(changeEvent('00:30'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.onTrimModeChange(changeEvent('copy'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.effectiveTrimMode()).toBe('copy');

    component.selectTargetPreset(DESTINATION_PRESETS[0]);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.target.targetMb()).toBe(9.5);
    expect(component.target.sizeBytes()).toBe(9961472);
    expect(component.effectiveTrimMode()).toBe('reencode');

    const request = lastPlanRequest();
    expect(request.options['targetSizeBytes']).toBe(9961472);
    expect(request.options['trimMode']).toBe('reencode');

    const select = fixture.nativeElement.querySelector(
      '#video-trim-mode',
    ) as HTMLSelectElement;
    expect(select.disabled).toBe(true);
    expect(select.value).toBe('reencode');
  });

  it('restores the chosen trim mode when the target is cleared', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    component.onEndInput(changeEvent('00:30'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.onTrimModeChange(changeEvent('copy'));
    component.selectTargetPreset(DESTINATION_PRESETS[0]);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onTargetInput(inputEvent(''));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.target.hasTarget()).toBe(false);
    expect(component.trimMode()).toBe('copy');
    expect(component.effectiveTrimMode()).toBe('copy');
    expect('targetSizeBytes' in lastPlanRequest().options).toBe(false);
    expect(lastPlanRequest().options['trimMode']).toBe('copy');

    const select = fixture.nativeElement.querySelector(
      '#video-trim-mode',
    ) as HTMLSelectElement;
    expect(select.disabled).toBe(false);
    expect(select.value).toBe('copy');
  });

  it('keeps the plan and the run blocked for an unusable target', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    component.onEndInput(changeEvent('00:30'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.onTargetInput(inputEvent('-3'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.target.valid()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe(
      'Enter a target size greater than 0 MB.',
    );
  });

  it('remembers the target with the trim mode', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    component.onEndInput(changeEvent('00:30'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.onTrimModeChange(changeEvent('copy'));
    component.selectTargetPreset(DESTINATION_PRESETS[2]);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(storedValues()['targetMb']).toBe(25);
    expect(storedValues()['trimMode']).toBe('copy');
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Recortar');
    expect(title).toContain('video');

    expect(
      element.querySelector('#video-trim-mode option[value="auto"]')
        ?.textContent,
    ).toContain('Automático');
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir vídeos');
    expect(
      element.querySelector('label[for="video-trim-target"]')?.textContent,
    ).toContain('Tamaño objetivo (MB)');
    expect(
      element.querySelector('.target-presets')?.getAttribute('aria-label'),
    ).toContain('Preajustes de destino');
  });
});
