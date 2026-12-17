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

import { VideoConvert } from './video-convert';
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

describe('VideoConvert', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<VideoConvert>;
  let component: VideoConvert;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const format = String(request.options['targetFormat'] ?? 'mp4');
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, `_converted.${format}`),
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
      toolId: 'tool.video.convert',
      status: 'running',
      progress: {
        current: 0,
        total: 1,
        stage: 'running',
        message: 'Converting video',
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
    details?: Record<string, unknown>,
  ): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: true,
      message: 'done',
      toolId: 'tool.video.convert',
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
          message: 'Video conversion successful',
          ...(details ? { details } : {}),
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

  function checkedEvent(checked: boolean): Event {
    return { target: { checked } } as unknown as Event;
  }

  function lastPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  function storedValues(): Record<string, unknown> {
    const raw = localStorage.getItem(
      toolOptionsStorageKey('tool.video.convert'),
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

  function seedOptions(values: Record<string, unknown>): void {
    localStorage.setItem(
      toolOptionsStorageKey('tool.video.convert'),
      JSON.stringify({ schemaVersion: 1, values }),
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
      isRuntimeAvailable: vi.fn().mockName('Wails.isRuntimeAvailable'),
      listTools: vi.fn().mockName('Wails.listTools'),
      validateJob: vi.fn().mockName('Wails.validateJob'),
      getThumbnail: vi.fn().mockName('Wails.getThumbnail'),
      listPresets: vi.fn().mockName('Wails.listPresets'),
    } as unknown as MockedObject<Wails>;
    wailsSpy.listPresets.mockResolvedValue({
      success: true,
      message: 'ok',
      presets: [],
    });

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
    wailsSpy.getThumbnail.mockResolvedValue(null);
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
      imports: [VideoConvert],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(VideoConvert);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('adds one video and plans with the default MP4 preset', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.video.convert');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/clip.mov']);
    expect(request.outputDir).toBe('');
    expect(request.options['targetFormat']).toBe('mp4');
    expect(request.options['qualityPreset']).toBe('medium');

    expect(component.fileItems()[0].name).toBe('clip.mov');
    expect(component.fileItems()[0].meta).toBe('2 KB · 1:23');
    expect(component.plan()?.outputs[0].outputPath).toBe(
      '/tmp/clip_converted.mp4',
    );
    expect(component.primaryLabel()).toBe('Convert 1 video');
    expect(component.canRun()).toBe(true);
  });

  it('adds multiple videos automatically as a batch', async () => {
    component.onPathsSelected(['/tmp/a.mp4', '/tmp/b.mkv']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/a.mp4', '/tmp/b.mkv']);
    expect(component.plan()?.outputs.length).toBe(2);
    expect(component.primaryLabel()).toBe('Convert 2 videos');
    expect(component.fileCountLabel()).toBe('2 videos');
  });

  it('uses the selected preset in the plan', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectPreset('webm-balanced');
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['targetFormat']).toBe('webm');
    expect(request.options['qualityPreset']).toBe('medium');
    expect(component.selectedPresetId()).toBe('webm-balanced');
    expect(component.outputSummary()).toBe('WebM · Balanced');
  });

  it('lets advanced controls override the preset and refresh the plan', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.onTargetFormatChange(changeEvent('webm'));
    component.onQualityChange(changeEvent('high'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['targetFormat']).toBe('webm');
    expect(request.options['qualityPreset']).toBe('high');
    expect(component.hasAdvancedOverrides()).toBe(true);

    component.selectPreset('mp4-small');
    await vi.advanceTimersByTimeAsync(0);

    const presetRequest = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(presetRequest.options['targetFormat']).toBe('mp4');
    expect(presetRequest.options['qualityPreset']).toBe('low');
    expect(component.hasAdvancedOverrides()).toBe(false);
  });

  it('sends resolution, bitrate and audio options in the advanced plan', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.onResolutionChange(changeEvent('720p'));
    component.onBitrateChange(changeEvent('5000'));
    component.onRemoveAudioToggle(checkedEvent(true));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['resolution']).toBe('720p');
    expect(request.options['bitrateKbps']).toBe(5000);
    expect(request.options['removeAudio']).toBe(true);
    expect(component.hasAdvancedOverrides()).toBe(true);
  });

  it('omits Auto bitrate and a kept audio track from the plan', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['resolution']).toBe('original');
    expect('bitrateKbps' in request.options).toBe(false);
    expect('removeAudio' in request.options).toBe(false);
  });

  it('resets resolution, bitrate and audio to preset defaults', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.onResolutionChange(changeEvent('480p'));
    component.onBitrateChange(changeEvent('12000'));
    component.onRemoveAudioToggle(checkedEvent(true));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.resetAdvanced();
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.resolution()).toBe('original');
    expect(component.bitrateKbps()).toBeNull();
    expect(component.removeAudio()).toBe(false);
    expect(component.hasAdvancedOverrides()).toBe(false);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['targetFormat']).toBe('mp4');
    expect(request.options['qualityPreset']).toBe('medium');
    expect(request.options['resolution']).toBe('original');
    expect('bitrateKbps' in request.options).toBe(false);
    expect('removeAudio' in request.options).toBe(false);
  });

  it('loads video thumbnails for the queue and keeps the icon on failure', async () => {
    wailsSpy.getThumbnail.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/tmp/a.mp4' ? 'data:image/webp;base64,abc' : null,
      ),
    );

    component.onPathsSelected(['/tmp/a.mp4', '/tmp/b.mov']);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.getThumbnail).toHaveBeenCalledWith('/tmp/a.mp4', 160);
    expect(wailsSpy.getThumbnail).toHaveBeenCalledWith('/tmp/b.mov', 160);
    expect(component.fileItems()[0].thumbnailUrl).toBe(
      'data:image/webp;base64,abc',
    );
    expect(component.fileItems()[1].thumbnailUrl).toBeUndefined();
  });

  it('runs directly from the plan without a validate step', async () => {
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-1',
      status: 'queued',
    });

    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.video.convert');
    expect(request.options['targetFormat']).toBe('mp4');
    expect(wailsSpy.validateJob).not.toHaveBeenCalled();
    expect(component.isPolling()).toBe(true);
    expect(component.activeJobId()).toBe('job-1');
    fixture.destroy();
  });

  it('shows the terminal result, loads output sizes and opens the file', async () => {
    const inputPath = '/tmp/in/clip.mov';
    const outputPath = '/tmp/in/clip_converted.mp4';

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

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.jobResult()?.status).toBe('success');
    expect(component.terminalJob()).not.toBeNull();
    expect(component.isPolling()).toBe(false);
    expect(component.activeJobId()).toBe('');
    expect(component.outputInfos()[outputPath].sizeBytes).toBe(2048);

    detectChanges(fixture);
    expect(fixture.nativeElement.textContent).toContain('1 video converted');

    void component.onOpen(outputPath);
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.openPath).toHaveBeenCalledWith(outputPath);

    void component.onReveal(outputPath);
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.revealInFolder).toHaveBeenCalledWith(outputPath);
  });

  it('uses the chosen output folder in the plan request', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);
    expect(component.destinationLabel()).toBe('/tmp/out');

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.outputDir).toBe('/tmp/out');

    component.useOriginalFolders();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('');
    expect(component.destinationLabel()).toBe('Next to each original');
  });

  it('rejects unsupported files with a plain notice', async () => {
    component.onPathsSelected(['/tmp/notes.txt', '/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual([]);
    expect(component.notice()?.text).toBe(
      "2 files weren't added. TXT and PNG aren't supported.",
    );
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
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

  it('fills the target from a preset chip and re-plans in bytes', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const chip = fixture.nativeElement.querySelector(
      '[data-preset="discord"]',
    ) as HTMLButtonElement;
    chip.click();
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.target.targetMb()).toBe(9.5);
    expect(component.target.activePresetId()).toBe('discord');
    expect(component.target.sizeBytes()).toBe(9961472);
    expect(component.target.summary()).toBe('Target 9.5 MB per video');
    expect(lastPlanRequest().options['targetSizeBytes']).toBe(9961472);
  });

  it('deselects the chip for a custom target and matches a typed preset value', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.onTargetInput(inputEvent('9.5'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.target.activePresetId()).toBe('discord');

    component.onTargetInput(inputEvent('12'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.target.activePresetId()).toBeNull();
    expect(lastPlanRequest().options['targetSizeBytes']).toBe(12582912);

    component.onTargetInput(inputEvent('16'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.target.activePresetId()).toBe('whatsapp');
    expect(component.target.sizeBytes()).toBe(16777216);
  });

  it('shows the preset and the target on the plan card', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectTargetPreset(
      DESTINATION_PRESETS.find((preset) => preset.id === 'email')!,
    );
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const row = fixture.nativeElement.querySelector(
      '.output-plan-target',
    ) as HTMLElement;
    expect(row.textContent).toContain('25 MB');
    expect(row.textContent).toContain('Email');
  });

  it('blocks the plan and the run for an unusable target', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    const planCalls = vi.mocked(wailsSpy.planJob).mock.calls.length;

    component.onTargetInput(inputEvent('0'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.target.valid()).toBe(false);
    expect(component.target.hasTarget()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls);
    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe(
      'Enter a target size greater than 0 MB.',
    );
  });

  it('disables and clears the bitrate while a target is set', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.onBitrateChange(changeEvent('5000'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.bitrateKbps()).toBe(5000);
    expect(lastPlanRequest().options['bitrateKbps']).toBe(5000);

    component.selectTargetPreset(DESTINATION_PRESETS[0]);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.bitrateKbps()).toBeNull();
    expect(lastPlanRequest().options['targetSizeBytes']).toBe(9961472);
    expect('bitrateKbps' in lastPlanRequest().options).toBe(false);
    const bitrate = fixture.nativeElement.querySelector(
      '#video-convert-bitrate',
    ) as HTMLSelectElement;
    expect(bitrate.disabled).toBe(true);

    component.onTargetInput(inputEvent(''));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.target.hasTarget()).toBe(false);
    expect('targetSizeBytes' in lastPlanRequest().options).toBe(false);
    expect(bitrate.disabled).toBe(false);
  });

  it('remembers and restores the target with the other options', async () => {
    component.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);

    component.onResolutionChange(changeEvent('720p'));
    component.selectTargetPreset(DESTINATION_PRESETS[0]);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(storedValues()['targetMb']).toBe(9.5);
    expect(storedValues()['resolution']).toBe('720p');

    const recreated = TestBed.createComponent(VideoConvert);
    detectChanges(recreated);
    await vi.advanceTimersByTimeAsync(0);
    const page = recreated.componentInstance;

    expect(page.target.targetMb()).toBe(9.5);
    expect(page.bitrateKbps()).toBeNull();

    page.onPathsSelected(['/tmp/clip.mov']);
    await vi.advanceTimersByTimeAsync(0);
    const planned = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(planned.options['targetSizeBytes']).toBe(9961472);

    recreated.destroy();
  });

  it('restores a remembered target and clears a conflicting bitrate', async () => {
    seedOptions({ targetMb: 16, bitrateKbps: 8000 });

    const recreated = TestBed.createComponent(VideoConvert);
    detectChanges(recreated);
    await vi.advanceTimersByTimeAsync(0);
    const page = recreated.componentInstance;

    expect(page.target.targetMb()).toBe(16);
    expect(page.bitrateKbps()).toBeNull();

    recreated.destroy();
  });

  it('renders the target report for a result with details', async () => {
    const inputPath = '/tmp/in/clip.mov';
    const outputPath = '/tmp/in/clip_converted.mp4';

    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-report',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('job-report', inputPath, outputPath, {
        targetSizeBytes: 9961472,
        actualSizeBytes: 8900000,
        targetBitrateKbps: 1480,
        floorKbps: 800,
        floorApplied: false,
        targetMet: true,
        attempts: 1,
      }),
    );

    component.onPathsSelected([inputPath]);
    await vi.advanceTimersByTimeAsync(0);
    component.selectTargetPreset(DESTINATION_PRESETS[0]);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const text =
      (
        fixture.nativeElement.querySelector(
          '.video-target-panel',
        ) as HTMLElement
      )?.textContent ?? '';
    expect(text).toContain('Target result');
    expect(text).toContain('8.5 MB of 9.5 MB target · 1480 kbps');
    expect(text).toContain('Target met');
  });

  it('renders no target report when the result has no details', async () => {
    const inputPath = '/tmp/in/clip.mov';
    const outputPath = '/tmp/in/clip_converted.mp4';

    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-nodetails',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('job-nodetails', inputPath, outputPath),
    );

    component.onPathsSelected([inputPath]);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(
      fixture.nativeElement.querySelector('.video-target-panel'),
    ).toBeNull();
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Convertir');
    expect(title).toContain('video');

    expect(
      element.querySelector('#video-convert-quality option[value="high"]')
        ?.textContent,
    ).toContain('Alta');
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir vídeos');
    expect(
      element.querySelector('label[for="video-convert-target"]')?.textContent,
    ).toContain('Tamaño objetivo (MB)');
    expect(
      element.querySelector('.target-presets')?.getAttribute('aria-label'),
    ).toContain('Preajustes de destino');
  });
});
