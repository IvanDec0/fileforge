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

import { PdfConformance, type ConformanceResult } from './pdf-conformance';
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

describe('PdfConformance', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfConformance>;
  let component: PdfConformance;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  async function adoptItems(items: unknown[]): Promise<void> {
    const request: JobRequest = {
      toolId: 'tool.pdf.conformance',
      mode: 'single',
      inputPaths: ['/tmp/in/doc.pdf'],
      outputDir: '',
      options: {},
    };
    component.onRunAgainStarted({
      jobId: 'job-conformance-raw',
      request,
      plan: planResponse(request),
    });
    jobStateSubject.next({
      jobId: 'job-conformance-raw',
      success: true,
      message: 'done',
      toolId: 'tool.pdf.conformance',
      status: 'success',
      progress: { current: 1, total: 1, stage: 'success', message: 'done' },
      items: items as unknown as JobResult['items'],
      startedAt: 1,
      endedAt: 2,
    });
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_conformance.json'),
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

  function result(
    overrides: Partial<ConformanceResult> = {},
  ): ConformanceResult {
    return {
      inputPath: '/tmp/in/doc.pdf',
      fileName: 'doc.pdf',
      profile: 'pdfa-2b',
      mode: 'readiness',
      authoritative: false,
      ready: false,
      reportPath: '/tmp/in/doc_conformance.json',
      summary: { pass: 2, fail: 2, warn: 2, unknown: 1 },
      checks: [
        {
          id: 'xmp-identification',
          label: 'XMP conformance identifier',
          status: 'fail',
          reason: 'no pdfaid:part',
        },
        {
          id: 'fonts-embedded',
          label: 'Fonts embedded',
          status: 'pass',
          reason: 'all fonts are embedded',
        },
        {
          id: 'figure-alt-text',
          label: 'Tagged figures with /Alt',
          status: 'unknown',
          reason: 'not tagged',
        },
      ],
      failedRules: [],
      ...overrides,
    };
  }

  function authoritativeResult(): ConformanceResult {
    return result({
      mode: 'authoritative',
      authoritative: true,
      ready: false,
      failedRules: [
        {
          ruleId: '6.1.2-1',
          description: 'The document catalog shall contain an output intent.',
          failedChecks: 2,
          context: 'page 1',
        },
      ],
    });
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
      getLocalCapabilities: vi.fn().mockName('Wails.getLocalCapabilities'),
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
      jobId: 'job-conformance',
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
      jobId: 'job-conformance',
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
    wailsSpy.getLocalCapabilities.mockResolvedValue({
      success: true,
      message: 'ok',
      checks: [],
      ocrLanguages: [],
    });

    await TestBed.configureTestingModule({
      imports: [PdfConformance],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfConformance);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts with PDF/A-2b readiness and no results', () => {
    expect(component.profile()).toBe('pdfa-2b');
    expect(component.mode()).toBe('readiness');
    expect(component.results().length).toBe(0);

    const chip = fixture.nativeElement.querySelector(
      '[data-profile="pdfa-2b"]',
    ) as HTMLButtonElement;
    expect(chip.getAttribute('aria-pressed')).toBe('true');
    expect(
      fixture.nativeElement.querySelector('[data-conformance-results]'),
    ).toBeNull();
  });

  it('disables authoritative mode until veraPDF is reported', async () => {
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.verapdfAvailable()).toBe(false);
    const button = fixture.nativeElement.querySelector(
      '[data-conformance-mode="authoritative"]',
    ) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
    expect(
      fixture.nativeElement.querySelector('[data-verapdf-unavailable]'),
    ).not.toBeNull();

    component.verapdfAvailable.set(true);
    detectChanges(fixture);
    expect(button.disabled).toBe(false);
  });

  it('enables authoritative when the capability row is available', async () => {
    wailsSpy.getLocalCapabilities.mockResolvedValue({
      success: true,
      message: 'ok',
      checks: [
        {
          id: 'verapdf',
          label: 'veraPDF',
          available: true,
          required: false,
          detail: 'Authoritative PDF/A and PDF/UA validation',
        },
      ],
      ocrLanguages: [],
    });

    fixture.destroy();
    fixture = TestBed.createComponent(PdfConformance);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.verapdfAvailable()).toBe(true);
    const button = fixture.nativeElement.querySelector(
      '[data-conformance-mode="authoritative"]',
    ) as HTMLButtonElement;
    expect(button.disabled).toBe(false);
  });

  it('sends exactly the profile and mode option keys to the planner', async () => {
    component.verapdfAvailable.set(true);
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.selectProfile('pdfua-1');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    component.selectMode('authoritative');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.conformance');
    expect(request.options).toEqual({
      profile: 'pdfua-1',
      mode: 'authoritative',
    });
  });

  it('renders per-check status and the readiness verdict', () => {
    component.results.set([result()]);
    detectChanges(fixture);

    const rows = fixture.nativeElement.querySelectorAll('[data-check]');
    expect(rows.length).toBe(3);
    expect(
      fixture.nativeElement
        .querySelector('[data-check="xmp-identification"]')
        .getAttribute('data-status'),
    ).toBe('fail');
    expect(
      fixture.nativeElement.querySelector(
        '[data-check="fonts-embedded"] .status-pill',
      ).textContent,
    ).toContain('Pass');
    expect(rows[0].textContent).toContain('no pdfaid:part');
    expect(
      fixture.nativeElement.querySelector('[data-conformance-verdict]')
        .textContent,
    ).toContain('Not ready');
  });

  it('renders failed veraPDF rules in authoritative mode', () => {
    component.results.set([authoritativeResult()]);
    detectChanges(fixture);

    const rule = fixture.nativeElement.querySelector(
      '[data-failed-rule="6.1.2-1"]',
    ) as HTMLElement;
    expect(rule).not.toBeNull();
    expect(rule.textContent).toContain('6.1.2-1');
    expect(rule.textContent).toContain('output intent');
    expect(rule.textContent).toContain('Context: page 1');
    expect(
      fixture.nativeElement.querySelector('[data-conformance-verdict]')
        .textContent,
    ).toContain('Not compliant');
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain('Preparación');
    expect(fixture.nativeElement.textContent).toContain('PDF/A y PDF/UA');
    expect(fixture.nativeElement.textContent).toContain('no una certificación');
  });

  it('skips items without a valid profile or mode and normalizes malformed details', async () => {
    await adoptItems([
      {
        inputPath: '/tmp/in/fail.pdf',
        success: false,
        details: { profile: 'pdfa-2b', mode: 'readiness' },
      },
      { inputPath: '/tmp/in/null.pdf', success: true, details: null },
      { inputPath: '/tmp/in/empty.pdf', success: true, details: {} },
      {
        inputPath: '/tmp/in/bad-profile.pdf',
        success: true,
        details: { profile: 'pdfa-9', mode: 'readiness' },
      },
      {
        inputPath: '/tmp/in/bad-mode.pdf',
        success: true,
        details: { profile: 'pdfa-2b', mode: 'strict' },
      },
      {
        inputPath: '/tmp/in/malformed.pdf',
        success: true,
        details: {
          profile: 'pdfua-1',
          mode: 'authoritative',
          authoritative: 'true',
          ready: 1,
          reportPath: 7,
          summary: { pass: Infinity, fail: -2, warn: 3.9, unknown: '4' },
          checks: 'nope',
          failedRules: {},
        },
      },
      {
        success: true,
        details: { profile: 'pdfa-4', mode: 'readiness' },
      },
    ]);

    expect(component.results()).toHaveLength(2);
    expect(component.results()[0]).toEqual({
      inputPath: '/tmp/in/malformed.pdf',
      fileName: 'malformed.pdf',
      profile: 'pdfua-1',
      mode: 'authoritative',
      authoritative: false,
      ready: false,
      reportPath: '',
      summary: { pass: 0, fail: 0, warn: 3, unknown: 0 },
      checks: [],
      failedRules: [],
    });
    expect(component.results()[1]).toEqual({
      inputPath: '',
      fileName: '',
      profile: 'pdfa-4',
      mode: 'readiness',
      authoritative: false,
      ready: false,
      reportPath: '',
      summary: { pass: 0, fail: 0, warn: 0, unknown: 0 },
      checks: [],
      failedRules: [],
    });
  });

  it('filters malformed checks and failed rules from details', async () => {
    await adoptItems([
      {
        inputPath: '/tmp/in/report.pdf',
        success: true,
        details: {
          profile: 'pdfa-1b',
          mode: 'authoritative',
          authoritative: true,
          ready: false,
          reportPath: '/tmp/report.json',
          summary: { pass: 2.9, fail: -1, warn: '2', unknown: 1.5 },
          checks: [
            null,
            'bad',
            42,
            [],
            { id: 42, label: 'drop', status: 'pass', reason: 'x' },
            { id: '', label: 'drop', status: 'pass', reason: 'x' },
            { id: 'c1', label: 5, status: 'nope', reason: null },
            { id: 'c2', label: 'Fonts', status: 'pass', reason: 'ok' },
            { id: 'c3', status: 'fail' },
            { id: 'c4', status: 'warn' },
          ],
          failedRules: [
            null,
            'bad',
            9,
            { ruleId: '', description: 'drop' },
            { ruleId: 42, description: 'drop' },
            {
              ruleId: 'r1',
              description: 7,
              specification: 5,
              clause: [],
              testNumber: '6',
              failedChecks: '2',
              location: 0,
              context: null,
              errorMessage: 5,
            },
            {
              ruleId: 'r2',
              description: 'Rule two',
              testNumber: 6,
              failedChecks: 2,
              context: ' page 2 ',
            },
          ],
        },
      },
    ]);

    expect(component.results()).toHaveLength(1);
    const parsed = component.results()[0];
    expect(parsed.reportPath).toBe('/tmp/report.json');
    expect(parsed.summary).toEqual({
      pass: 2,
      fail: 0,
      warn: 0,
      unknown: 1,
    });
    expect(parsed.checks).toEqual([
      { id: 'c1', label: '', status: 'unknown', reason: '' },
      { id: 'c2', label: 'Fonts', status: 'pass', reason: 'ok' },
      { id: 'c3', label: '', status: 'fail', reason: '' },
      { id: 'c4', label: '', status: 'warn', reason: '' },
    ]);
    expect(parsed.failedRules).toEqual([
      {
        ruleId: 'r1',
        description: '',
        specification: undefined,
        clause: undefined,
        testNumber: undefined,
        failedChecks: 0,
        location: undefined,
        context: undefined,
        errorMessage: undefined,
      },
      {
        ruleId: 'r2',
        description: 'Rule two',
        specification: undefined,
        clause: undefined,
        testNumber: 6,
        failedChecks: 2,
        location: undefined,
        context: ' page 2 ',
        errorMessage: undefined,
      },
    ]);
    expect(component.ruleContext(parsed.failedRules[0])).toBe('');
    expect(component.ruleContext(parsed.failedRules[1])).toBe(
      'Context: page 2',
    );
    expect(
      component.ruleContext({
        ruleId: 'location-only',
        description: '',
        failedChecks: 0,
        location: ' page 1 ',
      }),
    ).toBe('Context: page 1');
  });

  it('labels ready and compliant verdicts', () => {
    const ready = result({ ready: true });
    expect(component.verdictLabel(ready)).toBe('Ready');

    const compliant = { ...authoritativeResult(), ready: true };
    expect(component.verdictLabel(compliant)).toBe('Compliant');

    const nonCompliant = authoritativeResult();
    expect(component.verdictLabel(nonCompliant)).toBe('Not compliant');
  });

  it('keeps authoritative mode unavailable when capability lookup fails', async () => {
    wailsSpy.getLocalCapabilities.mockRejectedValue(new Error('offline'));
    fixture.destroy();
    fixture = TestBed.createComponent(PdfConformance);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.verapdfAvailable()).toBe(false);
    expect(component.capabilitiesLoaded()).toBe(true);
    const button = fixture.nativeElement.querySelector(
      '[data-conformance-mode="authoritative"]',
    ) as HTMLButtonElement;
    expect(button.disabled).toBe(true);
  });
});
