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

import { PdfPdfa, type PdfaResult } from './pdf-pdfa';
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

describe('PdfPdfa', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfPdfa>;
  let component: PdfPdfa;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_pdfa.pdf'),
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
      toolId: 'tool.pdf.pdfa',
      mode: 'single',
      inputPaths: ['/tmp/in/doc.pdf'],
      outputDir: '',
      options: {},
    };
    component.onRunAgainStarted({
      jobId: 'job-pdfa-raw',
      request,
      plan: planResponse(request),
    });
    jobStateSubject.next({
      jobId: 'job-pdfa-raw',
      success: true,
      message: 'done',
      toolId: 'tool.pdf.pdfa',
      status: 'success',
      progress: { current: 1, total: 1, stage: 'success', message: 'done' },
      items: items as unknown as JobResult['items'],
      startedAt: 1,
      endedAt: 2,
    });
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
  }

  function result(overrides: Partial<PdfaResult> = {}): PdfaResult {
    return {
      inputPath: '/tmp/in/doc.pdf',
      fileName: 'doc.pdf',
      profile: 'pdfa-2b',
      mode: 'readiness',
      authoritative: false,
      ready: true,
      summary: { pass: 4, fail: 0, warn: 2, unknown: 1 },
      checks: [
        {
          id: 'xmp-identification',
          label: 'XMP conformance identifier',
          status: 'pass',
          reason: 'declares PDF/A-2B',
        },
        {
          id: 'tagged-structure',
          label: 'StructTreeRoot and MarkInfo/Marked',
          status: 'warn',
          reason: 'missing StructTreeRoot',
        },
      ],
      failedRules: [],
      warnings: ['veraPDF is not installed; readiness only'],
      ...overrides,
    };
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
      jobId: 'job-pdfa',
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
      jobId: 'job-pdfa',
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
      imports: [PdfPdfa],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfPdfa);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts with PDF/A-2b and no validation results', () => {
    expect(component.profile()).toBe('pdfa-2b');
    expect(component.results().length).toBe(0);

    const chip = fixture.nativeElement.querySelector(
      '[data-pdfa-profile="pdfa-2b"]',
    ) as HTMLButtonElement;
    expect(chip.getAttribute('aria-pressed')).toBe('true');
    expect(fixture.nativeElement.querySelector('[data-pdfa-results]')).toBeNull();
  });

  it('sends only the selected profile option to the planner', async () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.selectProfile('pdfa-3b');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.pdfa');
    expect(request.options).toEqual({ profile: 'pdfa-3b' });
  });

  it('renders readiness checks, warnings and the verdict from job details', async () => {
    await adoptItems([
      {
        inputPath: '/tmp/in/doc.pdf',
        success: true,
        outputPath: '/tmp/in/doc_pdfa.pdf',
        details: {
          profile: 'pdfa-2b',
          authoritative: false,
          ready: true,
          summary: { pass: 4, fail: 0, warn: 2, unknown: 1 },
          checks: [
            {
              id: 'xmp-identification',
              label: 'XMP conformance identifier',
              status: 'pass',
              reason: 'declares PDF/A-2B',
            },
            {
              id: 'tagged-structure',
              label: 'StructTreeRoot and MarkInfo/Marked',
              status: 'warn',
              reason: 'missing StructTreeRoot',
            },
          ],
          failedRules: [],
          warnings: ['veraPDF is not installed; readiness only'],
        },
      },
    ]);

    expect(component.results()).toHaveLength(1);
    expect(component.results()[0].mode).toBe('readiness');
    expect(
      fixture.nativeElement
        .querySelector('[data-pdfa-check="xmp-identification"]')
        .getAttribute('data-status'),
    ).toBe('pass');
    expect(
      fixture.nativeElement.querySelector('[data-pdfa-warnings]').textContent,
    ).toContain('readiness only');
    expect(
      fixture.nativeElement.querySelector('[data-pdfa-verdict]').textContent,
    ).toContain('Ready (readiness)');
  });

  it('renders authoritative failed rules and labels the compliant verdict', async () => {
    await adoptItems([
      {
        inputPath: '/tmp/in/doc.pdf',
        success: true,
        details: {
          profile: 'pdfa-1b',
          authoritative: true,
          ready: true,
          summary: { pass: 5, fail: 0, warn: 1, unknown: 1 },
          checks: [
            {
              id: 'authoritative-validation',
              label: 'Authoritative validation (veraPDF)',
              status: 'pass',
              reason: 'compliant',
            },
          ],
          failedRules: [
            {
              ruleId: '6.1.2-1',
              description: 'The document catalog shall contain an output intent.',
              failedChecks: 2,
              context: 'page 1',
            },
          ],
          warnings: [],
        },
      },
    ]);

    const rule = fixture.nativeElement.querySelector(
      '[data-failed-rule="6.1.2-1"]',
    ) as HTMLElement;
    expect(rule).not.toBeNull();
    expect(rule.textContent).toContain('6.1.2-1');
    expect(rule.textContent).toContain('Context: page 1');
    expect(
      fixture.nativeElement.querySelector('[data-pdfa-verdict]').textContent,
    ).toContain('Compliant (veraPDF)');
    expect(component.verdictLabel(result({ authoritative: true }))).toBe(
      'Compliant (veraPDF)',
    );
  });

  it('skips malformed items and normalizes detail fields', async () => {
    await adoptItems([
      { success: false, details: { profile: 'pdfa-2b' } },
      { inputPath: '/tmp/in/null.pdf', success: true, details: null },
      { inputPath: '/tmp/in/bad.pdf', success: true, details: { profile: 'pdfa-4' } },
      {
        inputPath: '/tmp/in/raw.pdf',
        success: true,
        details: {
          profile: 'pdfa-3b',
          authoritative: 'yes',
          ready: 1,
          summary: { pass: Infinity, fail: -1, warn: 2.9, unknown: '4' },
          checks: 'nope',
          failedRules: {},
          warnings: [null, 'Kept warning', 42],
        },
      },
    ]);

    expect(component.results()).toEqual([
      {
        inputPath: '/tmp/in/raw.pdf',
        fileName: 'raw.pdf',
        profile: 'pdfa-3b',
        mode: 'readiness',
        authoritative: false,
        ready: false,
        summary: { pass: 0, fail: 0, warn: 2, unknown: 0 },
        checks: [],
        failedRules: [],
        warnings: ['Kept warning'],
      },
    ]);
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain('Convertir PDF a');
    expect(fixture.nativeElement.textContent).toContain('PDF/A');
    expect(fixture.nativeElement.textContent).toContain('no es una certificación');
  });
});
