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
import { EMPTY, Subject } from 'rxjs';

import { PdfOcr } from './pdf-ocr';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobProgress,
  JobRequest,
  JobResultItem,
  JobResult,
  JobStatusResponse,
  OCRCapabilitiesResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('PdfOcr', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfOcr>;
  let component: PdfOcr;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function capabilities(
    overrides: Partial<OCRCapabilitiesResponse> = {},
  ): OCRCapabilitiesResponse {
    return {
      success: true,
      message: 'Local OCR is available with 2 installed languages.',
      available: true,
      pdfToPpm: true,
      tesseract: true,
      pdfToText: true,
      languages: ['eng', 'spa'],
      recommendedLanguage: 'eng',
      ...overrides,
    };
  }

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split(/[\\/]/).pop() ?? path,
      directory: '/tmp/in',
      extension: 'pdf',
      sizeBytes: 512 * 1024,
      kind: 'pdf',
      pageCount: 5,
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
    const sidecar = request.options['textSidecar'] !== false;
    const outputs = request.inputPaths.flatMap((inputPath) => {
      const dir = request.outputDir || firstDir(inputPath);
      const stem = `${fileStem(inputPath)}_ocr`;
      const pdfOutput = {
        inputPath,
        outputPath: dir ? `${dir}/${stem}.pdf` : `${stem}.pdf`,
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      };
      if (!sidecar) {
        return [pdfOutput];
      }
      return [
        pdfOutput,
        {
          inputPath,
          outputPath: dir ? `${dir}/${stem}.txt` : `${stem}.txt`,
          outputKind: 'file',
          outputCount: 1,
          exists: false,
          adjusted: false,
        },
      ];
    });

    return {
      success: true,
      message: 'Ready to OCR 1 PDF.',
      outputs,
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function status(
    jobId: string,
    jobStatus: JobResult['status'],
    items: JobResultItem[],
    progress: Partial<JobProgress> = {},
  ): JobStatusResponse {
    return {
      success: true,
      message: jobStatus,
      found: true,
      result: {
        jobId,
        success: jobStatus === 'success',
        message: jobStatus,
        toolId: 'tool.pdf.ocr',
        status: jobStatus,
        progress: {
          current: items.length,
          total: items.length || 1,
          stage: jobStatus,
          message: jobStatus,
          ...progress,
        },
        items,
        startedAt: 1,
        endedAt: jobStatus === 'running' ? undefined : 2,
      },
    };
  }

  /** Creates the page with the given capabilities and renders the first frame. */
  function create(caps: OCRCapabilitiesResponse = capabilities()): void {
    wailsSpy.getOCRCapabilities.mockResolvedValue(caps);
    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfOcr);
    component = fixture.componentInstance;
    detectChanges(fixture);
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();

    wailsSpy = {
      getOCRCapabilities: vi.fn().mockName('Wails.getOCRCapabilities'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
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
    } as unknown as MockedObject<Wails>;
    (
      wailsSpy as unknown as {
        jobProgress$: unknown;
      }
    ).jobProgress$ = EMPTY;
    jobStateSubject = new Subject<JobResult>();
    (
      wailsSpy as unknown as {
        jobState$: unknown;
      }
    ).jobState$ = jobStateSubject.asObservable();

    wailsSpy.getOCRCapabilities.mockResolvedValue(capabilities());
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map(fileInfo),
      }),
    );
    wailsSpy.planJob.mockImplementation((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'ocr-job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockImplementation((jobId: string) =>
      Promise.resolve(status(jobId, 'running', [])),
    );
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancel requested',
      jobId: 'ocr-job-1',
    });
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    wailsSpy.openPath.mockResolvedValue({ success: true, message: '' });
    wailsSpy.revealInFolder.mockResolvedValue({ success: true, message: '' });

    await TestBed.configureTestingModule({
      imports: [PdfOcr],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();
  });

  afterEach(() => {
    fixture?.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('loads capabilities, selects the recommended language and renders the page', async () => {
    create(
      capabilities({ languages: ['afr', 'eng'], recommendedLanguage: 'eng' }),
    );
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.getOCRCapabilities).toHaveBeenCalled();
    expect(component.capabilities()?.available).toBe(true);
    expect(component.ocrAvailable()).toBe(true);
    expect(component.ocrBlocked()).toBe(false);
    expect(component.language()).toBe('eng');
    expect(component.languages()).toEqual(['afr', 'eng']);

    const select = query<HTMLSelectElement>('#pdf-ocr-language');
    expect(select).not.toBeNull();
    expect(select?.disabled).toBe(false);
    expect(select?.value).toBe('eng');
    expect(select?.options.length).toBe(2);

    expect(
      (query<HTMLInputElement>('#pdf-ocr-sidecar') as HTMLInputElement).checked,
    ).toBe(true);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('PDF OCR');
    expect(text).toContain('Drop scanned PDFs here');
    expect(text).toContain('Writes <name>_ocr.txt next to the searchable PDF.');
    expect(text).toContain(
      'Pages are rasterized at 300 DPI. Vector text is replaced by an image with an invisible text layer.',
    );
    expect(text).not.toContain('Local OCR is unavailable.');
    expect(component.actionHelper()).toBe('Add at least one PDF.');
  });

  it('falls back to the first installed language without a recommendation', async () => {
    create(capabilities({ languages: ['afr'], recommendedLanguage: '' }));
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.language()).toBe('afr');
    expect(component.weakLanguageWarning()).toBe(
      'Only AFR language data is installed. Install eng/spa Tesseract data for better accuracy.',
    );
    expect(fixture.nativeElement.textContent).toContain(
      'Only AFR language data is installed. Install eng/spa Tesseract data for better accuracy.',
    );
  });

  it('shows the danger banner and blocks the run when OCR is unavailable', async () => {
    create(
      capabilities({
        message: 'Local OCR is unavailable: install pdftoppm and tesseract.',
        available: false,
        pdfToPpm: false,
        tesseract: false,
        pdfToText: false,
        languages: [],
        recommendedLanguage: '',
      }),
    );
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.ocrAvailable()).toBe(false);
    expect(component.ocrBlocked()).toBe(true);
    expect(component.missingPieces()).toEqual([
      'pdftoppm',
      'tesseract',
      'Tesseract language data (eng or spa)',
    ]);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Local OCR is unavailable.');
    expect(text).toContain('Missing pdftoppm and tesseract.');
    expect(text).toContain(
      'No Tesseract language data is installed; install eng or spa.',
    );

    component.onPathsSelected(['/tmp/in/scan.pdf']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe(
      'Local OCR is unavailable on this machine.',
    );
    expect(query<HTMLButtonElement>('.action-primary')?.disabled).toBe(true);
    expect(wailsSpy.planJob).not.toHaveBeenCalled();

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('plans with the chosen language and sidecar, and follows both changes', async () => {
    create(
      capabilities({
        languages: ['afr', 'eng', 'spa'],
        recommendedLanguage: 'eng',
      }),
    );
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/scan.pdf']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.ocr');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/in/scan.pdf']);
    expect(request.outputDir).toBe('');
    expect(request.options).toEqual({ language: 'eng', textSidecar: true });
    expect(
      component.plan()?.outputs.map((output) => output.outputPath),
    ).toEqual(['/tmp/in/scan_ocr.pdf', '/tmp/in/scan_ocr.txt']);
    expect(component.primaryLabel()).toBe('OCR 1 PDF');

    component.onLanguageChange({
      target: { value: 'spa' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({ language: 'spa', textSidecar: true });

    component.onSidecarToggle({
      target: { checked: false },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({ language: 'spa', textSidecar: false });
    expect(
      component.plan()?.outputs.map((output) => output.outputPath),
    ).toEqual(['/tmp/in/scan_ocr.pdf']);
    expect(component.sidecar()).toBe(false);
  });

  it('uses batch mode for several PDFs and rejects non-PDF drops', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected([
      '/tmp/in/a.pdf',
      '/tmp/in/b.pdf',
      '/tmp/in/notes.txt',
    ]);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/in/a.pdf', '/tmp/in/b.pdf']);
    expect(component.notice()?.text).toContain("isn't a PDF");
    expect(component.primaryLabel()).toBe('OCR 2 PDFs');
    expect(component.plan()?.outputs.length).toBe(4);
  });

  it('runs, observes to terminal and shows the recognized summary and result', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.getJobStatus.mockResolvedValue(
      status('ocr-job-1', 'running', [], {
        stage: 'ocr',
        current: 3,
        total: 5,
        message: 'recognizing page 3/5',
      }),
    );
    const completed = status('ocr-job-1', 'success', [
      {
        inputPath: '/tmp/in/scan.pdf',
        outputPath: '/tmp/in/scan_ocr.pdf',
        outputs: ['/tmp/in/scan_ocr.pdf', '/tmp/in/scan_ocr.txt'],
        outputCount: 2,
        success: true,
        message: 'OCR finished: 5 pages, 1234 characters recognized.',
      },
    ]);

    component.onPathsSelected(['/tmp/in/scan.pdf']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    expect(component.activeJobId()).toBe('ocr-job-1');
    expect(component.pageProgressLabel()).toBe('OCR page 3 of 5');
    expect(fixture.nativeElement.textContent).toContain('OCR page 3 of 5');

    jobStateSubject.next(completed.result!);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.terminalJob()?.status).toBe('success');
    expect(component.recognizedSummary()?.tone).toBe('success');
    expect(component.recognizedSummary()?.text).toBe(
      'OCR finished: 5 pages, 1234 characters recognized.',
    );

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain(
      'OCR finished: 5 pages, 1234 characters recognized.',
    );
    expect(query('app-result-card')).not.toBeNull();
    expect(text).toContain('scan_ocr.pdf');

    const inspectedPaths = vi
      .mocked(wailsSpy.inspectFiles)
      .mock.calls.map((args) => args[0] as string[]);
    expect(
      inspectedPaths.some(
        (paths) =>
          paths.includes('/tmp/in/scan_ocr.pdf') &&
          paths.includes('/tmp/in/scan_ocr.txt'),
      ),
    ).toBe(true);

    (query<HTMLButtonElement>('.result-open') as HTMLButtonElement).click();
    expect(wailsSpy.openPath).toHaveBeenCalledWith('/tmp/in/scan_ocr.pdf');
  });

  it('uses the warning tone when no text was recognized', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.getJobStatus.mockResolvedValue(
      status('ocr-job-1', 'partial_success', [
        {
          inputPath: '/tmp/in/scan.pdf',
          outputPath: '/tmp/in/scan_ocr.pdf',
          outputs: ['/tmp/in/scan_ocr.pdf', '/tmp/in/scan_ocr.txt'],
          outputCount: 2,
          success: true,
          message:
            'OCR finished: 2 pages, 0 characters recognized. No text was detected.',
        },
      ]),
    );

    component.onPathsSelected(['/tmp/in/scan.pdf']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.recognizedSummary()?.tone).toBe('warning');
    const summary = query<HTMLElement>('.recognized-summary');
    expect(summary?.classList.contains('banner-warning')).toBe(true);
    expect(summary?.classList.contains('banner-success')).toBe(false);
  });

  it('cancels the running job', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/scan.pdf']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.isPolling()).toBe(true);

    void component.cancel();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.cancelJob).toHaveBeenCalledWith('ocr-job-1');

    jobStateSubject.next(status('ocr-job-1', 'cancelled', []).result!);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.terminalJob()?.status).toBe('cancelled');
    expect(component.isPolling()).toBe(false);
    expect(component.activeJobId()).toBe('');

    component.reset();
    await vi.advanceTimersByTimeAsync(0);
    expect(component.isPolling()).toBe(false);
  });

  it('uses the chosen output folder in the plan', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/in/scan.pdf']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.destinationLabel()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);
    expect(vi.mocked(wailsSpy.planJob).mock.lastCall![0].outputDir).toBe(
      '/tmp/out',
    );
    expect(component.plan()?.outputs[0].outputPath).toBe(
      '/tmp/out/scan_ocr.pdf',
    );

    component.useOriginalFolders();
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('');
    expect(vi.mocked(wailsSpy.planJob).mock.lastCall![0].outputDir).toBe('');
  });

  it('seeds the destination from the saved preferences', async () => {
    localStorage.setItem(
      'ff-preferences',
      JSON.stringify({ defaultOutputDir: '/tmp/default' }),
    );

    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.outputDir()).toBe('/tmp/default');
    expect(component.destinationLabel()).toBe('/tmp/default');
  });

  it('renders the page copy in Spanish', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('OCR');
    expect(title).toContain('PDF');

    expect(
      element.querySelector('label[for="pdf-ocr-sidecar"]')?.textContent,
    ).toContain('Escribir un archivo de texto junto al PDF');
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir PDF');
  });
});
