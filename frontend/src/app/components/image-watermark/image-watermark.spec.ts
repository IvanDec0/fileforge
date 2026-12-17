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

import { ImageWatermark } from './image-watermark';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  ImagePreviewSourceResponse,
  JobProgressEvent,
  JobRequest,
  JobResult,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

const PIXEL_PNG =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==';

describe('ImageWatermark', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<ImageWatermark>;
  let component: ImageWatermark;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_watermarked.png'),
        outputKind: 'file',
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string, sizeBytes = 2048): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp',
      extension: name.split('.').pop() ?? '',
      sizeBytes,
      kind: 'image',
      width: 800,
      height: 600,
      exists: true,
    };
  }

  function previewResponse(): ImagePreviewSourceResponse {
    return {
      success: true,
      message: 'ok',
      dataBase64: PIXEL_PNG,
      mimeType: 'image/png',
      width: 800,
      height: 600,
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

  function terminalStatus(
    jobId: string,
    inputPath: string,
    outputPath: string,
  ): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: true,
      message: 'done',
      toolId: 'tool.image.watermark',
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
          message: 'text watermark at bottom-right (font 30 px, 800×600)',
        },
      ],
      startedAt: 1,
      endedAt: 2,
    };
    return { success: true, message: 'done', found: true, result };
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
    wailsSpy = {
      planJob: vi.fn().mockName('Wails.planJob'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
      getThumbnail: vi.fn().mockName('Wails.getThumbnail'),
      getImagePreviewSource: vi.fn().mockName('Wails.getImagePreviewSource'),
      runJob: vi.fn().mockName('Wails.runJob'),
      getJobStatus: vi.fn().mockName('Wails.getJobStatus'),
      cancelJob: vi.fn().mockName('Wails.cancelJob'),
      openPath: vi.fn().mockName('Wails.openPath'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
      openMultipleFilesDialog: vi
        .fn()
        .mockName('Wails.openMultipleFilesDialog'),
      openFileDialog: vi.fn().mockName('Wails.openFileDialog'),
      openDirectoryDialog: vi.fn().mockName('Wails.openDirectoryDialog'),
      verifyJob: vi.fn().mockName('Wails.verifyJob'),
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
        files: paths.map((path) => fileInfo(path)),
      }),
    );
    wailsSpy.getThumbnail.mockResolvedValue(
      `data:image/png;base64,${PIXEL_PNG}`,
    );
    wailsSpy.getImagePreviewSource.mockImplementation((path: string) =>
      Promise.resolve(
        path === '/tmp/logo-small.png'
          ? {
              success: true,
              message: 'ok',
              dataBase64: PIXEL_PNG,
              mimeType: 'image/png',
              width: 100,
              height: 50,
            }
          : previewResponse(),
      ),
    );
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-default',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue({
      success: true,
      message: 'running',
      found: true,
      result: {
        jobId: 'job-default',
        success: false,
        message: 'running',
        toolId: 'tool.image.watermark',
        status: 'running',
        progress: {
          current: 0,
          total: 1,
          stage: 'running',
          message: 'watermarking 1/1',
        },
        items: [],
        startedAt: 1,
      },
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
    wailsSpy.openFileDialog.mockResolvedValue('');
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
    wailsSpy.verifyJob.mockResolvedValue({
      success: false,
      message: 'unavailable',
      outputs: [],
    });

    await TestBed.configureTestingModule({
      imports: [ImageWatermark],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(ImageWatermark);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts with the documented defaults', () => {
    expect(component.kind()).toBe('text');
    expect(component.text()).toBe('');
    expect(component.logoPath()).toBe('');
    expect(component.anchor()).toBe('bottom-right');
    expect(component.marginPercent()).toBe(3);
    expect(component.scalePercent()).toBe(5);
    expect(component.opacity()).toBe(0.6);
    expect(component.color()).toBe('#FFFFFF');
    expect(component.bold()).toBe(true);
    expect(component.tile()).toBe(false);
    expect(component.rotationDegrees()).toBe(-30);
    expect(component.format()).toBe('auto');
    expect(component.quality()).toBe(92);
    expect(component.activeAnchor().label).toBe('Bottom right');
    expect(component.canRun()).toBe(false);
  });

  it('sends the text watermark request shape', async () => {
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    // Empty text is invalid, so no plan request is sent yet.
    expect(wailsSpy.planJob).not.toHaveBeenCalled();

    component.onTextInput(inputEvent('Confidential'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = lastPlanRequest();
    expect(request.toolId).toBe('tool.image.watermark');
    expect(request.mode).toBe('single');
    expect(request.outputDir).toBe('');
    expect(request.options).toEqual({
      kind: 'text',
      anchor: 'bottom-right',
      marginPercent: 3,
      scalePercent: 5,
      opacity: 0.6,
      tile: false,
      format: 'auto',
      quality: 92,
      text: 'Confidential',
      color: '#FFFFFF',
      bold: true,
    });
    expect(request.options['logoPath']).toBeUndefined();
    expect(request.options['rotationDegrees']).toBeUndefined();
  });

  it('maps the logo request without text-only options', async () => {
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onLogoSelected(['/tmp/logo.png']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.kind()).toBe('logo');
    expect(component.actionHelper()).toBe('');
    const request = lastPlanRequest();
    expect(request.options['kind']).toBe('logo');
    expect(request.options['logoPath']).toBe('/tmp/logo.png');
    expect(request.options['scalePercent']).toBe(20);
    expect(request.options['text']).toBeUndefined();
    expect(request.options['color']).toBeUndefined();
    expect(request.options['bold']).toBeUndefined();
    expect(request.options['rotationDegrees']).toBeUndefined();
  });

  it('updates the anchor in the request and the overlay', async () => {
    component.onTextInput(inputEvent('Draft'));
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(150);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.imageWidth()).toBe(800);
    expect(component.imageHeight()).toBe(600);

    component.setAnchor('top-left');
    await vi.advanceTimersByTimeAsync(0);

    expect(lastPlanRequest().options['anchor']).toBe('top-left');
    // 3% of the 600 px short edge = 18 px; the block starts at the anchor.
    expect(component.textPreview()?.x).toBe(18);
    expect(component.textPreview()?.anchor).toBe('start');
    expect(component.activeAnchor().label).toBe('Top left');

    component.setAnchor('center');
    await vi.advanceTimersByTimeAsync(0);

    expect(lastPlanRequest().options['anchor']).toBe('center');
    expect(component.textPreview()?.x).toBe(400);
    expect(component.textPreview()?.anchor).toBe('middle');

    component.setAnchor('bottom-right');
    await vi.advanceTimersByTimeAsync(0);

    expect(component.textPreview()?.x).toBe(782);
    expect(component.textPreview()?.anchor).toBe('end');
  });

  it('sends rotation only for tiled text and disables logo mode', async () => {
    component.onTextInput(inputEvent('Sample'));
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(150);
    await vi.advanceTimersByTimeAsync(0);

    expect(lastPlanRequest().options['rotationDegrees']).toBeUndefined();

    component.onTileToggle(checkedEvent(true));
    await vi.advanceTimersByTimeAsync(0);

    expect(component.tile()).toBe(true);
    expect(lastPlanRequest().options['tile']).toBe(true);
    expect(lastPlanRequest().options['rotationDegrees']).toBe(-30);
    expect(component.tilePreview()).not.toBeNull();
    // The backend rotates counter-clockwise for positive angles while SVG
    // rotates clockwise, so the preview negates the angle.
    expect(component.tilePreview()?.transform).toContain('rotate(30 ');

    component.onRotationInput(inputEvent('45'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(lastPlanRequest().options['rotationDegrees']).toBe(45);
    expect(component.tilePreview()?.transform).toContain('rotate(-45 ');

    detectChanges(fixture);
    const logoButton = Array.from(
      fixture.nativeElement.querySelectorAll(
        '.segmented .chip',
      ) as NodeListOf<HTMLButtonElement>,
    ).find((button) => button.textContent?.trim() === 'Logo');
    expect(logoButton?.disabled).toBe(true);

    component.setKind('logo');
    await vi.advanceTimersByTimeAsync(0);
    expect(component.tile()).toBe(false);
    expect(component.tilePreview()).toBeNull();
  });

  it('loads the first image and the logo thumbnail for the preview', async () => {
    component.onPathsSelected(['/tmp/first.png', '/tmp/second.png']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(150);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.getImagePreviewSource).toHaveBeenCalledTimes(1);

    expect(wailsSpy.getImagePreviewSource).toHaveBeenCalledWith(
      '/tmp/first.png',
    );
    expect(component.previewUrl()).toContain('data:image/png;base64,');
    expect(component.imageWidth()).toBe(800);
    expect(component.imageHeight()).toBe(600);

    component.onLogoSelected(['/tmp/logo.png']);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.getThumbnail).toHaveBeenCalledWith('/tmp/logo.png', 256);
    expect(wailsSpy.getImagePreviewSource).toHaveBeenCalledWith(
      '/tmp/logo.png',
    );
    expect(component.logoThumbnailUrl()).toContain('data:image/png;base64,');
    expect(component.logoNaturalWidth()).toBe(800);
    expect(component.logoPreview()?.width).toBe(160);
  });

  it('caps the preview logo at its natural width instead of upscaling it', async () => {
    component.onPathsSelected(['/tmp/first.png']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(150);
    await vi.advanceTimersByTimeAsync(0);

    component.onLogoSelected(['/tmp/logo-small.png']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.logoNaturalWidth()).toBe(100);
    expect(component.logoAspect()).toBe(2);
    expect(component.logoPreview()?.width).toBe(100);
    expect(component.logoPreview()?.height).toBe(50);

    // 60% of the 800 px image is 480 px, still above the natural 100 px.
    component.onScaleInput(inputEvent('60'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.logoPreview()?.width).toBe(100);

    // 5% of the image is 40 px, below the natural width, so it scales down.
    component.onScaleInput(inputEvent('5'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.logoPreview()?.width).toBe(40);
    expect(component.logoPreview()?.height).toBe(20);
  });

  it('left-aligns multi-line text at one block edge', async () => {
    component.onTextInput(inputEvent('WIDE LINE\nX'));
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(150);
    await vi.advanceTimersByTimeAsync(0);

    const preview = component.textPreview();
    expect(preview?.fontSize).toBe(30);
    expect(preview?.anchor).toBe('start');
    // 9 chars * 30 px * 0.58 = 156.6 px estimated block width, left of the
    // bottom-right anchor at 782 px.
    expect(preview?.x).toBeCloseTo(625.4, 1);
    expect(preview?.lines.map((line) => line.text)).toEqual(['WIDE LINE', 'X']);
  });

  it('applies the backend 12 px font floor to the preview', async () => {
    component.onTextInput(inputEvent('Hi'));
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(150);
    await vi.advanceTimersByTimeAsync(0);

    component.imageWidth.set(100);
    component.imageHeight.set(100);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.textPreview()?.fontSize).toBe(12);

    component.onTileToggle(checkedEvent(true));
    await vi.advanceTimersByTimeAsync(0);
    expect(component.tilePreview()?.fontSize).toBe(12);
  });

  it('blocks the run while the text is empty or too long', async () => {
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe('Enter the watermark text.');
    expect(wailsSpy.planJob).not.toHaveBeenCalled();

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();

    component.onTextInput(inputEvent('x'.repeat(201)));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe(
      'Text must be at most 200 characters.',
    );
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  });

  it('blocks the run without a valid logo', async () => {
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.setKind('logo');
    await vi.advanceTimersByTimeAsync(0);

    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe('Choose a logo image.');

    component.onLogoSelected(['/tmp/logo.txt']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.logoPath()).toBe('');
    expect(component.logoError()).toBe('Use a PNG, JPEG or WebP logo.');
    expect(component.canRun()).toBe(false);
    expect(wailsSpy.planJob).not.toHaveBeenCalled();

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('blocks the run when the backend rejects the plan', async () => {
    wailsSpy.planJob.mockResolvedValue({
      success: false,
      message: 'The watermark text contains an unsupported character.',
      outputs: [],
      effectiveOptions: {},
      warnings: [],
      error: {
        code: 'VALIDATION_INVALID_INPUT',
        detail_code: 'IMAGE_WATERMARK_TEXT_UNSUPPORTED',
        message: 'The watermark text contains an unsupported character.',
      },
    });

    component.onPathsSelected(['/tmp/a.png']);
    component.onTextInput(inputEvent('Draft'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.planBlocked()).toBe(true);
    expect(component.plan()?.error?.message).toBe(
      'The watermark text contains an unsupported character.',
    );
    expect(component.canRun()).toBe(false);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('runs, observes and reports the watermarked result', async () => {
    const inputPath = '/tmp/in/photo.png';
    const outputPath = '/tmp/in/photo_watermarked.png';

    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-3',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('job-3', inputPath, outputPath),
    );

    component.onPathsSelected([inputPath]);
    component.onTextInput(inputEvent('Draft'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(1000);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.options['text']).toBe('Draft');
    expect(request.options['kind']).toBe('text');

    expect(component.jobResult()?.status).toBe('success');
    expect(component.terminalJob()).not.toBeNull();
    expect(component.isPolling()).toBe(false);
    expect(component.activeJobId()).toBe('');
    expect(component.outputInfos()[outputPath].sizeBytes).toBe(2048);

    detectChanges(fixture);
    expect(fixture.nativeElement.textContent).toContain('1 image watermarked');

    component.onReveal(outputPath);
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.revealInFolder).toHaveBeenCalledWith(outputPath);
  });

  it('updates the margin, scale, opacity and color options', async () => {
    component.onTextInput(inputEvent('Draft'));
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onMarginInput(inputEvent('5'));
    component.onScaleInput(inputEvent('8'));
    component.onOpacityInput(inputEvent('0.25'));
    component.onColorInput(inputEvent('#ff8800'));
    component.onBoldToggle(checkedEvent(false));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const options = lastPlanRequest().options;
    expect(options['marginPercent']).toBe(5);
    expect(options['scalePercent']).toBe(8);
    expect(options['opacity']).toBe(0.25);
    expect(options['color']).toBe('#ff8800');
    expect(options['bold']).toBe(false);
  });

  it('clamps out-of-range numeric settings', async () => {
    component.onTextInput(inputEvent('Draft'));
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onMarginInput(inputEvent('1'));
    component.onScaleInput(inputEvent('40'));
    component.onOpacityInput(inputEvent('0'));
    component.onRotationInput(inputEvent('-200'));
    component.onQualityInput(inputEvent('5'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const options = lastPlanRequest().options;
    expect(options['marginPercent']).toBe(2);
    expect(options['scalePercent']).toBe(8);
    expect(options['opacity']).toBe(0.05);
    expect(component.rotationDegrees()).toBe(-90);
    expect(options['quality']).toBe(40);
  });

  it('rejects unsupported extensions with a notice', async () => {
    component.onPathsSelected(['/tmp/one.heic']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual([]);
    expect(component.notice()?.text).toBe(
      "one.heic wasn't added because it isn't an image.",
    );
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  });

  it('consumes queued drop intake paths on init', async () => {
    TestBed.inject(DropIntakeService).queue('/image-watermark', [
      '/tmp/queued-one.png',
      '/tmp/queued-two.jpg',
    ]);

    const queuedFixture = TestBed.createComponent(ImageWatermark);
    queuedFixture.componentInstance.onTextInput(inputEvent('Queued'));
    detectChanges(queuedFixture);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(150);
    await vi.advanceTimersByTimeAsync(0);

    expect(queuedFixture.componentInstance.selectedPaths()).toEqual([
      '/tmp/queued-one.png',
      '/tmp/queued-two.jpg',
    ]);
    expect(wailsSpy.getImagePreviewSource).toHaveBeenCalledWith(
      '/tmp/queued-one.png',
    );

    queuedFixture.destroy();
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Añadir');
    expect(title).toContain('marca de agua');
    expect(element.querySelector('.segmented .chip')?.textContent).toContain(
      'Texto',
    );
    expect(element.querySelector('.action-primary')?.textContent).toContain(
      'Aplicar marca de agua',
    );
  });
});
