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
import { provideRouter } from '@angular/router';
import { EMPTY, Subject } from 'rxjs';

import { VideoAnonymize } from './video-anonymize';
import { I18nService } from '../../services/i18n.service';
import { toolOptionsStorageKey } from '../../services/preferences.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  PlanJobResponse,
  ToolchainInstallEvent,
  ToolchainStatus,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('VideoAnonymize', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<VideoAnonymize>;
  let component: VideoAnonymize;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function toolchain(ready: boolean): ToolchainStatus {
    return {
      success: true,
      message: 'ok',
      ready,
      installing: false,
      percent: ready ? 100 : 0,
      storageDir: '/home/user/.local/share/fileforge/toolchain',
      components: [
        {
          id: 'anonymize',
          label: 'Face detection engine',
          ready,
          required: false,
          standard: true,
          detail: ready
            ? 'Local face detection engine'
            : 'The face detection engine is not installed. Run Install / repair.',
        },
        {
          id: 'anonymize-model',
          label: 'Face detection model',
          ready,
          required: false,
          standard: true,
          detail: ready
            ? 'Local face detection model'
            : 'The face detection model is not installed. Run Install / repair.',
        },
      ],
      model: 'medium',
      ocrLanguages: [],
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
      kind: 'video',
      width: 1920,
      height: 1080,
      durationSeconds: 5,
      exists: true,
    };
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'Ready to anonymize faces in 1 video.',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_anon.mp4'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function create(status: ToolchainStatus = toolchain(true)): void {
    wailsSpy.getToolchainStatus.mockResolvedValue(status);
    fixture = TestBed.createComponent(VideoAnonymize);
    component = fixture.componentInstance;
    detectChanges(fixture);
  }

  function inputEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function componentStatus(
    engineReady: boolean,
    modelReady: boolean,
  ): ToolchainStatus {
    const status = toolchain(engineReady && modelReady);
    status.ready = engineReady && modelReady;
    status.components = status.components.map((component) => ({
      ...component,
      ready:
        component.id === 'anonymize' ? engineReady : modelReady,
    }));
    return status;
  }

  function storedValues(): Record<string, unknown> {
    const raw = localStorage.getItem(
      toolOptionsStorageKey('tool.video.anonymize'),
    );
    if (!raw) {
      return {};
    }
    return (JSON.parse(raw) as { values?: Record<string, unknown> }).values ?? {};
  }

  function runAgainRequest(
    options: Record<string, unknown> = {},
  ): JobRequest {
    return {
      toolId: 'tool.video.anonymize',
      mode: 'single',
      inputPaths: ['/tmp/in/clip.mp4'],
      outputDir: '',
      options,
    };
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();

    wailsSpy = {
      getToolchainStatus: vi.fn().mockName('Wails.getToolchainStatus'),
      getToolchainInstallState: vi
        .fn()
        .mockName('Wails.getToolchainInstallState'),
      startToolchainInstall: vi.fn().mockName('Wails.startToolchainInstall'),
      cancelToolchainInstall: vi.fn().mockName('Wails.cancelToolchainInstall'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
      getThumbnail: vi.fn().mockName('Wails.getThumbnail'),
      planJob: vi.fn().mockName('Wails.planJob'),
      runJob: vi.fn().mockName('Wails.runJob'),
      getJobStatus: vi.fn().mockName('Wails.getJobStatus'),
      cancelJob: vi.fn().mockName('Wails.cancelJob'),
      openDirectoryDialog: vi.fn().mockName('Wails.openDirectoryDialog'),
      openMultipleFilesDialog: vi
        .fn()
        .mockName('Wails.openMultipleFilesDialog'),
      openPath: vi.fn().mockName('Wails.openPath'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
      verifyJob: vi.fn().mockName('Wails.verifyJob'),
    } as unknown as MockedObject<Wails>;
    (
      wailsSpy as unknown as {
        jobProgress$: unknown;
      }
    ).jobProgress$ = EMPTY;
    (
      wailsSpy as unknown as {
        toolchainInstall$: unknown;
      }
    ).toolchainInstall$ = EMPTY;
    jobStateSubject = new Subject<JobResult>();
    (
      wailsSpy as unknown as {
        jobState$: unknown;
      }
    ).jobState$ = jobStateSubject.asObservable();

    wailsSpy.getToolchainStatus.mockResolvedValue(toolchain(true));
    wailsSpy.getToolchainInstallState.mockResolvedValue(toolchain(true));
    wailsSpy.startToolchainInstall.mockResolvedValue(toolchain(false));
    wailsSpy.cancelToolchainInstall.mockResolvedValue(toolchain(false));
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map((path) => fileInfo(path)),
      }),
    );
    wailsSpy.getThumbnail.mockResolvedValue(null);
    wailsSpy.planJob.mockImplementation((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'video-anon-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue({
      success: true,
      message: 'running',
      found: true,
      result: {
        jobId: 'video-anon-1',
        success: false,
        message: 'running',
        toolId: 'tool.video.anonymize',
        status: 'running',
        progress: {
          current: 0,
          total: 1,
          stage: 'running',
          message: 'running',
        },
        items: [],
        startedAt: 1,
      },
    });
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancel requested',
      jobId: 'video-anon-1',
    });
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    wailsSpy.openPath.mockResolvedValue({ success: true, message: '' });
    wailsSpy.revealInFolder.mockResolvedValue({ success: true, message: '' });
    wailsSpy.verifyJob.mockResolvedValue({
      success: false,
      message: 'unavailable',
      outputs: [],
    });

    await TestBed.configureTestingModule({
      imports: [VideoAnonymize],
      providers: [provideRouter([]), { provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
  });

  afterEach(() => {
    fixture?.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('plans with the default frame step and blur options', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onPathsSelected(['/tmp/in/clip.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.video.anonymize');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      frameStep: 3,
      method: 'blur',
      strength: 50,
      scoreThreshold: 0.6,
      expand: 0.15,
    });
    expect(component.canRun()).toBe(true);
  });

  it('states that detection runs every N frames', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain(
      'Detection runs every 3 frames',
    );

    component.onFrameStepChange({ target: { value: '5' } } as unknown as Event);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain(
      'Detection runs every 5 frames',
    );
  });

  it('keeps the threat sentence visible next to the verdict', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onPathsSelected(['/tmp/in/clip.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    jobStateSubject.next({
      jobId: 'video-anon-1',
      success: true,
      message: 'done',
      toolId: 'tool.video.anonymize',
      status: 'success',
      progress: { current: 100, total: 100, stage: 'success', message: 'done' },
      items: [
        {
          inputPath: '/tmp/in/clip.mp4',
          outputPath: '/tmp/in/clip_anon.mp4',
          outputs: ['/tmp/in/clip_anon.mp4'],
          outputCount: 1,
          success: true,
          message: '150 frames, 50 sampled, 2 faces, 5.0 s',
          details: {
            frames: 150,
            sampledFrames: 50,
            faces: 2,
            durationSeconds: 5,
          },
        },
      ],
      startedAt: 1,
      endedAt: 2,
    });
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(query<HTMLElement>('.verdict-panel')?.textContent).toContain(
      'Detection runs every 3 frames',
    );
    expect(query<HTMLElement>('.verdict-panel')?.textContent).toContain(
      'reduces the chance of recognition',
    );
  });

  it('blocks plan and run when the pack is missing', async () => {
    create(toolchain(false));
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packReady()).toBe(false);
    component.onPathsSelected(['/tmp/in/clip.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(component.canRun()).toBe(false);
  });

  it('localizes the sampling sentence into Spanish', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain(
      'La detección se ejecuta cada 3 fotogramas',
    );
  });

  it('normalizes remembered options and keeps valid boundaries', async () => {
    localStorage.setItem(
      toolOptionsStorageKey('tool.video.anonymize'),
      JSON.stringify({
        schemaVersion: 1,
        values: {
          frameStep: '5',
          method: 'mosaic',
          strength: '42.6',
          scoreThreshold: '0.75',
          expand: '0.25',
        },
      }),
    );

    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.frameStep()).toBe(5);
    expect(component.method()).toBe('mosaic');
    expect(component.strength()).toBe(43);
    expect(component.scoreThreshold()).toBe(0.75);
    expect(component.expand()).toBe(0.25);
    expect(component.strengthLabel()).toBe('43');
    expect(component.thresholdLabel()).toBe('0.75');
    expect(component.expandLabel()).toBe('25%');
    expect(component.optionsValid()).toBe(true);
  });

  it('accepts the lowest and highest normalized option boundaries', async () => {
    localStorage.setItem(
      toolOptionsStorageKey('tool.video.anonymize'),
      JSON.stringify({
        schemaVersion: 1,
        values: {
          frameStep: 10,
          method: 'blur',
          strength: 1,
          scoreThreshold: 0.1,
          expand: 0,
        },
      }),
    );

    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.frameStep()).toBe(10);
    expect(component.strength()).toBe(1);
    expect(component.scoreThreshold()).toBe(0.1);
    expect(component.expand()).toBe(0);

    fixture.destroy();
    localStorage.setItem(
      toolOptionsStorageKey('tool.video.anonymize'),
      JSON.stringify({
        schemaVersion: 1,
        values: {
          frameStep: 2,
          method: 'mosaic',
          strength: 100,
          scoreThreshold: 0.99,
          expand: 0.5,
        },
      }),
    );

    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.frameStep()).toBe(2);
    expect(component.method()).toBe('mosaic');
    expect(component.strength()).toBe(100);
    expect(component.scoreThreshold()).toBe(0.99);
    expect(component.expand()).toBe(0.5);
  });

  it('falls back to defaults for out-of-range remembered options', async () => {
    localStorage.setItem(
      toolOptionsStorageKey('tool.video.anonymize'),
      JSON.stringify({
        schemaVersion: 1,
        values: {
          frameStep: 7,
          method: 'pixelate',
          strength: 500,
          scoreThreshold: 1.5,
          expand: 0.9,
        },
      }),
    );

    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.frameStep()).toBe(3);
    expect(component.method()).toBe('blur');
    expect(component.strength()).toBe(50);
    expect(component.scoreThreshold()).toBe(0.6);
    expect(component.expand()).toBe(0.15);
  });

  it('falls back to defaults for below-range and non-numeric options', async () => {
    localStorage.setItem(
      toolOptionsStorageKey('tool.video.anonymize'),
      JSON.stringify({
        schemaVersion: 1,
        values: {
          frameStep: 'not-a-step',
          method: 42,
          strength: 0,
          scoreThreshold: 0.01,
          expand: -0.1,
        },
      }),
    );

    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.frameStep()).toBe(3);
    expect(component.method()).toBe('blur');
    expect(component.strength()).toBe(50);
    expect(component.scoreThreshold()).toBe(0.6);
    expect(component.expand()).toBe(0.15);
  });

  it('applies and clamps valid run-again options', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    const request = runAgainRequest({
      frameStep: 5,
      method: 'mosaic',
      strength: 250,
      scoreThreshold: 0.01,
      expand: 0.9,
    });
    component.onRunAgainStarted({
      jobId: 'video-anon-again-1',
      request,
      plan: planResponse(request),
    });
    await vi.advanceTimersByTimeAsync(0);

    expect(component.frameStep()).toBe(5);
    expect(component.method()).toBe('mosaic');
    expect(component.strength()).toBe(100);
    expect(component.scoreThreshold()).toBe(0.1);
    expect(component.expand()).toBe(0.5);
  });

  it('ignores malformed or missing run-again options', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    const malformed = runAgainRequest({
      frameStep: 'nope',
      method: 'pixelate',
      strength: 'abc',
      scoreThreshold: 0,
      expand: -1,
    });
    component.onRunAgainStarted({
      jobId: 'video-anon-again-2',
      request: malformed,
      plan: planResponse(malformed),
    });
    await vi.advanceTimersByTimeAsync(0);

    expect(component.frameStep()).toBe(3);
    expect(component.method()).toBe('blur');
    expect(component.strength()).toBe(50);
    expect(component.scoreThreshold()).toBe(0.6);
    expect(component.expand()).toBe(0.15);

    const missing = runAgainRequest();
    (missing as unknown as { options: unknown }).options = null;
    component.onRunAgainStarted({
      jobId: 'video-anon-again-3',
      request: missing,
      plan: planResponse(missing),
    });
    await vi.advanceTimersByTimeAsync(0);

    expect(component.frameStep()).toBe(3);
    expect(component.method()).toBe('blur');
    expect(component.strength()).toBe(50);
    expect(component.scoreThreshold()).toBe(0.6);
    expect(component.expand()).toBe(0.15);
  });

  it('distinguishes partial packs and reports a missing pack', async () => {
    create(componentStatus(true, false));
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.engineReady()).toBe(true);
    expect(component.modelReady()).toBe(false);
    expect(component.packReady()).toBe(false);
    expect(component.packBadge()).toBe('Pack missing');
    expect(component.packBanner()?.title).toBe(
      'The face detection pack needs repair.',
    );
    expect(query<HTMLElement>('.pack-banner')?.textContent).toContain(
      'needs repair',
    );

    wailsSpy.getToolchainStatus.mockResolvedValue(componentStatus(false, true));
    await component.refreshToolchain();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(component.engineReady()).toBe(false);
    expect(component.modelReady()).toBe(true);
    expect(component.packBanner()?.title).toBe(
      'The face detection pack needs repair.',
    );

    wailsSpy.getToolchainStatus.mockResolvedValue(toolchain(false));
    await component.refreshToolchain();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(component.packReady()).toBe(false);
    expect(component.packBanner()?.title).toBe(
      'The face detection pack is not installed.',
    );
    expect(component.helper()).toBe('Add one video.');
  });

  it('reports a failed toolchain check instead of a missing pack banner', async () => {
    wailsSpy.getToolchainStatus.mockRejectedValueOnce(new Error('offline'));
    fixture = TestBed.createComponent(VideoAnonymize);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.toolchainState()).toBe('error');
    expect(component.packReady()).toBe(false);
    expect(component.packBadge()).toBe('Pack missing');
    expect(component.packBanner()?.title).toBe(
      'The face detection pack could not be checked.',
    );
  });

  it('installs a missing pack with the status model and languages', async () => {
    const status = toolchain(false);
    status.model = 'small';
    status.ocrLanguages = ['eng'];
    create(status);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    await component.installPack();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.startToolchainInstall).toHaveBeenCalledWith({
      model: 'small',
      ocrLanguages: ['eng'],
    });
  });

  it('uses default install options when the status has none', async () => {
    const status = toolchain(false);
    status.model = '';
    status.ocrLanguages = [];
    create(status);
    await vi.advanceTimersByTimeAsync(0);

    await component.installPack();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.startToolchainInstall).toHaveBeenCalledWith({
      model: 'medium',
      ocrLanguages: ['eng', 'spa'],
    });
  });

  it('shows pack progress, guards concurrent installs and cancels', async () => {
    const installing = toolchain(false);
    installing.installing = true;
    installing.percent = 42.6;
    installing.detail = 'Downloading face pack';
    create(installing);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packInstalling()).toBe(true);
    expect(component.packPercent()).toBe(43);
    expect(component.packMessage()).toBe('Downloading face pack');
    expect(query<HTMLElement>('.pack-progress')?.textContent).toContain(
      'Downloading face pack',
    );

    await component.installPack();
    expect(wailsSpy.startToolchainInstall).not.toHaveBeenCalled();

    wailsSpy.cancelToolchainInstall.mockResolvedValue({
      ...installing,
      installing: false,
      percent: 0,
    });
    await component.cancelPackInstall();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.cancelToolchainInstall).toHaveBeenCalledTimes(1);
  });

  it('uses install progress events while a pack installs', async () => {
    const events = new Subject<ToolchainInstallEvent>();
    (
      wailsSpy as unknown as {
        toolchainInstall$: unknown;
      }
    ).toolchainInstall$ = events.asObservable();
    const installing = toolchain(false);
    installing.installing = true;
    installing.percent = 42.6;
    installing.detail = 'Status detail';
    create(installing);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packPercent()).toBe(43);

    events.next({
      phase: 'download',
      percent: 150.4,
      message: 'Halfway',
    });
    detectChanges(fixture);
    expect(component.packPercent()).toBe(100);
    expect(component.packMessage()).toBe('Halfway');

    events.next({
      phase: 'done',
      percent: 10,
      message: 'Done',
      done: true,
    });
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(component.packPercent()).toBe(43);
    expect(component.packMessage()).toBe('Done');
  });

  it('clamps option inputs, ignores invalid values and handles destination', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.primaryLabel()).toBe('Anonymize video');
    expect(component.helper()).toBe('Add one video.');
    expect(component.destinationLabel()).toBe('Next to the video');
    expect(component.isDefaultDestination()).toBe(true);
    expect(component.optionsValid()).toBe(true);

    component.onFrameStepChange(inputEvent('4'));
    expect(component.frameStep()).toBe(3);

    component.onStrengthInput(inputEvent('0'));
    expect(component.strength()).toBe(1);
    component.onStrengthInput(inputEvent('250'));
    expect(component.strength()).toBe(100);
    component.onStrengthInput(inputEvent('abc'));
    expect(component.strength()).toBe(100);

    component.onThresholdInput(inputEvent('0'));
    expect(component.scoreThreshold()).toBe(0.1);
    component.onThresholdInput(inputEvent('2'));
    expect(component.scoreThreshold()).toBe(0.99);
    component.onThresholdInput(inputEvent('abc'));
    expect(component.scoreThreshold()).toBe(0.99);

    component.onExpandInput(inputEvent('-1'));
    expect(component.expand()).toBe(0);
    component.onExpandInput(inputEvent('1'));
    expect(component.expand()).toBe(0.5);
    component.onExpandInput(inputEvent('abc'));
    expect(component.expand()).toBe(0.5);

    expect(component.strengthLabel()).toBe('100');
    expect(component.thresholdLabel()).toBe('0.99');
    expect(component.expandLabel()).toBe('50%');
    expect(component.optionsValid()).toBe(true);

    wailsSpy.openDirectoryDialog.mockResolvedValue('  /tmp/out  ');
    await component.chooseOutputFolder();
    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.destinationLabel()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);

    component.useOriginalFolders();
    expect(component.outputDir()).toBe('');
    expect(component.destinationLabel()).toBe('Next to the video');
    component.useOriginalFolders();
    expect(component.outputDir()).toBe('');

    wailsSpy.openDirectoryDialog.mockResolvedValue('   ');
    await component.chooseOutputFolder();
    expect(component.outputDir()).toBe('');

    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    await component.chooseFile();
    expect(component.selectedPaths()).toEqual([]);

    wailsSpy.openMultipleFilesDialog.mockResolvedValue([
      '/tmp/in/a.mp4',
      '/tmp/in/b.mkv',
    ]);
    await component.chooseFile();
    expect(component.selectedPaths()).toEqual(['/tmp/in/b.mkv']);
    expect(component.primaryLabel()).toBe('Anonymize 1 video');
    expect(component.helper()).toBe('');

    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      frameStep: 3,
      method: 'blur',
      strength: 100,
      scoreThreshold: 0.99,
      expand: 0.5,
    });
  });

  it('keeps one video per run and reports unsupported extensions', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onPathsSelected(['/tmp/in/a.mp4', '/tmp/in/b.mkv']);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.selectedPaths()).toEqual(['/tmp/in/b.mkv']);

    component.onPathsSelected(['/tmp/in/notes.txt']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.selectedPaths()).toEqual(['/tmp/in/b.mkv']);
    expect(component.notice()?.text).toContain("TXT isn't supported.");
    expect(component.notice()?.text).toContain("1 file wasn't added.");
    expect(component.notice()?.text).toContain(
      'Process one video at a time',
    );
  });

  it('blocks planning when planJob returns a conflict', async () => {
    wailsSpy.planJob.mockResolvedValue({
      success: false,
      message: 'Video too long',
      outputs: [],
      effectiveOptions: {},
      warnings: [],
    });
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onPathsSelected(['/tmp/in/clip.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    expect(component.plan()?.success).toBe(false);
    expect(component.planError()?.message).toBe('Video too long');
    expect(component.planBlocked()).toBe(true);
    expect(component.canRun()).toBe(false);
  });

  it('reports a planJob rejection with the fallback message', async () => {
    wailsSpy.planJob.mockRejectedValue(new Error('ipc failed'));
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/clip.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.planError()?.message).toBe(
      'The output could not be planned.',
    );
    expect(component.planBlocked()).toBe(true);
  });

  it('runs with current options, saves them and reports cancel failures', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onPathsSelected(['/tmp/in/clip.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.primaryLabel()).toBe('Anonymize 1 video');

    component.setMethod('mosaic');
    component.onFrameStepChange(inputEvent('5'));
    component.onStrengthInput(inputEvent('80'));
    component.onThresholdInput(inputEvent('0.75'));
    component.onExpandInput(inputEvent('0.25'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      frameStep: 5,
      method: 'mosaic',
      strength: 80,
      scoreThreshold: 0.75,
      expand: 0.25,
    });
    expect(component.isPolling()).toBe(true);
    expect(component.activeJobId()).toBe('video-anon-1');
    expect(component.primaryLabel()).toBe('Anonymizing…');
    expect(storedValues()).toEqual({
      frameStep: 5,
      method: 'mosaic',
      strength: 80,
      scoreThreshold: 0.75,
      expand: 0.25,
    });

    wailsSpy.cancelJob.mockResolvedValue({
      success: false,
      message: '',
      jobId: 'video-anon-1',
    });
    await component.cancel();
    expect(component.actionMessage()).toBe(
      'The job could not be cancelled.',
    );
  });

  it('reports run failures from responses and rejections', async () => {
    wailsSpy.runJob.mockResolvedValueOnce({
      success: false,
      message: 'Disk full',
      jobId: '',
      status: 'failed',
    });
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/clip.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(component.jobError()?.message).toBe('Disk full');
    expect(component.isSubmitting()).toBe(false);
    expect(component.isPolling()).toBe(false);
    expect(component.canRun()).toBe(true);

    wailsSpy.runJob.mockRejectedValueOnce(new Error('ipc failed'));
    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(component.jobError()?.message).toBe(
      'The anonymisation could not start.',
    );
    expect(wailsSpy.runJob).toHaveBeenCalledTimes(2);
  });

  it('reports open and reveal failures', async () => {
    wailsSpy.openPath.mockResolvedValue({ success: false, message: '' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: false,
      message: 'No folder',
    });
    create();
    await vi.advanceTimersByTimeAsync(0);

    await component.onOpen('/tmp/out.mp4');
    expect(component.actionMessage()).toBe('The file could not be opened.');

    await component.onReveal('/tmp/out.mp4');
    expect(component.actionMessage()).toBe('No folder');
  });
});
