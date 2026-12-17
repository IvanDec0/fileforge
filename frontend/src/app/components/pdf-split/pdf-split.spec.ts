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
import { By } from '@angular/platform-browser';
import { Subject } from 'rxjs';

import { PdfSplit } from './pdf-split';
import { PdfSplitPreview } from './pdf-split-preview';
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

describe('PdfSplit', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfSplit>;
  let component: PdfSplit;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp',
      extension: 'pdf',
      sizeBytes: 2 * 1024 * 1024,
      kind: 'pdf',
      pageCount: 4,
      exists: true,
    };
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
      const name = `${fileStem(inputPath)}_pages`;
      return {
        inputPath,
        outputPath: dir ? `${dir}/${name}` : name,
        outputKind: 'directory',
        outputCount: 3,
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
        toolId: 'tool.pdf.split',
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
      getPdfPreviewSource: vi.fn().mockName('Wails.getPdfPreviewSource'),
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
    wailsSpy.getPdfPreviewSource.mockResolvedValue({
      success: false,
      message: 'Preview disabled in tests.',
    });

    await TestBed.configureTestingModule({
      imports: [PdfSplit],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfSplit);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('plans one PDF as single and two PDFs as batch', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.split');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/a.pdf']);
    expect(request.outputDir).toBe('');
    expect(request.options['strategy']).toBe('every_page');
    expect(request.options['ranges']).toBeUndefined();
    expect(component.plan()?.outputs[0]).toEqual(
      expect.objectContaining({
        outputPath: '/tmp/a_pages',
        outputKind: 'directory',
        outputCount: 3,
      }),
    );
    expect(component.primaryLabel()).toBe('Split 1 PDF');
    expect(component.canRun()).toBe(true);
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(false);

    component.onPathsSelected(['/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
    expect(component.plan()?.outputs.length).toBe(2);
    expect(component.plan()?.outputs[1].outputPath).toBe('/tmp/b_pages');
    expect(component.primaryLabel()).toBe('Split 2 PDFs');
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(false);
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

  it('shows PDF metadata and thumbnails in the queue', async () => {
    wailsSpy.getThumbnail.mockResolvedValue('data:image/png;base64,abc');

    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.fileItems()[0].meta).toContain('2 MB');
    expect(component.fileItems()[0].meta).toContain('4 pages');
    expect(
      fixture.nativeElement.querySelector('.file-queue-image'),
    ).not.toBeNull();
  });

  it('shows the resulting-files preview only when PDFs are selected', async () => {
    expect(
      fixture.nativeElement.querySelector('app-pdf-split-preview'),
    ).toBeNull();

    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(
      fixture.nativeElement.querySelector('app-pdf-split-preview'),
    ).not.toBeNull();
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Resulting files');
    expect(text).toContain('Preview every file the split will create.');
  });

  it('sends the chosen strategy and ranges in the plan request', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectStrategy('ranges');
    await vi.advanceTimersByTimeAsync(0);
    expect(component.plan()).toBeNull();

    component.onRangesInput({
      target: { value: '1-3,5' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.mode).toBe('batch');
    expect(request.options).toEqual(
      expect.objectContaining({ strategy: 'ranges', ranges: '1-3,5' }),
    );

    component.selectStrategy('every_page');
    await vi.advanceTimersByTimeAsync(0);

    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['strategy']).toBe('every_page');
    expect(request.options['ranges']).toBeUndefined();
  });

  it('disables the primary action until page ranges are entered', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectStrategy('ranges');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.rangesRequired()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toContain('Enter the page ranges');
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(true);

    component.onRangesInput({
      target: { value: '1-2' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.rangesRequired()).toBe(false);
    expect(component.canRun()).toBe(true);
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(false);
  });

  it('offers a selected-pages strategy with a selectable preview and no ranges input', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const presets = Array.from(
      fixture.nativeElement.querySelectorAll('.strategy-card'),
    ) as HTMLElement[];
    expect(presets.length).toBe(5);
    expect(presets[2].textContent).toContain('Selected pages');
    expect(presets[2].textContent).toContain(
      'Pick pages; consecutive ones group together',
    );
    expect(presets[3].textContent).toContain('Pages per file');
    expect(presets[3].textContent).toContain('Split every N pages.');
    expect(presets[4].textContent).toContain('Bookmarks');
    expect(presets[4].textContent).toContain(
      'One file per top-level bookmark.',
    );

    component.selectStrategy('selected');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(fixture.nativeElement.querySelector('#pdf-split-ranges')).toBeNull();

    const preview = fixture.debugElement.query(By.directive(PdfSplitPreview))
      .componentInstance as PdfSplitPreview;
    expect(preview.strategy).toBe('selected');
    expect(preview.selectable).toBe(true);
    expect(component.activeStrategyLabel()).toBe('Selected pages');
  });

  it('plans pages per file with the default chunk size of 5', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectStrategy('pages_per_file');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['strategy']).toBe('pages_per_file');
    expect(request.options['pagesPerFile']).toBe(5);
    expect(request.options['ranges']).toBeUndefined();
    expect(component.pagesPerFileInvalid()).toBe(false);
    expect(component.canRun()).toBe(true);
    expect(component.primaryLabel()).toBe('Split 1 PDF into 3 parts');

    const preview = fixture.debugElement.query(By.directive(PdfSplitPreview))
      .componentInstance as PdfSplitPreview;
    expect(preview.strategy).toBe('pages_per_file');
    expect(preview.pagesPerFile).toBe(5);

    component.onPagesPerFileInput({
      target: { value: '12' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['pagesPerFile']).toBe(12);
  });

  it('blocks the action and clears the plan for invalid chunk sizes', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectStrategy('pages_per_file');
    await vi.advanceTimersByTimeAsync(0);

    component.onPagesPerFileInput({
      target: { value: '0' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.pagesPerFileInvalid()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(component.actionHelper()).toBe(
      'Enter a whole number of pages from 1 to 1000.',
    );
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(true);

    component.onPagesPerFileInput({
      target: { value: '1001' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.pagesPerFileInvalid()).toBe(true);
    expect(component.canRun()).toBe(false);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('plans bookmarks without extra split options', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectStrategy('bookmarks');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.mode).toBe('batch');
    expect(request.options['strategy']).toBe('bookmarks');
    expect(request.options['pagesPerFile']).toBeUndefined();
    expect(request.options['ranges']).toBeUndefined();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain(
      "Uses the PDF's top-level outline. If it has no bookmarks, the plan will explain what to do.",
    );
    expect(component.activeStrategyLabel()).toBe('Bookmarks');

    const preview = fixture.debugElement.query(By.directive(PdfSplitPreview))
      .componentInstance as PdfSplitPreview;
    expect(preview.strategy).toBe('bookmarks');
  });

  it('blocks the split when the PDF has no bookmarks', async () => {
    wailsSpy.planJob.mockResolvedValue({
      success: false,
      message: 'PDF has no bookmarks to split by',
      outputs: [],
      error: {
        code: 'VALIDATION_INVALID_INPUT',
        detail_code: 'PDF_SPLIT_NO_BOOKMARKS',
        message: 'PDF has no bookmarks to split by',
      },
    });

    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectStrategy('bookmarks');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.planBlocked()).toBe(true);
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('This PDF has no bookmarks.');
    expect(text).toContain('Choose Every page');
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(true);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('groups consecutive picked pages into backend ranges', () => {
    expect(component.pagesToRanges([1, 2, 3, 5, 7, 8])).toBe('1-3,5,7-8');
    expect(component.pagesToRanges([3, 1, 2, 2])).toBe('1-3');
    expect(component.pagesToRanges([])).toBe('');
  });

  it('plans picked pages as ranges while keeping the selected badge', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectStrategy('selected');
    await vi.advanceTimersByTimeAsync(0);

    component.onSelectedPagesChange([1, 2, 4]);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual(
      expect.objectContaining({ strategy: 'ranges', ranges: '1-2,4' }),
    );
    expect(component.strategy()).toBe('selected');
    expect(component.activeStrategyLabel()).toBe('Selected pages');
    expect(component.plan()?.outputs.length).toBe(1);
    expect(component.primaryLabel()).toBe('Split 1 PDF into 2 parts');
  });

  it('disables the split and clears the plan without picked pages', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectStrategy('selected');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.selectionRequired()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(component.actionHelper()).toBe(
      'Select at least one page to build the split.',
    );
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(true);

    component.onSelectedPagesChange([2, 1]);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.selectedPages()).toEqual([1, 2]);
    expect(component.selectionRequired()).toBe(false);
    expect(component.canRun()).toBe(true);
    expect(component.primaryLabel()).toBe('Split 1 PDF into 1 part');
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(false);

    component.onSelectedPagesChange([]);
    detectChanges(fixture);

    expect(component.plan()).toBeNull();
    expect(component.canRun()).toBe(false);
  });

  it('runs a picked-pages split with the built ranges', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectStrategy('selected');
    component.onSelectedPagesChange([1, 2, 4]);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual(
      expect.objectContaining({ strategy: 'ranges', ranges: '1-2,4' }),
    );
  });

  it('keeps the plan as the source of truth when ranges are rejected', async () => {
    wailsSpy.planJob.mockResolvedValue({
      success: false,
      message: 'range out of bounds',
      outputs: [],
      error: {
        code: 'VALIDATION_INVALID_INPUT',
        detail_code: 'PDF_SPLIT_RANGE_OUT_OF_BOUNDS',
        message: 'Page range 9-12 is outside this PDF (4 pages).',
      },
    });

    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectStrategy('ranges');
    component.onRangesInput({
      target: { value: '9-12' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.plan()?.success).toBe(false);
    expect(component.planBlocked()).toBe(true);
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(true);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('plans and runs without a validation step, then observes', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.split');
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
    expect(wailsSpy.planJob).toHaveBeenCalledTimes(2);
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

  it('renders a grouped result for a large split and reveals the folder', async () => {
    const outputs = Array.from(
      { length: 6 },
      (_, index) => `/tmp/a_pages/page_${index + 1}.pdf`,
    );
    const completed = status('job-2', 'success', [
      {
        inputPath: '/tmp/a.pdf',
        outputPath: '/tmp/a_pages',
        outputs,
        outputCount: 6,
        success: true,
        message: 'PDF split successful: generated 6 files',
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
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('1 PDF split');
    expect(text).toContain('6 files in a_pages');
    expect(text).not.toContain('page_1.pdf');
    expect(fixture.nativeElement.querySelectorAll('.result-row').length).toBe(
      1,
    );

    const inspectedPaths = vi
      .mocked(wailsSpy.inspectFiles)
      .mock.calls.map((args) => args[0] as string[]);
    expect(
      inspectedPaths.some((paths) => paths.includes('/tmp/a_pages/page_1.pdf')),
    ).toBe(false);

    const showFolder = fixture.nativeElement.querySelector(
      '.result-show-folder',
    ) as HTMLButtonElement;
    showFolder.click();

    expect(wailsSpy.revealInFolder).toHaveBeenCalledWith('/tmp/a_pages');
  });

  it('uses the chosen destination folder in the plan', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.destinationLabel()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);

    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.outputDir).toBe('/tmp/out');
    expect(
      component.plan()?.outputs.map((output) => output.outputPath),
    ).toEqual(['/tmp/out/a_pages', '/tmp/out/b_pages']);

    component.useOriginalFolders();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('');
    expect(component.destinationLabel()).toBe('Next to each PDF');
    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.outputDir).toBe('');
  });

  it('retries only failed inputs with the same strategy, ranges and folder', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-3',
      status: 'queued',
    });
    const partial = status('job-3', 'partial_success', [
      {
        inputPath: '/tmp/a.pdf',
        outputPath: '/tmp/out/a_pages',
        outputs: ['/tmp/out/a_pages/page_1.pdf'],
        outputCount: 1,
        success: true,
        message: 'ok',
      },
      {
        inputPath: '/tmp/b.pdf',
        outputPath: '',
        success: false,
        message: 'The split failed.',
        error: {
          code: 'EXEC_IO_TRANSIENT',
          detail_code: 'PDF_SPLIT_FAILED',
          message: 'The split failed.',
        },
      },
    ]);
    wailsSpy.getJobStatus.mockResolvedValue(partial);

    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectStrategy('ranges');
    component.onRangesInput({
      target: { value: '1-3' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.terminalJob()?.status).toBe('partial_success');

    void component.retryFailed();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(2);
    const retryRequest = vi.mocked(wailsSpy.runJob).mock
      .lastCall![0] as JobRequest;
    expect(retryRequest.inputPaths).toEqual(['/tmp/b.pdf']);
    expect(retryRequest.mode).toBe('single');
    expect(retryRequest.options).toEqual(
      expect.objectContaining({ strategy: 'ranges', ranges: '1-3' }),
    );
    expect(retryRequest.outputDir).toBe('/tmp/out');
  });

  it('renders the workbench header and no legacy validate step', () => {
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('.eyebrow')?.textContent).toContain('PDF');
    expect(element.querySelector('.page-title')?.textContent).toContain('PDF');
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Split',
    );
    expect(element.querySelectorAll('.page-head a').length).toBe(0);

    const text = element.textContent as string;
    expect(text).toContain(
      'Split PDFs by page, explicit ranges, picked pages, page count or bookmarks.',
    );
    expect(text).not.toContain('Split preview');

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
    expect(title).toContain('Dividir');
    expect(title).toContain('PDF');

    const presets = Array.from(
      element.querySelectorAll('.strategy-card'),
    ) as HTMLElement[];
    expect(presets[1].textContent).toContain('Rangos de páginas');
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir PDF');
  });
});
