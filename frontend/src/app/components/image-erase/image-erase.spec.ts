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

import { ImageErase } from './image-erase';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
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

describe('ImageErase', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<ImageErase>;
  let component: ImageErase;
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
          id: 'erase',
          label: 'Object erase engine',
          ready: true,
          required: false,
          standard: true,
          detail: 'Local object erase engine',
        },
        {
          id: 'erase-model',
          label: 'Object erase model',
          ready: true,
          required: false,
          standard: true,
          detail: 'Local object erase model',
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
          id: 'erase',
          label: 'Object erase engine',
          ready: false,
          required: false,
          standard: true,
          detail: 'The local ONNX engine is not installed. Run Install / repair.',
        },
        {
          id: 'erase-model',
          label: 'Object erase model',
          ready: false,
          required: false,
          standard: true,
          detail:
            'The object erase model is not installed. Run Install / repair to download it.',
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

  function lastPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'Ready to erase 1 region in 1 image.',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_erased$&'),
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
        toolId: 'tool.image.erase',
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
    fixture = TestBed.createComponent(ImageErase);
    component = fixture.componentInstance;
    detectChanges(fixture);
  }

  function stubPreviewRect(): void {
    const rect = {
      left: 0,
      top: 0,
      width: 100,
      height: 80,
      x: 0,
      y: 0,
      right: 100,
      bottom: 80,
      toJSON: () => ({}),
    } as DOMRect;
    (
      component as unknown as { previewImage: unknown }
    ).previewImage = {
      nativeElement: {
        getBoundingClientRect: () => rect,
      },
    };
  }

  function dragRegion(
    startX: number,
    startY: number,
    endX: number,
    endY: number,
  ): void {
    stubPreviewRect();
    component.onOverlayPointerDown({
      clientX: startX,
      clientY: startY,
      currentTarget: { setPointerCapture: () => undefined },
      pointerId: 1,
    } as unknown as PointerEvent);
    component.onOverlayPointerMove({
      clientX: endX,
      clientY: endY,
    } as unknown as PointerEvent);
    component.onOverlayPointerUp();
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
      getImagePreviewSource: vi
        .fn()
        .mockName('Wails.getImagePreviewSource'),
      planJob: vi.fn().mockName('Wails.planJob'),
      runJob: vi.fn().mockName('Wails.runJob'),
      getJobStatus: vi.fn().mockName('Wails.getJobStatus'),
      cancelJob: vi.fn().mockName('Wails.cancelJob'),
      openFileDialog: vi.fn().mockName('Wails.openFileDialog'),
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
    wailsSpy.getImagePreviewSource.mockResolvedValue({
      success: true,
      message: 'ok',
      dataBase64: 'AA==',
      mimeType: 'image/png',
      width: 640,
      height: 480,
    });
    wailsSpy.planJob.mockImplementation((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'erase-job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockImplementation((jobId: string) =>
      Promise.resolve(status(jobId, 'running', [])),
    );
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancel requested',
      jobId: 'erase-job-1',
    });
    wailsSpy.openFileDialog.mockResolvedValue('');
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
      imports: [ImageErase],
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

  it('loads the preview and plans after a drawn rectangular region', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packReady()).toBe(true);
    expect(component.packBadge()).toBe('Pack ready');

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.getImagePreviewSource).toHaveBeenCalledWith(
      '/tmp/in/photo.png',
    );
    expect(component.previewUrl()).toContain('data:image/png;base64,');
    expect(component.imageWidth()).toBe(640);
    expect(component.imageHeight()).toBe(480);
    expect(component.plan()).toBeNull();
    expect(component.helper()).toBe(
      'Draw at least one rectangle on the photo to erase.',
    );

    dragRegion(25, 20, 75, 60);
    expect(component.regions()).toEqual([
      { x: 0.25, y: 0.25, w: 0.5, h: 0.5 },
    ]);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = lastPlanRequest();
    expect(request.toolId).toBe('tool.image.erase');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/in/photo.png']);
    expect(request.options).toEqual({
      regions: '[{"x":0.25,"y":0.25,"w":0.5,"h":0.5}]',
    });
    expect(component.canRun()).toBe(true);
    expect(fixture.nativeElement.textContent).toContain('Generative fill');
    expect(fixture.nativeElement.textContent).toContain(
      'One download, then offline',
    );
    expect(fixture.nativeElement.textContent).toContain('Apache-2.0');
    expect(fixture.nativeElement.textContent).toContain('Places2');
    expect(fixture.nativeElement.textContent).toContain('rectangular');
  });

  it('blocks plan and run when the pack is missing and links to Settings', async () => {
    create(missingToolchain());
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packReady()).toBe(false);
    expect(component.packBanner()?.title).toBe(
      'The object erase pack is not installed.',
    );
    expect(component.packBanner()?.detail).toContain('about 208 MB');

    const link = query<HTMLAnchorElement>('.pack-settings');
    expect(link?.getAttribute('href')).toBe('/settings');

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    dragRegion(10, 10, 50, 50);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(component.canRun()).toBe(false);
    expect(component.helper()).toBe(
      'The object erase engine or model is not installed. Use Install erase pack above.',
    );
    expect(query<HTMLButtonElement>('.action-primary')?.disabled).toBe(true);
  });

  it('keeps only one image and reports unsupported or extra files', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected([
      '/tmp/in/a.png',
      '/tmp/in/b.jpg',
      '/tmp/in/c.gif',
    ]);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.selectedPaths()).toEqual(['/tmp/in/a.png']);
    expect(component.notice()?.text).toBe(
      'Only one image can be erased at a time. Only PNG, JPG and WebP images are supported.',
    );
  });

  it('removes, undoes and clears regions with the accessible buttons', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const clear = query<HTMLButtonElement>('#image-erase-clear-regions');
    expect(clear?.disabled).toBe(true);

    dragRegion(0, 0, 40, 40);
    dragRegion(50, 50, 90, 90);
    detectChanges(fixture);
    expect(component.regions().length).toBe(2);

    query<HTMLButtonElement>('.region-remove')?.click();
    detectChanges(fixture);
    expect(component.regions().length).toBe(1);

    component.undoRegion();
    detectChanges(fixture);
    expect(component.regions().length).toBe(0);

    dragRegion(0, 0, 40, 40);
    dragRegion(50, 50, 90, 90);
    detectChanges(fixture);
    query<HTMLButtonElement>('#image-erase-clear-regions')?.click();
    detectChanges(fixture);
    expect(component.regions()).toEqual([]);
  });

  it('caps regions at twenty and ignores clicks without a drag', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    dragRegion(10, 10, 10, 10);
    expect(component.regions()).toEqual([]);

    stubPreviewRect();
    component.regions.set(
      Array.from({ length: 20 }, (_, index) => ({
        x: (index % 4) * 0.2,
        y: Math.floor(index / 4) * 0.15,
        w: 0.1,
        h: 0.1,
      })),
    );
    component.onOverlayPointerDown({
      clientX: 10,
      clientY: 10,
      currentTarget: { setPointerCapture: () => undefined },
      pointerId: 1,
    } as unknown as PointerEvent);
    expect(component.actionMessage()).toBe(
      'At most 20 regions are supported. Remove one before drawing another.',
    );
    expect(component.drawDraft()).toBeNull();
  });

  it('clamps regions added through run-again options', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    const invalidRequest: JobRequest = {
      toolId: 'tool.image.erase',
      mode: 'single',
      inputPaths: ['/tmp/in/photo.png'],
      outputDir: '',
      options: {
        regions: '[{"x":0.1,"y":0.2,"w":0.3,"h":0.4,"bad":true}]',
      },
    };
    component.onRunAgainStarted({
      jobId: 'erase-job-2',
      request: invalidRequest,
      plan: planResponse(invalidRequest),
    });

    expect(component.regions()).toEqual([]);

    const validRequest: JobRequest = {
      toolId: 'tool.image.erase',
      mode: 'single',
      inputPaths: ['/tmp/in/photo.png'],
      outputDir: '',
      options: {
        regions: '[{"x":0.1,"y":0.2,"w":0.3,"h":0.4}]',
      },
    };
    component.onRunAgainStarted({
      jobId: 'erase-job-3',
      request: validRequest,
      plan: planResponse(validRequest),
    });
    expect(component.regions()).toEqual([
      { x: 0.1, y: 0.2, w: 0.3, h: 0.4 },
    ]);
  });

  it('offers the inline install with progress and re-plans afterwards', async () => {
    const missing = missingToolchain();
    const installing = missingToolchain({
      installing: true,
      percent: 12,
      phase: 'erase',
      detail: 'Downloading the object erase model…',
    });

    wailsSpy.getToolchainStatus.mockResolvedValue(missing);
    wailsSpy.startToolchainInstall.mockResolvedValue(installing);
    fixture = TestBed.createComponent(ImageErase);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packReady()).toBe(false);

    const install = query<HTMLButtonElement>('.pack-install');
    expect(install?.textContent).toContain(
      'Install erase pack (about 208 MB model)',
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
      'Downloading the object erase model…',
    );
    expect(query<HTMLButtonElement>('.pack-cancel')).not.toBeNull();

    await vi.advanceTimersByTimeAsync(1500);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(500);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.packInstalling()).toBe(false);
    expect(component.packReady()).toBe(true);
  });

  it('runs, observes and reports the processed summary', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/photo.png']);
    await vi.advanceTimersByTimeAsync(0);
    dragRegion(25, 20, 75, 60);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const completed = status('erase-job-1', 'success', [
      {
        inputPath: '/tmp/in/photo.png',
        outputPath: '/tmp/in/photo_erased.png',
        outputs: ['/tmp/in/photo_erased.png'],
        success: true,
        message: 'erased 1 region, 640×480',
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
      'erased 1 region, 640×480',
    );
  });

  it('consumes queued drop intake paths on init', async () => {
    TestBed.inject(DropIntakeService).queue('/image-erase', [
      '/tmp/queued-one.png',
    ]);

    create();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/queued-one.png']);
    expect(wailsSpy.getImagePreviewSource).toHaveBeenCalledWith(
      '/tmp/queued-one.png',
    );
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Borrar');
    expect(element.querySelector('.action-primary')?.textContent).toContain(
      'Borrar objetos',
    );
    expect(element.textContent).toContain('Solo local');
    expect(element.textContent).toContain('Relleno generativo');
    expect(element.textContent).toContain('Apache-2.0');
  });
});
