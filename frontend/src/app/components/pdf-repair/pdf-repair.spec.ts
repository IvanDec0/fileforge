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

import { PdfRepair } from './pdf-repair';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('PdfRepair', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfRepair>;
  let component: PdfRepair;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_repaired.pdf'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split('/').pop() ?? path,
      directory: '/tmp/in',
      extension: 'pdf',
      sizeBytes: 4096,
      pageCount: 1,
      kind: 'pdf',
      exists: true,
    };
  }

  async function adoptItems(items: unknown[]): Promise<void> {
    const request: JobRequest = {
      toolId: 'tool.pdf.repair',
      mode: 'single',
      inputPaths: ['/tmp/in/doc.pdf'],
      outputDir: '',
      options: {},
    };
    component.onRunAgainStarted({
      jobId: 'job-repair-raw',
      request,
      plan: planResponse(request),
    });
    jobStateSubject.next({
      jobId: 'job-repair-raw',
      success: true,
      message: 'done',
      toolId: 'tool.pdf.repair',
      status: 'success',
      progress: { current: 1, total: 1, stage: 'success', message: 'done' },
      items: items as unknown as JobResult['items'],
      startedAt: 1,
      endedAt: 2,
    });
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
    wailsSpy = {
      planJob: vi.fn().mockName('Wails.planJob'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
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
      getThumbnail: vi.fn().mockName('Wails.getThumbnail'),
    } as unknown as MockedObject<Wails>;

    jobStateSubject = new Subject<JobResult>();
    (
      wailsSpy as unknown as {
        jobState$: unknown;
      }
    ).jobState$ = jobStateSubject.asObservable();
    (
      wailsSpy as unknown as {
        jobProgress$: unknown;
      }
    ).jobProgress$ = EMPTY;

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
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-repair',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue({
      success: true,
      message: 'running',
      found: false,
    });
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancelled',
      jobId: 'job-repair',
    });
    wailsSpy.openPath.mockResolvedValue({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
    wailsSpy.getThumbnail.mockResolvedValue(null);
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
      imports: [PdfRepair],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfRepair);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts without results and explains the copy-only policy', () => {
    expect(component.results().length).toBe(0);
    expect(
      fixture.nativeElement.querySelector('[data-repair-results]'),
    ).toBeNull();
    expect(fixture.nativeElement.textContent).toContain(
      'The original file is never modified.',
    );
    expect(component.outputBadge()).toBe('Copy saved');
  });

  it('sends no tool options to the planner', async () => {
    component.onPathsSelected(['/tmp/in/broken.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.repair');
    expect(request.options).toEqual({});
  });

  it('renders native recovery counts, warnings and strategy', async () => {
    await adoptItems([
      {
        inputPath: '/tmp/in/broken.pdf',
        success: true,
        outputPath: '/tmp/in/broken_repaired.pdf',
        details: {
          strategy: 'native',
          repaired: true,
          fallbackUsed: false,
          pageCount: 2,
          objectsRecovered: 12,
          objectsSkipped: 1,
          compressedObjects: 3,
          streamLengthsFixed: 2,
          pagesRecovered: 2,
          warnings: ['startxref: missing'],
          repairWarnings: [{ code: 'startxref', message: 'missing' }],
        },
      },
    ]);

    expect(component.results()).toHaveLength(1);
    expect(
      fixture.nativeElement
        .querySelector('[data-repair-strategy="native"]')
        .textContent,
    ).toContain('Repaired');
    expect(
      fixture.nativeElement.querySelector('[data-repair-warnings]').textContent,
    ).toContain('startxref: missing');
    expect(fixture.nativeElement.textContent).toContain('Objects recovered');
    expect(fixture.nativeElement.textContent).toContain('12');
  });

  it('renders the Ghostscript fallback and library error', async () => {
    await adoptItems([
      {
        inputPath: '/tmp/in/broken.pdf',
        success: true,
        details: {
          strategy: 'ghostscript',
          repaired: true,
          fallbackUsed: true,
          pageCount: 1,
          pagesRecovered: 0,
          objectsRecovered: 0,
          objectsSkipped: 0,
          compressedObjects: 0,
          streamLengthsFixed: 0,
          warnings: ['Recovered with Ghostscript pdfwrite rewrite.'],
          repairWarnings: [],
          libraryError: 'library repair failed',
        },
      },
    ]);

    expect(
      fixture.nativeElement
        .querySelector('[data-repair-strategy="ghostscript"]')
        .textContent,
    ).toContain('Ghostscript fallback');
    expect(
      fixture.nativeElement.querySelector('[data-repair-library-error]')
        .textContent,
    ).toContain('library repair failed');
    expect(component.strategyLabel('copy')).toBe('Already readable');
  });

  it('skips malformed items and normalizes detail fields', async () => {
    await adoptItems([
      { success: false, details: { strategy: 'native' } },
      { inputPath: '/tmp/in/null.pdf', success: true, details: null },
      {
        inputPath: '/tmp/in/bad.pdf',
        success: true,
        details: { strategy: 'unknown' },
      },
      {
        inputPath: '/tmp/in/raw.pdf',
        success: true,
        details: {
          strategy: 'copy',
          repaired: 'yes',
          pageCount: Infinity,
          objectsRecovered: -2,
          objectsSkipped: 3.9,
          warnings: [null, 'Kept warning', 7],
          repairWarnings: [
            null,
            'bad',
            { code: 1, message: 'drop' },
            { code: 'xref', message: 'corrupt' },
          ],
          libraryError: 42,
        },
      },
    ]);

    expect(component.results()).toEqual([
      {
        inputPath: '/tmp/in/raw.pdf',
        fileName: 'raw.pdf',
        strategy: 'copy',
        repaired: false,
        fallbackUsed: false,
        pageCount: 0,
        objectsRecovered: 0,
        objectsSkipped: 3,
        compressedObjects: 0,
        streamLengthsFixed: 0,
        pagesRecovered: 0,
        warnings: ['Kept warning'],
        repairWarnings: [
          { code: '', message: 'drop' },
          { code: 'xref', message: 'corrupt' },
        ],
        libraryError: '',
      },
    ]);
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain('Recuperar archivos');
    expect(fixture.nativeElement.textContent).toContain('PDF dañados');
    expect(fixture.nativeElement.textContent).toContain('Copia guardada');
  });
});
