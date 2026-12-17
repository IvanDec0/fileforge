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

import { PdfCrop } from './pdf-crop';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobProgressEvent,
  JobRequest,
  JobResultItem,
  JobResult,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('PdfCrop', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfCrop>;
  let component: PdfCrop;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function fileInfo(
    path: string,
    pageSize?: {
      width: number;
      height: number;
    },
  ): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    const info: FileInfo = {
      path,
      name,
      directory: '/tmp',
      extension: 'pdf',
      sizeBytes: 2 * 1024 * 1024,
      kind: 'pdf',
      pageCount: 4,
      exists: true,
    };
    if (pageSize) {
      info.pageWidthPoints = pageSize.width;
      info.pageHeightPoints = pageSize.height;
    }
    return info;
  }

  function firstDir(path: string): string {
    const index = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'));
    return index > 0 ? path.slice(0, index) : '';
  }

  function fileStem(path: string): string {
    const name = path.split(/[\\/]/).pop() ?? 'document';
    return name.replace(/\.pdf$/i, '');
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const outputs = request.inputPaths.map((inputPath) => {
      const dir = request.outputDir || firstDir(inputPath);
      const name = `${fileStem(inputPath)}_cropped.pdf`;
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
        toolId: 'tool.pdf.crop',
        status: jobStatus,
        progress: {
          current: jobStatus === 'running' ? 1 : items.length,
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
      jobId: 'job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockImplementation((jobId: string) =>
      Promise.resolve(status(jobId, 'running', [])),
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

    await TestBed.configureTestingModule({
      imports: [PdfCrop],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfCrop);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('plans one PDF as single with the default Small preset', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = lastPlanRequest();
    expect(request.toolId).toBe('tool.pdf.crop');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/a.pdf']);
    expect(request.outputDir).toBe('');
    expect(request.options['cropPreset']).toBe('small');
    expect(request.options['pageSelection']).toBe('');
    expect(request.options['margins']).toBeUndefined();

    expect(component.plan()?.outputs[0]).toEqual(
      expect.objectContaining({
        outputPath: '/tmp/a_cropped.pdf',
        outputKind: 'file',
        outputCount: 1,
      }),
    );
    expect(component.primaryLabel()).toBe('Crop 1 PDF');
    expect(component.canRun()).toBe(true);
    expect(primaryButton().disabled).toBe(false);
  });

  it('switches to batch automatically for two PDFs', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    component.onPathsSelected(['/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = lastPlanRequest();
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
    expect(
      component.plan()?.outputs.map((output) => output.outputPath),
    ).toEqual(['/tmp/a_cropped.pdf', '/tmp/b_cropped.pdf']);
    expect(component.primaryLabel()).toBe('Crop 2 PDFs');
    expect(primaryButton().disabled).toBe(false);
  });

  it('refreshes the plan when the preset changes', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);

    component.selectPreset('medium');
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.planJob).toHaveBeenCalledTimes(2);
    expect(lastPlanRequest().options['cropPreset']).toBe('medium');

    component.selectPreset('none');
    await vi.advanceTimersByTimeAsync(0);
    expect(lastPlanRequest().options['cropPreset']).toBe('none');
    expect(component.activePresetLabel()).toBe('None');
    expect(component.canRun()).toBe(true);
  });

  it('blocks Custom without margins and sends valid margins', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectPreset('custom');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.isCustom()).toBe(true);
    expect(component.marginsValid()).toBe(false);
    expect(component.canRun()).toBe(false);
    expect(primaryButton().disabled).toBe(true);
    expect(component.actionHelper()).toContain('Enter all four margins');
    expect(
      fixture.nativeElement.querySelectorAll('.advanced-grid input').length,
    ).toBe(4);

    component.onMarginInput('top', inputEvent('12'));
    component.onMarginInput('right', inputEvent('8'));
    component.onMarginInput('bottom', inputEvent('6'));
    component.onMarginInput('left', inputEvent('4'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.marginsValid()).toBe(true);
    expect(component.canRun()).toBe(true);
    expect(primaryButton().disabled).toBe(false);
    expect(lastPlanRequest().options['cropPreset']).toBe('custom');
    expect(lastPlanRequest().options['margins']).toEqual({
      top: 12,
      right: 8,
      bottom: 6,
      left: 4,
    });
  });

  it('sends all pages as an empty selection and custom ranges otherwise', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    expect(lastPlanRequest().options['pageSelection']).toBe('');

    component.selectPageMode('ranges');
    await vi.advanceTimersByTimeAsync(0);
    expect(component.rangesRequired()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();

    component.onRangesInput(inputEvent('1-3,5'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(lastPlanRequest().options['pageSelection']).toBe('1-3,5');
    expect(component.rangesRequired()).toBe(false);
    expect(component.canRun()).toBe(true);

    component.onRangesInput(inputEvent(''));
    await vi.advanceTimersByTimeAsync(0);
    expect(component.rangesRequired()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
  });

  it('plans and runs without a validation step, then observes', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(2);
    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.crop');
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
    expect(request.options['cropPreset']).toBe('small');
    expect(
      (
        wailsSpy as unknown as {
          validateJob?: unknown;
        }
      ).validateJob,
    ).toBeUndefined();
    expect(wailsSpy.getJobStatus).toHaveBeenCalled();
    expect(component.isPolling()).toBe(true);
    expect(component.activeJobId()).toBe('job-1');
  });

  it('inspects terminal results and opens the cropped file', async () => {
    const completed = status('job-2', 'success', [
      {
        inputPath: '/tmp/a.pdf',
        outputPath: '/tmp/a_cropped.pdf',
        outputs: ['/tmp/a_cropped.pdf'],
        outputCount: 1,
        success: true,
        message: 'PDF crop successful',
      },
    ]);

    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-2',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(completed);

    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.terminalJob()?.status).toBe('success');
    expect(fixture.nativeElement.textContent).toContain('1 PDF cropped');

    const inspectedPaths = vi
      .mocked(wailsSpy.inspectFiles)
      .mock.calls.map((args) => args[0] as string[]);
    expect(
      inspectedPaths.some((paths) => paths.includes('/tmp/a_cropped.pdf')),
    ).toBe(true);

    const openButton = fixture.nativeElement.querySelector(
      '.result-open',
    ) as HTMLButtonElement;
    openButton.click();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.openPath).toHaveBeenCalledWith('/tmp/a_cropped.pdf');
  });

  it('uses the chosen destination folder in the plan', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.destinationLabel()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);
    expect(lastPlanRequest().outputDir).toBe('/tmp/out');
    expect(component.plan()?.outputs[0].outputPath).toBe(
      '/tmp/out/a_cropped.pdf',
    );

    component.useOriginalFolders();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('');
    expect(component.destinationLabel()).toBe('Next to each PDF');
    expect(lastPlanRequest().outputDir).toBe('');
  });

  it('rejects non-PDFs and duplicates with a notice', async () => {
    component.onPathsSelected(['/tmp/notes.txt', '/tmp/a.pdf', '/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/a.pdf']);
    expect(component.notice()?.text).toContain('notes.txt');
    expect(component.notice()?.text).toContain("isn't a PDF");
    expect(component.notice()?.text).toContain(
      'a.pdf is already in the queue.',
    );
  });

  it('shows PDF metadata in the queue and an optional first-page preview', async () => {
    wailsSpy.getThumbnail.mockImplementation((_path: string, size?: number) =>
      Promise.resolve(size === 220 ? 'data:image/webp;base64,preview' : null),
    );

    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.fileItems()[0].meta).toContain('2 MB');
    expect(component.fileItems()[0].meta).toContain('4 pages');
    expect(
      fixture.nativeElement.querySelector('.preview-image'),
    ).not.toBeNull();
    expect(component.previewNote()).toContain('First page of a.pdf');
  });

  it('shows a crop overlay with preset margins scaled to the page size', async () => {
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map((path) => fileInfo(path, { width: 300, height: 400 })),
      }),
    );
    wailsSpy.getThumbnail.mockImplementation((_path: string, size?: number) =>
      Promise.resolve(size === 220 ? 'data:image/webp;base64,preview' : null),
    );

    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.previewPageSize()).toEqual({ width: 300, height: 400 });
    expect(component.previewAspectRatio()).toBe('300 / 400');
    expect(component.previewMarginsLabel()).toBe('10 pt');
    expect(component.previewInsets().left).toBeCloseTo((10 / 300) * 100, 5);
    expect(component.previewInsets().right).toBeCloseTo((10 / 300) * 100, 5);
    expect(component.previewInsets().top).toBeCloseTo((10 / 400) * 100, 5);
    expect(component.previewInsets().bottom).toBeCloseTo((10 / 400) * 100, 5);
    expect(component.previewInsets().dimmed).toBe(true);
    expect(component.previewInsets().fullPage).toBe(false);

    const frame = fixture.nativeElement.querySelector(
      '.preview-frame',
    ) as HTMLElement;
    expect(frame.style.aspectRatio).toBe('300 / 400');
    const region = fixture.nativeElement.querySelector(
      '.crop-region',
    ) as HTMLElement;
    expect(region.getAttribute('aria-hidden')).toBe('true');
    expect(region.style.top).toContain('%');
    expect(region.style.left).toContain('%');
    expect(fixture.nativeElement.textContent).toContain(
      'Approximate crop preview',
    );

    component.selectPreset('none');
    detectChanges(fixture);
    expect(component.previewMarginsLabel()).toBe('0 pt');
    expect(component.previewInsets().dimmed).toBe(false);
    expect(component.previewInsets().fullPage).toBe(true);

    component.selectPreset('large');
    detectChanges(fixture);
    expect(component.previewInsets().left).toBeCloseTo((40 / 300) * 100, 5);
    expect(component.previewInsets().top).toBeCloseTo((40 / 400) * 100, 5);
  });

  it('updates the overlay live for custom margins', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectPreset('custom');
    await vi.advanceTimersByTimeAsync(0);
    component.onMarginInput('top', inputEvent('20'));
    component.onMarginInput('right', inputEvent('10'));
    component.onMarginInput('bottom', inputEvent('5'));
    component.onMarginInput('left', inputEvent('10'));
    detectChanges(fixture);

    expect(component.previewMarginsLabel()).toBe('T 20 · R 10 · B 5 · L 10');
    expect(component.previewInsets().top).toBeCloseTo((20 / 842) * 100, 5);
    expect(component.previewInsets().right).toBeCloseTo((10 / 595) * 100, 5);
    expect(component.previewInsets().bottom).toBeCloseTo((5 / 842) * 100, 5);
    expect(component.previewInsets().left).toBeCloseTo((10 / 595) * 100, 5);

    component.onMarginInput('top', inputEvent('100'));
    detectChanges(fixture);

    expect(component.previewInsets().top).toBeCloseTo((100 / 842) * 100, 5);
    expect(component.previewMarginsLabel()).toContain('T 100');

    component.onMarginInput('top', inputEvent(''));
    detectChanges(fixture);

    expect(component.previewInsets().fullPage).toBe(true);
    expect(component.previewInsets().dimmed).toBe(false);
  });

  it('falls back to A4 when the page size is unknown', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.previewPageSize()).toEqual({ width: 595, height: 842 });
    expect(component.previewAspectRatio()).toBe('595 / 842');
    expect(component.previewInsets().left).toBeCloseTo((10 / 595) * 100, 5);
    expect(component.previewInsets().top).toBeCloseTo((10 / 842) * 100, 5);
  });

  it('renders the workbench header and no legacy confirmation flow', () => {
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('.eyebrow')?.textContent).toContain('PDF');
    expect(element.querySelector('.page-title')?.textContent).toContain('PDF');
    expect(element.querySelector('.page-title')?.textContent).toContain('Crop');
    expect(element.querySelectorAll('.page-head a').length).toBe(0);

    const text = element.textContent as string;
    expect(text).toContain(
      'Trim page margins with presets or exact values. Everything runs on this machine.',
    );
    expect(element.querySelector('.modal-backdrop')).toBeNull();
    expect(element.querySelector('.modal-card')).toBeNull();
    expect(element.querySelector('#jobMode')).toBeNull();
    expect(element.querySelector('#outputPath')).toBeNull();

    const legacy = component as unknown as Record<string, unknown>;
    expect(legacy['validate']).toBeUndefined();
    expect(legacy['panelFields']).toBeUndefined();
    expect(legacy['showRunSummaryConfirmation']).toBeUndefined();
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Recortar');
    expect(title).toContain('PDF');

    const presets = Array.from(
      element.querySelectorAll('.preset-card'),
    ) as HTMLElement[];
    expect(presets[0].textContent).toContain('Pequeño');
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir PDF');
  });
});
