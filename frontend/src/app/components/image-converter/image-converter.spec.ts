import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  type MockedObject,
  vi,
} from 'vitest';
import { TestBed, ComponentFixture } from '@angular/core/testing';
import { Subject } from 'rxjs';

import { ImageConverter } from './image-converter';
import { IMAGE_PRESETS } from '../../config/image-presets';
import { clearToolStorage } from '../../../testing/tool-storage';
import { ActivityService, ActivityTask } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { PreferencesService } from '../../services/preferences.service';
import { ShortcutService } from '../../services/shortcut.service';
import { FormatSupportService } from '../../services/format-support.service';
import {
  FakeFormatSupport,
  createFakeFormatSupport,
} from '../../../testing/format-support';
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

describe('ImageConverter', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<ImageConverter>;
  let component: ImageConverter;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;
  let formatSupport: FakeFormatSupport;

  function planResponse(request: JobRequest): PlanJobResponse {
    const format = String(request.options['format'] ?? 'webp');
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => {
        const extension =
          format === 'auto'
            ? (inputPath.split('.').pop() ?? 'png').toLowerCase()
            : format === 'jpeg'
              ? 'jpeg'
              : format;
        return {
          inputPath,
          outputPath: inputPath.replace(/\.[^./\\]+$/, `.${extension}`),
          outputKind: 'file',
          exists: false,
          adjusted: false,
        };
      }),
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
      width: 640,
      height: 480,
      exists: true,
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

  function runningStatus(jobId: string): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: false,
      message: 'running',
      toolId: 'tool.image.convert',
      status: 'running',
      progress: {
        current: 0,
        total: 1,
        stage: 'running',
        message: 'Working on your image',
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
      toolId: 'tool.image.convert',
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
          message: 'conversion successful',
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
    formatSupport = createFakeFormatSupport();
    wailsSpy = {
      planJob: vi.fn().mockName('Wails.planJob'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
      getThumbnail: vi.fn().mockName('Wails.getThumbnail'),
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
        files: paths.map((path) => fileInfo(path)),
      }),
    );
    wailsSpy.getThumbnail.mockResolvedValue(null);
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
      imports: [ImageConverter],
      providers: [
        { provide: Wails, useValue: wailsSpy },
        { provide: FormatSupportService, useValue: formatSupport },
      ],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(ImageConverter);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('registers its controller as the active page for shortcuts', () => {
    // Every page gets the page shortcuts by constructing its controller inside
    // the component, without passing anything extra.
    const shortcuts = TestBed.inject(ShortcutService);
    expect(shortcuts.activePageTarget()?.toolId).toBe('tool.image.convert');
  });

  it('plans a single image with the default WebP preset', async () => {
    component.onPathsSelected(['/tmp/photo.jpg']);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.image.convert');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/photo.jpg']);
    expect(request.outputDir).toBe('');
    expect(request.options['format']).toBe('webp');
    expect(request.options['quality']).toBe(80);
    expect(request.options['width']).toBeUndefined();
    expect(request.options['longestEdge']).toBeUndefined();
    expect(request.options['rotate']).toBeUndefined();
    expect(request.options['flipH']).toBeUndefined();
    expect(request.options['flipV']).toBeUndefined();
    expect(request.options['stripMetadata']).toBeUndefined();
    expect(component.fileItems()[0].name).toBe('photo.jpg');
    expect(component.fileItems()[0].meta).toBe('2 KB · 640 × 480');
  });

  it('plans a batch and labels the primary action with the count', async () => {
    component.onPathsSelected(['/tmp/a.png', '/tmp/b.jpg']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/a.png', '/tmp/b.jpg']);
    expect(component.plan()?.outputs.length).toBe(2);
    expect(component.primaryLabel()).toBe('Convert 2 images');
  });

  it('sends the JPEG preset format and quality', async () => {
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectPreset('jpeg');
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['format']).toBe('jpeg');
    expect(request.options['quality']).toBe(85);
    expect(component.primaryLabel()).toBe('Convert 1 image');
  });

  it('runs directly from the plan without a validate step', async () => {
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-1',
      status: 'queued',
    });

    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.image.convert');
    expect(request.options['format']).toBe('webp');
    expect(wailsSpy.validateJob).not.toHaveBeenCalled();
    expect(component.isPolling()).toBe(true);
    expect(component.activeJobId()).toBe('job-1');
    fixture.destroy();
  });

  it('shows the terminal result, loads output sizes and opens files', async () => {
    const inputPath = '/tmp/in/photo.png';
    const outputPath = '/tmp/in/photo.webp';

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
    await vi.advanceTimersByTimeAsync(1000);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.jobResult()?.status).toBe('success');
    expect(component.terminalJob()).not.toBeNull();
    expect(component.isPolling()).toBe(false);
    expect(component.activeJobId()).toBe('');

    const inspectedPaths = vi
      .mocked(wailsSpy.inspectFiles)
      .mock.calls.map((args) => args[0] as string[]);
    expect(inspectedPaths.some((paths) => paths.includes(outputPath))).toBe(
      true,
    );
    expect(component.outputInfos()[outputPath].sizeBytes).toBe(2048);

    component.onOpen(outputPath);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.openPath).toHaveBeenCalledWith(outputPath);
  });

  it('rejects unsupported extensions with a notice', async () => {
    component.onPathsSelected(['/tmp/one.heic', '/tmp/two.heic']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual([]);
    expect(component.fileItems()).toEqual([]);
    expect(component.notice()?.text).toBe(
      "2 files weren't added. HEIC isn't supported.",
    );
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  });

  it('uses the chosen output folder in the plan request', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);
    const callsBefore = vi.mocked(wailsSpy.planJob).mock.calls.length;

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);
    expect(component.destinationLabel()).toBe('/tmp/out');

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.outputDir).toBe('/tmp/out');
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(callsBefore + 1);
  });

  it('seeds a new session with the saved default output folder', async () => {
    TestBed.inject(PreferencesService).setDefaultOutputDir('/tmp/library');

    const seededFixture = TestBed.createComponent(ImageConverter);
    const seededComponent = seededFixture.componentInstance;
    detectChanges(seededFixture);

    expect(seededComponent.outputDir()).toBe('/tmp/library');
    expect(seededComponent.isDefaultDestination()).toBe(false);
    expect(seededComponent.destinationLabel()).toBe('/tmp/library');

    seededComponent.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    expect(lastPlanRequest().outputDir).toBe('/tmp/library');

    seededFixture.destroy();
  });

  it('keeps each input format with the Original preset', async () => {
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectPreset('original');
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['format']).toBe('auto');
    expect(request.options['quality']).toBe(85);
    expect(component.format()).toBe('auto');
    expect(component.outputBadgeLabel()).toBe('Original');
  });

  it('overrides the preset with the advanced format select', async () => {
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onFormatChange(inputEvent('avif'));
    await vi.advanceTimersByTimeAsync(0);

    expect(lastPlanRequest().options['format']).toBe('avif');
    expect(component.outputBadgeLabel()).toBe('AVIF');

    component.onFormatChange(inputEvent('tiff'));
    await vi.advanceTimersByTimeAsync(0);

    expect(lastPlanRequest().options['format']).toBe('tiff');
    expect(component.outputBadgeLabel()).toBe('TIFF');

    component.onFormatChange(inputEvent('webp'));
    await vi.advanceTimersByTimeAsync(0);

    expect(component.isPresetActive(IMAGE_PRESETS[1])).toBe(true);
  });

  it('sends longestEdge only for the longest edge resize mode', async () => {
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onResizeModeChange(inputEvent('longestEdge'));
    await vi.advanceTimersByTimeAsync(0);
    component.onLongestEdgeInput(inputEvent('1600'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    let request = lastPlanRequest();
    expect(request.options['longestEdge']).toBe(1600);
    expect(request.options['width']).toBeUndefined();

    component.onResizeModeChange(inputEvent('none'));
    await vi.advanceTimersByTimeAsync(0);

    request = lastPlanRequest();
    expect(request.options['longestEdge']).toBeUndefined();
    expect(request.options['width']).toBeUndefined();
  });

  it('sends width only for the exact width resize mode', async () => {
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onResizeModeChange(inputEvent('width'));
    await vi.advanceTimersByTimeAsync(0);
    component.onWidthInput(inputEvent('800'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    let request = lastPlanRequest();
    expect(request.options['width']).toBe(800);
    expect(request.options['longestEdge']).toBeUndefined();

    component.onResizeModeChange(inputEvent('none'));
    await vi.advanceTimersByTimeAsync(0);

    request = lastPlanRequest();
    expect(request.options['width']).toBeUndefined();
  });

  it('sends metadata and transform options only when enabled', async () => {
    component.onPathsSelected(['/tmp/a.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onStripMetadataToggle(checkedEvent(true));
    component.onRotateChange(inputEvent('90'));
    component.onFlipToggle('h', checkedEvent(true));
    component.onFlipToggle('v', checkedEvent(true));
    await vi.advanceTimersByTimeAsync(0);

    let request = lastPlanRequest();
    expect(request.options['stripMetadata']).toBe(true);
    expect(request.options['rotate']).toBe(90);
    expect(request.options['flipH']).toBe(true);
    expect(request.options['flipV']).toBe(true);

    component.resetAdvanced();
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    request = lastPlanRequest();
    expect(request.options['stripMetadata']).toBeUndefined();
    expect(request.options['rotate']).toBeUndefined();
    expect(request.options['flipH']).toBeUndefined();
    expect(request.options['flipV']).toBeUndefined();
    expect(request.options['format']).toBe('webp');
  });

  it('summarizes the saved bytes after a terminal job', async () => {
    const inputPath = '/tmp/in/photo.png';
    const outputPath = '/tmp/in/photo.webp';
    const inputBytes = 200 * 1024;
    const outputBytes = 136 * 1024;
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map((path) =>
          fileInfo(path, path === outputPath ? outputBytes : inputBytes),
        ),
      }),
    );
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('job-savings', inputPath, outputPath),
    );

    component.onPathsSelected([inputPath]);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(1000);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.inputTotalBytes()).toBe(inputBytes);
    expect(component.outputTotalBytes()).toBe(outputBytes);
    expect(component.savingsSummary()).toBe('Saved 64 KB (32%)');

    detectChanges(fixture);
    expect(fixture.nativeElement.textContent).toContain('Saved 64 KB (32%)');
  });

  it('reports when the output is larger than the input', async () => {
    const inputPath = '/tmp/in/photo.png';
    const outputPath = '/tmp/in/photo.webp';
    const inputBytes = 200 * 1024;
    const outputBytes = 240 * 1024;
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map((path) =>
          fileInfo(path, path === outputPath ? outputBytes : inputBytes),
        ),
      }),
    );
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('job-growth', inputPath, outputPath),
    );

    component.onPathsSelected([inputPath]);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(1000);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.savingsSummary()).toBe('Output is 40 KB larger');
  });

  it('consumes queued drop intake paths on init', async () => {
    TestBed.inject(DropIntakeService).queue('/image-converter', [
      '/tmp/queued-one.png',
      '/tmp/queued-two.jpg',
    ]);

    const queuedFixture = TestBed.createComponent(ImageConverter);
    detectChanges(queuedFixture);
    await vi.advanceTimersByTimeAsync(0);

    expect(queuedFixture.componentInstance.selectedPaths()).toEqual([
      '/tmp/queued-one.png',
      '/tmp/queued-two.jpg',
    ]);
    expect(wailsSpy.planJob).toHaveBeenCalled();

    queuedFixture.destroy();
  });

  it('remembers the last options and reapplies them on a fresh page', async () => {
    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onFormatChange(inputEvent('jpeg'));
    component.onRotateChange(inputEvent('90'));
    component.onStripMetadataToggle(checkedEvent(true));
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    const recreated = TestBed.createComponent(ImageConverter);
    detectChanges(recreated);
    await vi.advanceTimersByTimeAsync(0);

    const page = recreated.componentInstance;
    expect(page.format()).toBe('jpeg');
    expect(page.rotate()).toBe(90);
    expect(page.stripMetadata()).toBe(true);

    recreated.destroy();
  });

  it('resumes an active job after navigation', async () => {
    const task: ActivityTask = {
      id: 'job-resumed',
      kind: 'tool',
      title: 'Image Convert',
      route: '/image-converter',
      toolId: 'tool.image.convert',
      status: 'running',
      stage: 'convert',
      message: 'Converting 1 of 2',
      current: 1,
      total: 2,
      percent: 50,
      startedAt: 1,
      endedAt: null,
      etaSeconds: 3,
      inputCount: 2,
      outputCount: 0,
      errorMessage: '',
    };
    const activity = TestBed.inject(ActivityService);
    vi.spyOn(activity, 'activeJobForTool').mockReturnValue(task);

    const resumedFixture = TestBed.createComponent(ImageConverter);
    detectChanges(resumedFixture);
    await vi.advanceTimersByTimeAsync(0);

    const resumed = resumedFixture.componentInstance;
    expect(resumed.activeJobId()).toBe('job-resumed');
    expect(resumed.jobResult()?.status).toBe('running');
    expect(resumed.isPolling()).toBe(true);

    resumedFixture.destroy();
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Convertir');
    expect(title).toContain('imágenes');
    expect(
      element.querySelector('#image-resize-mode option[value="none"]')
        ?.textContent,
    ).toContain('Ninguno');
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir archivos');
  });

  it('offers run again after a run and repeats the same request once confirmed', async () => {
    const inputPath = '/tmp/in/photo.png';
    const outputPath = '/tmp/in/photo.webp';
    let runs = 0;

    wailsSpy.runJob.mockImplementation(() => {
      runs += 1;
      return Promise.resolve({
        success: true,
        message: 'queued',
        jobId: runs === 1 ? 'job-first' : 'job-again',
        status: 'queued',
      });
    });
    wailsSpy.getJobStatus.mockImplementation((jobId: string) =>
      Promise.resolve(
        jobId === 'job-first'
          ? terminalStatus('job-first', inputPath, outputPath)
          : runningStatus(jobId),
      ),
    );

    component.onPathsSelected([inputPath]);
    await vi.advanceTimersByTimeAsync(0);
    const planned = lastPlanRequest();

    detectChanges(fixture);
    expect(fixture.nativeElement.querySelector('.result-run-again')).toBeNull();

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const runAgain = fixture.nativeElement.querySelector(
      '.result-run-again',
    ) as HTMLButtonElement;
    expect(runAgain).not.toBeNull();

    runAgain.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.planJob).toHaveBeenCalledWith(planned);
    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);

    (
      fixture.nativeElement.querySelector(
        '.result-run-again-confirm',
      ) as HTMLButtonElement
    ).click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(2);
    expect(vi.mocked(wailsSpy.runJob).mock.lastCall![0]).toEqual(planned);
    expect(component.activeJobId()).toBe('job-again');
    expect(component.isPolling()).toBe(true);
    expect(component.selectedPaths()).toEqual([inputPath]);
  });

  it('round-trips the advanced disclosure state', () => {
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

  it('accepts HEIC when the runtime probe can read it', async () => {
    formatSupport.readHEIF.set(true);
    component.onPathsSelected(['/tmp/photo.heic']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/photo.heic']);
    expect(wailsSpy.planJob).toHaveBeenCalled();
  });

  it('disables the AVIF option and explains when the build cannot write it', () => {
    formatSupport.writeAVIF.set(false);
    detectChanges(fixture);

    const option = (fixture.nativeElement as HTMLElement).querySelector(
      'option[value="avif"]',
    ) as HTMLOptionElement;
    expect(option.disabled).toBe(true);
    expect(option.textContent).toContain('unavailable in this build');
  });

  it('shows AVIF quality and speed only for AVIF', async () => {
    formatSupport.writeAVIF.set(true);
    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    component.onFormatChange(inputEvent('avif'));
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('#image-avif-quality')).not.toBeNull();
    expect(element.querySelector('#image-avif-speed')).not.toBeNull();
    expect(element.querySelector('#image-quality')).toBeNull();

    component.onFormatChange(inputEvent('webp'));
    detectChanges(fixture);

    expect(element.querySelector('#image-avif-quality')).toBeNull();
    expect(element.querySelector('#image-quality')).not.toBeNull();
  });
});
