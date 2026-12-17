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

import { ImageUpscale } from './image-upscale';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { PreferencesService } from '../../services/preferences.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResultItem,
  JobResult,
  JobStatusResponse,
  PlanJobResponse,
  ToolchainStatus,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('ImageUpscale', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<ImageUpscale>;
  let component: ImageUpscale;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function readyToolchain(
    overrides: Partial<ToolchainStatus> = {},
  ): ToolchainStatus {
    return {
      success: true,
      message: 'ok',
      ready: true,
      installing: false,
      percent: 100,
      storageDir: '/home/user/.local/share/fileforge/toolchain',
      components: [
        {
          id: 'upscale',
          label: 'Upscale engine',
          ready: true,
          required: false,
          detail: 'Local upscale engine',
        },
        {
          id: 'upscale-model',
          label: 'Photo upscale model',
          ready: true,
          required: false,
          standard: true,
          detail: 'Local photo upscale model',
        },
        {
          id: 'upscale-anime-model',
          label: 'Illustration upscale model',
          ready: true,
          required: false,
          standard: true,
          detail: 'Local illustration upscale model',
        },
      ],
      model: 'small',
      ocrLanguages: [],
      ...overrides,
    };
  }

  function missingToolchain(
    overrides: Partial<ToolchainStatus> = {},
  ): ToolchainStatus {
    return readyToolchain({
      ready: false,
      components: [
        {
          id: 'upscale',
          label: 'Upscale engine',
          ready: false,
          required: false,
          detail: 'The upscale engine is not installed. Run Install / repair.',
        },
        {
          id: 'upscale-model',
          label: 'Photo upscale model',
          ready: false,
          required: false,
          standard: true,
          detail:
            'The photo upscale model is not installed. Run Install / repair to download it.',
        },
        {
          id: 'upscale-anime-model',
          label: 'Illustration upscale model',
          ready: false,
          required: false,
          standard: true,
          detail:
            'The illustration upscale model is not installed. Run Install / repair to download it.',
        },
      ],
      ...overrides,
    });
  }

  function fileInfo(path: string, sizeBytes = 2048): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: name.split('.').pop() ?? '',
      sizeBytes,
      kind: 'image',
      width: 640,
      height: 480,
      exists: true,
    };
  }

  function inputEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function lastPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const scale = Number(request.options['scale'] ?? 2);
    return {
      success: true,
      message: 'Ready to upscale 1 image 2x.',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, `_${scale}x.png`),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function status(
    jobId: string,
    jobStatus: JobResult['status'],
    items: JobResultItem[],
  ): JobStatusResponse {
    return {
      success: true,
      message: jobStatus,
      found: true,
      result: {
        jobId,
        success: jobStatus === 'success',
        message: jobStatus,
        toolId: 'tool.image.upscale',
        status: jobStatus,
        progress: {
          current: items.length,
          total: items.length || 1,
          stage: jobStatus,
          message: jobStatus,
        },
        items,
        startedAt: 1,
        endedAt: jobStatus === 'running' ? undefined : 2,
      },
    };
  }

  function create(status: ToolchainStatus = readyToolchain()): void {
    wailsSpy.getToolchainStatus.mockResolvedValue(status);
    fixture = TestBed.createComponent(ImageUpscale);
    component = fixture.componentInstance;
    detectChanges(fixture);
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

    wailsSpy.getToolchainStatus.mockResolvedValue(readyToolchain());
    wailsSpy.getToolchainInstallState.mockResolvedValue(readyToolchain());
    wailsSpy.startToolchainInstall.mockResolvedValue(missingToolchain());
    wailsSpy.cancelToolchainInstall.mockResolvedValue(missingToolchain());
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
      jobId: 'upscale-job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockImplementation((jobId: string) =>
      Promise.resolve(status(jobId, 'running', [])),
    );
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancel requested',
      jobId: 'upscale-job-1',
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
      imports: [ImageUpscale],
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

  it('plans with the default general 2x options', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packReady()).toBe(true);
    expect(component.packBadge()).toBe('Pack ready');

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = lastPlanRequest();
    expect(request.toolId).toBe('tool.image.upscale');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      scale: 2,
      model: 'general',
      tileSize: 128,
      format: 'png',
    });
    expect(component.canRun()).toBe(true);
    expect(fixture.nativeElement.textContent).toContain(
      'One download, then offline',
    );
  });

  it('blocks plan and run when the pack is missing and links to Settings', async () => {
    create(missingToolchain());
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packReady()).toBe(false);
    expect(component.packBanner()?.title).toBe(
      'The upscale pack is not installed.',
    );
    expect(component.packBanner()?.detail).toContain('about 73 MB');

    const link = query<HTMLAnchorElement>('.pack-settings');
    expect(link?.getAttribute('href')).toBe('/settings');

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe(
      'The upscale engine or the selected model is not installed. Use Install upscale pack above.',
    );
    expect(query<HTMLButtonElement>('.action-primary')?.disabled).toBe(true);
  });

  it('uses the bundled illustration model without a user file', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onModelChange(inputEvent('anime'));
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.modelReady()).toBe(true);
    expect(component.packBanner()).toBeNull();
    expect(fixture.nativeElement.textContent).toContain(
      'The illustration model is included in the pack.',
    );

    component.onPathsSelected(['/tmp/in/art.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    const request = lastPlanRequest();
    expect(request.options['model']).toBe('anime');
    expect(request.options['modelPath']).toBeUndefined();
    expect(component.canRun()).toBe(true);
  });

  it('reports a missing illustration model only when no override is set', async () => {
    const status = readyToolchain({
      components: [
        {
          id: 'upscale',
          label: 'Upscale engine',
          ready: true,
          required: false,
          standard: true,
          detail: 'Local upscale engine',
        },
        {
          id: 'upscale-anime-model',
          label: 'Illustration upscale model',
          ready: false,
          required: false,
          standard: true,
          detail:
            'The illustration upscale model is not installed. Run Install / repair to download it.',
        },
      ],
    });
    create(status);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onModelChange(inputEvent('anime'));
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.modelReady()).toBe(false);
    expect(component.packBanner()?.title).toBe(
      'The upscale pack needs repair.',
    );

    component.onPathsSelected(['/tmp/in/art.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(component.actionHelper()).toBe(
      'The illustration model is missing. Use Install upscale pack above.',
    );

    // A custom override is an advanced option: it satisfies the choice even
    // when the managed illustration model is missing.
    TestBed.inject(PreferencesService).setUpscaleAnimeModelPath(
      '/models/anime.onnx',
    );
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.modelReady()).toBe(true);
    expect(component.packBanner()).toBeNull();
  });

  it('sends the anime model path and quality for JPEG output', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    TestBed.inject(PreferencesService).setUpscaleAnimeModelPath(
      '/models/anime.onnx',
    );

    component.onModelChange(inputEvent('anime'));
    component.onFormatChange(inputEvent('jpeg'));
    component.onQualityInput(inputEvent('85'));
    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    const request = lastPlanRequest();
    expect(request.options).toEqual({
      scale: 2,
      model: 'anime',
      tileSize: 128,
      format: 'jpeg',
      quality: 85,
      modelPath: '/models/anime.onnx',
    });
  });

  it('offers the inline install, shows progress and re-plans afterwards', async () => {
    const missing = missingToolchain();
    const installing = missingToolchain({
      installing: true,
      percent: 12,
      phase: 'onnx',
      detail: 'Installing the shared ONNX engine…',
    });

    wailsSpy.getToolchainStatus.mockResolvedValue(missing);
    wailsSpy.startToolchainInstall.mockResolvedValue(installing);
    fixture = TestBed.createComponent(ImageUpscale);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packReady()).toBe(false);

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.planJob).not.toHaveBeenCalled();

    const install = query<HTMLButtonElement>('.pack-install');
    expect(install?.textContent).toContain(
      'Install upscale pack (about 22.5 MB of models)',
    );

    // The install finishes shortly after it starts.
    wailsSpy.getToolchainStatus.mockResolvedValue(readyToolchain());
    wailsSpy.getToolchainInstallState.mockResolvedValue(readyToolchain());

    install?.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.startToolchainInstall).toHaveBeenCalled();
    expect(component.packInstalling()).toBe(true);
    expect(component.packPercent()).toBe(12);
    expect(fixture.nativeElement.textContent).toContain(
      'Installing the shared ONNX engine…',
    );
    expect(query<HTMLButtonElement>('.pack-cancel')).not.toBeNull();

    // The service polls the installer, then the page re-plans.
    await vi.advanceTimersByTimeAsync(1500);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(500);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packInstalling()).toBe(false);
    expect(component.packReady()).toBe(true);
    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    expect(query<HTMLButtonElement>('.pack-install')).toBeNull();
  });

  it('cancels the inline install', async () => {
    const missing = missingToolchain();
    const installing = missingToolchain({
      installing: true,
      percent: 40,
      phase: 'upscale',
    });

    wailsSpy.getToolchainStatus.mockResolvedValue(missing);
    wailsSpy.startToolchainInstall.mockResolvedValue(installing);
    wailsSpy.cancelToolchainInstall.mockResolvedValue(
      missingToolchain({ installing: true, cancelling: true }),
    );

    fixture = TestBed.createComponent(ImageUpscale);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    query<HTMLButtonElement>('.pack-install')?.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const cancel = query<HTMLButtonElement>('.pack-cancel');
    expect(cancel).not.toBeNull();
    cancel?.click();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.cancelToolchainInstall).toHaveBeenCalled();

    // Settle the background poll so the test leaves no pending timers.
    wailsSpy.getToolchainInstallState.mockResolvedValue(missingToolchain());
    await vi.advanceTimersByTimeAsync(1500);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(500);
    await vi.advanceTimersByTimeAsync(0);
  });

  it('sends batch mode and rejects unsupported files', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected([
      '/tmp/in/a.png',
      '/tmp/in/b.jpg',
      '/tmp/in/c.heic',
    ]);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = lastPlanRequest();
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/in/a.png', '/tmp/in/b.jpg']);
    expect(component.notice()?.text).toBe(
      "1 file wasn't added. HEIC isn't supported.",
    );
    expect(component.primaryLabel()).toBe('Upscale 2 images');
  });

  it('runs, observes and reports the processed summary', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const completed = status('upscale-job-1', 'success', [
      {
        inputPath: '/tmp/in/photo.png',
        outputPath: '/tmp/in/photo_2x.png',
        outputs: ['/tmp/in/photo_2x.png'],
        success: true,
        message: '2x upscale, 1280×960',
      },
    ]);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    expect(component.isPolling()).toBe(true);

    jobStateSubject.next(completed.result!);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.jobResult()?.status).toBe('success');
    expect(component.isPolling()).toBe(false);
    expect(fixture.nativeElement.textContent).toContain('2x upscale, 1280×960');
  });

  it('consumes queued drop intake paths on init', async () => {
    TestBed.inject(DropIntakeService).queue('/image-upscale', [
      '/tmp/queued-one.png',
    ]);

    create();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/queued-one.png']);
    expect(wailsSpy.planJob).toHaveBeenCalled();
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Ampliar');
    expect(element.querySelector('.action-primary')?.textContent).toContain(
      'Ampliar imagen',
    );
    expect(element.textContent).toContain('Solo local');
  });
});
