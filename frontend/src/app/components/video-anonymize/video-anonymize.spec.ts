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
});
