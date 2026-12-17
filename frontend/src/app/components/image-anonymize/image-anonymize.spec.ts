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

import { ImageAnonymize } from './image-anonymize';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  PlanJobResponse,
  ToolchainStatus,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('ImageAnonymize', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<ImageAnonymize>;
  let component: ImageAnonymize;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  const THREAT_EN =
    'Face anonymisation reduces the chance of recognition; it is not a guarantee.';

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
      sizeBytes: 2048,
      kind: 'image',
      width: 640,
      height: 480,
      exists: true,
    };
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'Ready to anonymize faces in 1 image.',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_anon.png'),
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
    fixture = TestBed.createComponent(ImageAnonymize);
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
      getImagePreviewSource: vi.fn().mockName('Wails.getImagePreviewSource'),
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
    wailsSpy.getImagePreviewSource.mockResolvedValue({
      success: true,
      message: 'ok',
      dataBase64: 'AAAA',
      mimeType: 'image/png',
    });
    wailsSpy.planJob.mockImplementation((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'anon-job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue({
      success: true,
      message: 'running',
      found: true,
      result: {
        jobId: 'anon-job-1',
        success: false,
        message: 'running',
        toolId: 'tool.image.anonymize',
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
      jobId: 'anon-job-1',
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
      imports: [ImageAnonymize],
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

  it('plans with the default blur options', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packReady()).toBe(true);
    expect(component.packBadge()).toBe('Pack ready');

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.image.anonymize');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      method: 'blur',
      strength: 50,
      scoreThreshold: 0.6,
      expand: 0.15,
    });
    expect(component.canRun()).toBe(true);
  });

  it('keeps the threat sentence visible and untruncated', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const threat = query<HTMLElement>('.threat-banner');
    expect(threat?.textContent).toContain(THREAT_EN);
  });

  it('sends mosaic and the adjusted sliders to the plan', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    component.setMethod('mosaic');
    component.onStrengthInput({ target: { value: '80' } } as unknown as Event);
    component.onThresholdInput({
      target: { value: '0.4' },
    } as unknown as Event);
    component.onExpandInput({ target: { value: '0.3' } } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      method: 'mosaic',
      strength: 80,
      scoreThreshold: 0.4,
      expand: 0.3,
    });
  });

  it('blocks plan and run when the pack is missing', async () => {
    create(toolchain(false));
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packReady()).toBe(false);
    expect(component.packBanner()?.title).toBe(
      'The face detection pack is not installed.',
    );

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(component.canRun()).toBe(false);
    expect(component.helper()).toBe(
      'The face detection engine or model is not installed. Use Install face pack above.',
    );
  });

  it('localizes the threat sentence into Spanish', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const threat = query<HTMLElement>('.threat-banner');
    expect(threat?.textContent).toContain(
      'reduce la probabilidad de reconocimiento',
    );
  });

  it('loads the original and the result after a successful job', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    jobStateSubject.next({
      jobId: 'anon-job-1',
      success: true,
      message: 'done',
      toolId: 'tool.image.anonymize',
      status: 'success',
      progress: { current: 1, total: 1, stage: 'success', message: 'done' },
      items: [
        {
          inputPath: '/tmp/in/photo.png',
          outputPath: '/tmp/in/photo_anon.png',
          outputs: ['/tmp/in/photo_anon.png'],
          outputCount: 1,
          success: true,
          message: '1 face blurred, 640×480',
          details: { faces: 1, width: 640, height: 480, method: 'blur' },
        },
      ],
      startedAt: 1,
      endedAt: 2,
    });
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.getImagePreviewSource).toHaveBeenCalledWith(
      '/tmp/in/photo.png',
    );
    expect(wailsSpy.getImagePreviewSource).toHaveBeenCalledWith(
      '/tmp/in/photo_anon.png',
    );
    expect(fixture.nativeElement.textContent).toContain('Original and result');
  });
});
