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

import { ImageCrop } from './image-crop';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  ImageCropSuggestionResponse,
  JobProgressEvent,
  JobRequest,
  JobResultItem,
  JobResult,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('ImageCrop', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<ImageCrop>;
  let component: ImageCrop;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function firstDir(path: string): string {
    const index = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'));
    return index > 0 ? path.slice(0, index) : '';
  }

  function fileName(path: string): string {
    const index = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'));
    return index >= 0 ? path.slice(index + 1) : path;
  }

  function fileStem(path: string): string {
    return fileName(path).replace(/\.[^./\\]+$/, '');
  }

  function outputExtension(inputPath: string, request: JobRequest): string {
    const requested = String(request.options['format'] ?? '').toLowerCase();
    if (requested) {
      return requested === 'jpg' ? 'jpeg' : requested;
    }
    const extension = (inputPath.split('.').pop() ?? 'png').toLowerCase();
    return extension === 'jpg' ? 'jpeg' : extension;
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const outputs = request.inputPaths.map((inputPath) => {
      const dir = request.outputDir || firstDir(inputPath);
      const name = `${fileStem(inputPath)}_cropped.${outputExtension(inputPath, request)}`;
      return {
        inputPath,
        outputPath: dir ? `${dir}/${name}` : name,
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      };
    });

    return {
      success: true,
      message: 'ok',
      outputs,
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    const name = fileName(path);
    return {
      path,
      name,
      directory: firstDir(path),
      extension: (name.split('.').pop() ?? '').toLowerCase(),
      sizeBytes: 2048,
      kind: 'image',
      width: 100,
      height: 80,
      exists: true,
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
        toolId: 'tool.image.crop',
        status: jobStatus,
        progress: {
          current: jobStatus === 'running' ? 0 : items.length,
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

  function inputEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function checkedEvent(checked: boolean): Event {
    return { target: { checked } } as unknown as Event;
  }

  function lastPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  function primaryButton(): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      '.action-primary',
    ) as HTMLButtonElement;
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
    wailsSpy = {
      planJob: vi.fn().mockName('Wails.planJob'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
      getThumbnail: vi.fn().mockName('Wails.getThumbnail'),
      getImagePreviewSource: vi.fn().mockName('Wails.getImagePreviewSource'),
      getImageCropPreview: vi.fn().mockName('Wails.getImageCropPreview'),
      getImageCropSuggestion: vi.fn().mockName('Wails.getImageCropSuggestion'),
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
    wailsSpy.getThumbnail.mockResolvedValue(null);
    wailsSpy.getImagePreviewSource.mockResolvedValue({
      success: true,
      message: 'ok',
      dataBase64: 'AA==',
      mimeType: 'image/png',
      width: 100,
      height: 80,
    });
    wailsSpy.getImageCropPreview.mockResolvedValue({
      success: true,
      message: 'ok',
      dataBase64: 'AA==',
      mimeType: 'image/png',
      width: 20,
      height: 20,
    });
    wailsSpy.getImageCropSuggestion.mockResolvedValue({
      success: true,
      message: 'No uniform border was found.',
      found: false,
      x: 0,
      y: 0,
      width: 0,
      height: 0,
    });
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'crop-job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockImplementation((jobId: string) =>
      Promise.resolve(status(jobId, 'running', [])),
    );
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancelled',
      jobId: 'crop-job-1',
    });
    wailsSpy.openPath.mockResolvedValue({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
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
      imports: [ImageCrop],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(ImageCrop);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('plans one image as single with the default crop options', async () => {
    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = lastPlanRequest();
    expect(request.toolId).toBe('tool.image.crop');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/photo.png']);
    expect(request.outputDir).toBe('');
    expect(request.options['x']).toBe(0);
    expect(request.options['y']).toBe(0);
    expect(request.options['width']).toBe(100);
    expect(request.options['height']).toBe(80);
    expect(request.options['ratioPreset']).toBe('free');
    expect(request.options['format']).toBeUndefined();
    expect(request.options['outputWidth']).toBeUndefined();
    expect(request.options['outputHeight']).toBeUndefined();
    expect(request.options['rotate']).toBeUndefined();
    expect(request.options['flipH']).toBeUndefined();
    expect(request.options['flipV']).toBeUndefined();

    expect(component.previewUrl()).toContain('data:image/png;base64,');
    expect(component.imageWidth()).toBe(100);
    expect(component.imageHeight()).toBe(80);
    expect(component.cropSizeLabel()).toBe('100 × 80 px');
    expect(component.imageSizeLabel()).toBe('100 × 80 px');
    expect(component.primaryLabel()).toBe('Crop image');
    expect(component.canRun()).toBe(true);

    detectChanges(fixture);
    expect(primaryButton().disabled).toBe(false);
  });

  it('plans a batch automatically for two images', async () => {
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);
    component.onPathsSelected(['/tmp/b.jpg']);
    await vi.advanceTimersByTimeAsync(0);

    const request = lastPlanRequest();
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/a.png', '/tmp/b.jpg']);
    expect(component.plan()?.outputs.length).toBe(2);
    expect(component.isBatch()).toBe(true);
    expect(component.primaryLabel()).toBe('Crop 2 images');

    detectChanges(fixture);
    expect(fixture.nativeElement.textContent).toContain(
      'The same crop applies to every image.',
    );
  });

  it('changes the crop and plan options when a ratio preset is selected', async () => {
    wailsSpy.getImagePreviewSource.mockResolvedValue({
      success: true,
      message: 'ok',
      dataBase64: 'AA==',
      mimeType: 'image/png',
      width: 160,
      height: 90,
    });

    component.onPathsSelected(['/tmp/wide.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectRatio('4:3');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = lastPlanRequest();
    expect(request.options['ratioPreset']).toBe('4:3');
    expect(request.options['width']).toBe(120);
    expect(request.options['height']).toBe(90);
    expect((request.options['width'] as number) * 3).toBe(
      (request.options['height'] as number) * 4,
    );
    expect(component.cropSizeLabel()).toBe('120 × 90 px');

    const active = fixture.nativeElement.querySelector(
      '[data-ratio="4:3"]',
    ) as HTMLButtonElement;
    const free = fixture.nativeElement.querySelector(
      '[data-ratio="free"]',
    ) as HTMLButtonElement;
    expect(active.getAttribute('aria-pressed')).toBe('true');
    expect(free.getAttribute('aria-pressed')).toBe('false');
  });

  it('debounces bounds edits before planning', async () => {
    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);
    const planCalls = vi.mocked(wailsSpy.planJob).mock.calls.length;

    component.onBoundsInput('width', inputEvent('90'));
    await vi.advanceTimersByTimeAsync(0);
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls);

    await vi.advanceTimersByTimeAsync(199);
    await vi.advanceTimersByTimeAsync(0);
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls);

    await vi.advanceTimersByTimeAsync(1);
    await vi.advanceTimersByTimeAsync(0);
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls + 1);
    expect(lastPlanRequest().options['width']).toBe(90);
  });

  it('adds the chosen output format and omits it for preserve original', async () => {
    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onFormatChange(inputEvent('webp'));
    await vi.advanceTimersByTimeAsync(0);
    expect(component.format()).toBe('webp');
    expect(lastPlanRequest().options['format']).toBe('webp');

    component.onFormatChange(inputEvent(''));
    await vi.advanceTimersByTimeAsync(0);
    expect(component.format()).toBe('');
    expect(lastPlanRequest().options['format']).toBeUndefined();
  });

  it('adds output size, rotation and flips to the plan', async () => {
    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onOutputSizeInput('width', inputEvent('240'));
    component.onOutputSizeInput('height', inputEvent('160'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    let request = lastPlanRequest();
    expect(request.options['outputWidth']).toBe(240);
    expect(request.options['outputHeight']).toBe(160);
    expect(request.options['rotate']).toBeUndefined();
    expect(request.options['flipH']).toBeUndefined();

    component.onRotateChange(inputEvent('90'));
    component.onFlipToggle('h', checkedEvent(true));
    component.onFlipToggle('v', checkedEvent(true));
    await vi.advanceTimersByTimeAsync(0);

    request = lastPlanRequest();
    expect(request.options['rotate']).toBe(90);
    expect(request.options['flipH']).toBe(true);
    expect(request.options['flipV']).toBe(true);
    expect(request.options['outputWidth']).toBe(240);

    detectChanges(fixture);
    expect(fixture.nativeElement.textContent).toContain(
      'Transforms apply after cropping. Preview shows the crop.',
    );
  });

  it('omits empty output sizes and disabled transforms', async () => {
    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onOutputSizeInput('width', inputEvent('0'));
    component.onOutputSizeInput('height', inputEvent(''));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.onRotateChange(inputEvent('0'));
    component.onFlipToggle('h', checkedEvent(false));
    component.onFlipToggle('v', checkedEvent(false));
    await vi.advanceTimersByTimeAsync(0);

    const request = lastPlanRequest();
    expect(request.options['outputWidth']).toBeUndefined();
    expect(request.options['outputHeight']).toBeUndefined();
    expect(request.options['rotate']).toBeUndefined();
    expect(request.options['flipH']).toBeUndefined();
    expect(request.options['flipV']).toBeUndefined();
  });

  it('reset transforms clears the crop transform options', async () => {
    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onOutputSizeInput('width', inputEvent('240'));
    component.onOutputSizeInput('height', inputEvent('160'));
    component.onRotateChange(inputEvent('270'));
    component.onFlipToggle('h', checkedEvent(true));
    component.onFlipToggle('v', checkedEvent(true));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.resetTransforms();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputWidth()).toBeNull();
    expect(component.outputHeight()).toBeNull();
    expect(component.rotate()).toBe(0);
    expect(component.flipH()).toBe(false);
    expect(component.flipV()).toBe(false);

    const request = lastPlanRequest();
    expect(request.options['outputWidth']).toBeUndefined();
    expect(request.options['outputHeight']).toBeUndefined();
    expect(request.options['rotate']).toBeUndefined();
    expect(request.options['flipH']).toBeUndefined();
    expect(request.options['flipV']).toBeUndefined();
  });

  it('blocks the action for an empty or out-of-bounds crop', async () => {
    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);
    const planCalls = vi.mocked(wailsSpy.planJob).mock.calls.length;

    component.onBoundsInput('width', inputEvent(''));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.crop()).toBeNull();
    expect(component.canRun()).toBe(false);
    expect(primaryButton().disabled).toBe(true);
    expect(component.actionHelper()).toContain('Enter whole numbers');
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls);

    component.onBoundsInput('width', inputEvent('500'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.canRun()).toBe(false);
    expect(primaryButton().disabled).toBe(true);
    expect(component.actionHelper()).toContain('stay inside the image');
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls);
  });

  it('shows a failed plan inline and blocks the action', async () => {
    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.planJob.mockResolvedValue({
      success: false,
      message: 'The folder is not available.',
      outputs: [],
      error: {
        code: 'EXEC_IO_TRANSIENT',
        detail_code: 'IMAGE_CROP_OUTPUT_DIR_INVALID',
        message: 'The folder is not available.',
      },
    });

    component.selectRatio('1:1');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.planBlocked()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(primaryButton().disabled).toBe(true);
    expect(
      fixture.nativeElement.querySelector('.output-plan-error'),
    ).not.toBeNull();
  });

  it('runs from the fresh plan without a validation step', async () => {
    component.onPathsSelected(['/tmp/a.png', '/tmp/b.jpg']);
    await vi.advanceTimersByTimeAsync(0);
    const planCalls = vi.mocked(wailsSpy.planJob).mock.calls.length;

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls + 1);
    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.image.crop');
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/a.png', '/tmp/b.jpg']);
    expect(request.options['ratioPreset']).toBe('free');
    expect(wailsSpy.validateJob).not.toHaveBeenCalled();
    expect(component.isPolling()).toBe(true);
    expect(component.activeJobId()).toBe('crop-job-1');

    component.reset();
  });

  it('inspects terminal results and opens the cropped file', async () => {
    const inputPath = '/tmp/in/photo.png';
    const outputPath = '/tmp/in/photo_cropped.png';

    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'crop-job-2',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(
      status('crop-job-2', 'success', [
        {
          inputPath,
          outputPath,
          outputs: [outputPath],
          outputCount: 1,
          success: true,
          message: 'image crop successful',
        },
      ]),
    );

    component.onPathsSelected([inputPath]);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.jobResult()?.status).toBe('success');
    expect(component.terminalJob()).not.toBeNull();
    expect(component.isPolling()).toBe(false);
    expect(component.activeJobId()).toBe('');
    expect(fixture.nativeElement.textContent).toContain('1 image cropped');

    const inspectedPaths = vi
      .mocked(wailsSpy.inspectFiles)
      .mock.calls.map((args) => args[0] as string[]);
    expect(inspectedPaths.some((paths) => paths.includes(outputPath))).toBe(
      true,
    );

    const openButton = fixture.nativeElement.querySelector(
      '.result-open',
    ) as HTMLButtonElement;
    openButton.click();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.openPath).toHaveBeenCalledWith(outputPath);
  });

  it('retries only failed inputs with the same crop settings', async () => {
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'crop-retry-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(
      status('crop-retry-1', 'partial_success', [
        {
          inputPath: '/tmp/a.png',
          outputPath: '/tmp/a_cropped.png',
          outputs: ['/tmp/a_cropped.png'],
          success: true,
          message: 'image crop successful',
        },
        {
          inputPath: '/tmp/b.jpg',
          outputPath: '',
          success: false,
          message: 'image crop failed',
          error: {
            code: 'EXEC_IO_TRANSIENT',
            detail_code: 'IMAGE_CROP_BATCH_ITEM',
            message: 'image crop failed',
          },
        },
      ]),
    );

    component.onPathsSelected(['/tmp/a.png', '/tmp/b.jpg']);
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');
    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    component.onFormatChange(inputEvent('png'));
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.jobResult()?.status).toBe('partial_success');

    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'crop-retry-2',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(
      status('crop-retry-2', 'running', []),
    );

    void component.retryFailed();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/b.jpg']);

    const runCalls = vi.mocked(wailsSpy.runJob).mock.calls;
    const retryRequest = runCalls[runCalls.length - 1][0] as JobRequest;
    expect(retryRequest.mode).toBe('single');
    expect(retryRequest.inputPaths).toEqual(['/tmp/b.jpg']);
    expect(retryRequest.outputDir).toBe('/tmp/out');
    expect(retryRequest.options['format']).toBe('png');
    expect(retryRequest.options['x']).toBe(0);
    expect(retryRequest.options['y']).toBe(0);
    expect(retryRequest.options['width']).toBe(100);
    expect(retryRequest.options['height']).toBe(80);
    expect(retryRequest.options['ratioPreset']).toBe('free');

    component.reset();
  });

  it('uses the chosen destination folder in the plan', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);
    const planCalls = vi.mocked(wailsSpy.planJob).mock.calls.length;

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.destinationLabel()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls + 1);
    expect(lastPlanRequest().outputDir).toBe('/tmp/out');
    expect(component.plan()?.outputs[0].outputPath).toBe(
      '/tmp/out/photo_cropped.png',
    );

    component.useOriginalFolders();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('');
    expect(component.destinationLabel()).toBe('Next to each image');
    expect(lastPlanRequest().outputDir).toBe('');
  });

  it('rejects non-images and duplicates with a notice', async () => {
    component.onPathsSelected(['/tmp/notes.txt']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual([]);
    expect(component.notice()?.text).toContain('notes.txt');
    expect(component.notice()?.text).toContain("isn't an image");
    expect(wailsSpy.planJob).not.toHaveBeenCalled();

    component.onPathsSelected(['/tmp/a.png', '/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/a.png']);
    expect(component.notice()?.text).toContain(
      'a.png is already in the queue.',
    );
    expect(component.fileItems().length).toBe(1);
  });

  it('fills the crop fields from the border suggestion and refreshes the preview', async () => {
    wailsSpy.getImageCropSuggestion.mockResolvedValue({
      success: true,
      message: 'Detected a uniform border on all four edges.',
      found: true,
      x: 10,
      y: 12,
      width: 70,
      height: 50,
      reason: 'Detected a uniform border on all four edges.',
      confidence: 'high',
    });

    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);
    const previewCalls = vi.mocked(wailsSpy.getImageCropPreview).mock.calls
      .length;
    const planCalls = vi.mocked(wailsSpy.planJob).mock.calls.length;

    void component.detectBorders();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.getImageCropSuggestion).toHaveBeenCalledTimes(1);

    expect(wailsSpy.getImageCropSuggestion).toHaveBeenCalledWith(
      '/tmp/photo.png',
    );
    expect(component.bounds()).toEqual({
      x: '10',
      y: '12',
      width: '70',
      height: '50',
    });
    expect(component.suggestionNotice()).toBe('');
    expect(vi.mocked(wailsSpy.getImageCropPreview).mock.calls.length).toBe(
      previewCalls + 1,
    );

    const previewRequest = vi.mocked(wailsSpy.getImageCropPreview).mock
      .lastCall![0];
    expect(previewRequest).toEqual(
      expect.objectContaining({ x: 10, y: 12, width: 70, height: 50 }),
    );

    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls + 1);
    const request = lastPlanRequest();
    expect(request.options['x']).toBe(10);
    expect(request.options['y']).toBe(12);
    expect(request.options['width']).toBe(70);
    expect(request.options['height']).toBe(50);
  });

  it('shows a notice when no border suggestion is found', async () => {
    wailsSpy.getImageCropSuggestion.mockResolvedValue({
      success: true,
      message: 'No uniform border was found.',
      found: false,
      x: 0,
      y: 0,
      width: 0,
      height: 0,
      reason: 'No uniform border was found.',
    });

    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    void component.detectBorders();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.bounds()).toEqual({
      x: '0',
      y: '0',
      width: '100',
      height: '80',
    });
    expect(component.suggestionNotice()).toContain('No uniform border');
    expect(
      fixture.nativeElement.querySelector('.suggestion-notice')?.textContent,
    ).toContain('No uniform border was found');
  });

  it('disables the border action while detection is running', async () => {
    let resolveSuggestion!: (value: ImageCropSuggestionResponse) => void;
    wailsSpy.getImageCropSuggestion.mockReturnValue(
      new Promise<ImageCropSuggestionResponse>((resolve) => {
        resolveSuggestion = resolve;
      }),
    );

    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const button = fixture.nativeElement.querySelector(
      '.suggestion-action',
    ) as HTMLButtonElement;
    expect(button.disabled).toBe(false);
    expect(button.textContent).toContain('Auto-detect borders');

    void component.detectBorders();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.suggestionLoading()).toBe(true);
    expect(button.disabled).toBe(true);
    expect(button.textContent).toContain('Detecting');

    resolveSuggestion({
      success: true,
      message: 'No uniform border was found.',
      found: false,
      x: 0,
      y: 0,
      width: 0,
      height: 0,
    });
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.suggestionLoading()).toBe(false);
    expect(button.disabled).toBe(false);
  });

  it('renders the file-first page without the legacy mode and path controls', () => {
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('.eyebrow')?.textContent).toContain('IMAGE');
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Image',
    );
    expect(element.querySelector('.page-title')?.textContent).toContain('Crop');
    expect(element.querySelectorAll('.page-head a').length).toBe(0);

    expect(element.querySelector('#crop-mode')).toBeNull();
    expect(element.querySelector('#outputPath')).toBeNull();
    expect(element.querySelector('app-tool-execution-panel')).toBeNull();

    const legacy = component as unknown as Record<string, unknown>;
    expect(legacy['validate']).toBeUndefined();
    expect(legacy['panelFields']).toBeUndefined();
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Recortar');
    expect(title).toContain('imágenes');
    expect(
      element.querySelector('[data-ratio="1:1"] .preset-hint')?.textContent,
    ).toContain('Cuadrada');
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir archivos');
  });
});
