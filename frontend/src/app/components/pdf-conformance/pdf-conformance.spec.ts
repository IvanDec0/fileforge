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

import { PdfConformance, type ConformanceResult } from './pdf-conformance';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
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
});
