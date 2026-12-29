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

import { ImageRestore } from './image-restore';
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

describe('ImageRestore', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<ImageRestore>;
  let component: ImageRestore;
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
          id: 'restore',
          label: 'Face restoration engine',
          ready: true,
          required: false,
          standard: true,
          detail: 'Local face restoration engine',
        },
        {
          id: 'restore-model',
          label: 'Face restoration model',
          ready: true,
          required: false,
          standard: true,
          detail: 'Local face restoration model',
        },
        {
          id: 'anonymize-model',
          label: 'Face detection model',
          ready: true,
          required: false,
          standard: true,
          detail: 'Local face detection model',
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
          id: 'restore',
          label: 'Face restoration engine',
          ready: false,
          required: false,
          standard: true,
          detail: 'The local ONNX engine is not installed. Run Install / repair.',
        },
        {
          id: 'restore-model',
          label: 'Face restoration model',
          ready: false,
          required: false,
          standard: true,
          detail:
            'The face restoration model is not installed. Run Install / repair to download it.',
        },
        {
          id: 'anonymize-model',
          label: 'Face detection model',
          ready: true,
          required: false,
          standard: true,
          detail: 'Local face detection model',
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
    return {
      success: true,
      message: 'Ready to restore faces in 1 image.',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_restored$&'),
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
        toolId: 'tool.image.restore',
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
    fixture = TestBed.createComponent(ImageRestore);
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
      jobId: 'restore-job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockImplementation((jobId: string) =>
      Promise.resolve(status(jobId, 'running', [])),
    );
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancel requested',
      jobId: 'restore-job-1',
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
      imports: [ImageRestore],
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

  it('plans with the default 70 percent blend', async () => {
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
    expect(request.toolId).toBe('tool.image.restore');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({ blendPercent: 70 });
    expect(component.canRun()).toBe(true);
    expect(fixture.nativeElement.textContent).toContain(
      'Generative reconstruction',
    );
    expect(fixture.nativeElement.textContent).toContain('One download, then offline');
  });

  it('blocks plan and run when the pack is missing and links to Settings', async () => {
    create(missingToolchain());
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packReady()).toBe(false);
    expect(component.packBanner()?.title).toBe(
      'The face restoration pack needs repair.',
    );
    expect(component.packBanner()?.detail).toContain('about 148 MB');

    const link = query<HTMLAnchorElement>('.pack-settings');
    expect(link?.getAttribute('href')).toBe('/settings');

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(component.canRun()).toBe(false);
    expect(component.helper()).toBe(
      'The face restoration engine or models are not installed. Use Install restoration pack above.',
    );
    expect(query<HTMLButtonElement>('.action-primary')?.disabled).toBe(true);
  });

  it('updates the blend option from the slider and the number input', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    const slider = query<HTMLInputElement>('#image-restore-blend');
    const number = query<HTMLInputElement>('#image-restore-blend-number');
    expect(slider?.value).toBe('70');
    expect(number?.value).toBe('70');

    component.onBlendInput(inputEvent('45'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.blendLabel()).toBe('45%');
    expect(lastPlanRequest().options).toEqual({ blendPercent: 45 });

    component.onBlendInput(inputEvent('150'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(component.blend()).toBe(100);
    expect(lastPlanRequest().options).toEqual({ blendPercent: 100 });
  });

  it('rejects unsupported files and sends batch mode', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected([
      '/tmp/in/a.png',
      '/tmp/in/b.jpg',
      '/tmp/in/c.gif',
      '/tmp/in/d.heic',
    ]);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = lastPlanRequest();
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/in/a.png', '/tmp/in/b.jpg']);
    expect(component.notice()?.text).toBe(
      "2 files weren't added. GIF and HEIC aren't supported.",
    );
    expect(component.primaryLabel()).toBe('Restore 2 photos');
  });

  it('offers the inline install, shows progress and re-plans afterwards', async () => {
    const missing = missingToolchain();
    const installing = missingToolchain({
      installing: true,
      percent: 12,
      phase: 'restore',
      detail: 'Downloading the face restoration model…',
    });

    wailsSpy.getToolchainStatus.mockResolvedValue(missing);
    wailsSpy.startToolchainInstall.mockResolvedValue(installing);
    fixture = TestBed.createComponent(ImageRestore);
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
      'Install restoration pack (about 148 MB model)',
    );

    wailsSpy.getToolchainStatus.mockResolvedValue(readyToolchain());
    wailsSpy.getToolchainInstallState.mockResolvedValue(readyToolchain());

    install?.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.startToolchainInstall).toHaveBeenCalled();
    expect(component.packInstalling()).toBe(true);
    expect(component.packPercent()).toBe(12);
    expect(fixture.nativeElement.textContent).toContain(
      'Downloading the face restoration model…',
    );
    expect(query<HTMLButtonElement>('.pack-cancel')).not.toBeNull();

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
      phase: 'restore',
    });

    wailsSpy.getToolchainStatus.mockResolvedValue(missing);
    wailsSpy.startToolchainInstall.mockResolvedValue(installing);
    wailsSpy.cancelToolchainInstall.mockResolvedValue(
      missingToolchain({ installing: true, cancelling: true }),
    );

    fixture = TestBed.createComponent(ImageRestore);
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

    wailsSpy.getToolchainInstallState.mockResolvedValue(missingToolchain());
    await vi.advanceTimersByTimeAsync(1500);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(500);
    await vi.advanceTimersByTimeAsync(0);
  });

  it('runs, observes and reports the processed summary', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const completed = status('restore-job-1', 'success', [
      {
        inputPath: '/tmp/in/photo.png',
        outputPath: '/tmp/in/photo_restored.png',
        outputs: ['/tmp/in/photo_restored.png'],
        success: true,
        message: 'restored 1 face, 1280×960',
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
    expect(fixture.nativeElement.textContent).toContain(
      'restored 1 face, 1280×960',
    );
  });

  it('consumes queued drop intake paths on init', async () => {
    TestBed.inject(DropIntakeService).queue('/image-restore', [
      '/tmp/queued-one.png',
    ]);

    create();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/queued-one.png']);
    expect(wailsSpy.planJob).toHaveBeenCalled();
  });

  it('remembers the accepted blend option and restores it on init', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/photo.png']);
    component.onBlendInput(inputEvent('35'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(
      TestBed.inject(PreferencesService).readToolOptions(
        'tool.image.restore',
        1,
        ['blendPercent'],
      ),
    ).toEqual({ blendPercent: 35 });
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Restaurar');
    expect(element.querySelector('.action-primary')?.textContent).toContain(
      'Restaurar rostros',
    );
    expect(element.textContent).toContain('Solo local');
    expect(element.textContent).toContain('Reconstrucción generativa');
  });
});
