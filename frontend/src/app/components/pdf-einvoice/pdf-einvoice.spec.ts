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

import { PdfEinvoice, type EinvoiceResult } from './pdf-einvoice';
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

describe('PdfEinvoice', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfEinvoice>;
  let component: PdfEinvoice;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  async function adoptItems(items: unknown[]): Promise<void> {
    const request: JobRequest = {
      toolId: 'tool.pdf.einvoice',
      mode: 'single',
      inputPaths: ['/tmp/in/invoice.pdf'],
      outputDir: '',
      options: {},
    };
    component.onRunAgainStarted({
      jobId: 'job-einvoice-raw',
      request,
      plan: planResponse(request),
    });
    jobStateSubject.next({
      jobId: 'job-einvoice-raw',
      success: true,
      message: 'done',
      toolId: 'tool.pdf.einvoice',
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
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_invoice.json'),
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

  function result(overrides: Partial<EinvoiceResult> = {}): EinvoiceResult {
    return {
      inputPath: '/tmp/in/invoice.pdf',
      fileName: 'invoice.pdf',
      profile: 'en16931',
      profileUrn: 'urn:cen.eu:en16931:2017',
      attachmentName: 'factur-x.xml',
      reportPath: '/tmp/in/invoice_invoice.json',
      pdfa3: true,
      valid: true,
      summary: { pass: 7, fail: 0, warn: 1 },
      invoice: {
        number: 'INV-42',
        issueDate: '2026-01-15',
        currency: 'EUR',
        seller: 'Acme',
        buyer: 'Globex',
        lines: [
          {
            id: '1',
            name: 'Widget',
            quantity: '2',
            unitCode: 'C62',
            unitPrice: '50.00',
            lineTotal: '100.00',
          },
        ],
        taxes: [
          {
            category: 'S',
            rate: '10.00',
            basis: '100.00',
            calculated: '10.00',
          },
        ],
        totals: {
          lineTotal: '100.00',
          taxBasis: '100.00',
          taxTotal: '10.00',
          grandTotal: '110.00',
          duePayable: '110.00',
        },
      },
      checks: [
        {
          id: 'line-total-sum',
          label: 'Sum of line totals equals the header line total',
          status: 'pass',
          reason: '1 line total adds up to 100.00, matching the header',
          expected: '100.00',
          actual: '100.00',
        },
        {
          id: 'pdfa3-wrapper',
          label: 'PDF/A-3 wrapper (pdfaid:part=3)',
          status: 'warn',
          reason: 'the document has no XMP metadata',
        },
      ],
      note: 'Structural and arithmetic inspection only; this is not an EN 16931 or Schematron certification.',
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
      jobId: 'job-einvoice',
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
      jobId: 'job-einvoice',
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
      imports: [PdfEinvoice],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfEinvoice);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts with no results and the structural note', () => {
    expect(component.results().length).toBe(0);
    expect(
      fixture.nativeElement.querySelector('[data-einvoice-results]'),
    ).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('not an EN 16931');
  });

  it('sends no option keys beyond the output directory to the planner', async () => {
    component.onPathsSelected(['/tmp/in/invoice.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.einvoice');
    expect(request.options).toEqual({});
  });

  it('renders the invoice header, totals, tax, lines and checks', () => {
    component.results.set([result()]);
    detectChanges(fixture);

    const text = fixture.nativeElement.textContent;
    expect(text).toContain('INV-42');
    expect(text).toContain('2026-01-15');
    expect(text).toContain('Acme');
    expect(text).toContain('Globex');
    expect(text).toContain('EN 16931');

    const totals = fixture.nativeElement.querySelector(
      '[data-einvoice-totals]',
    );
    expect(totals.textContent).toContain('110.00');

    const taxes = fixture.nativeElement.querySelectorAll('[data-einvoice-tax]');
    expect(taxes.length).toBe(1);
    expect(taxes[0].textContent).toContain('10.00');

    const lines = fixture.nativeElement.querySelectorAll(
      '[data-einvoice-line]',
    );
    expect(lines.length).toBe(1);
    expect(lines[0].textContent).toContain('Widget');

    const checks = fixture.nativeElement.querySelectorAll('[data-check]');
    expect(checks.length).toBe(2);
    expect(
      fixture.nativeElement
        .querySelector('[data-check="pdfa3-wrapper"]')
        .getAttribute('data-status'),
    ).toBe('warn');
    expect(
      fixture.nativeElement.querySelector(
        '[data-check="line-total-sum"] [data-check-numbers]',
      ).textContent,
    ).toContain('Expected 100.00');

    expect(
      fixture.nativeElement.querySelector('[data-einvoice-verdict]')
        .textContent,
    ).toContain('Arithmetic consistent');
    expect(
      fixture.nativeElement.querySelector('[data-pdfa3]').textContent,
    ).toContain('PDF/A-3 wrapper');
  });

  it('shows a failing verdict and the prepaid row when present', () => {
    component.results.set([
      result({
        valid: false,
        summary: { pass: 6, fail: 1, warn: 1 },
        invoice: {
          ...result().invoice,
          totals: {
            ...result().invoice.totals,
            prepaid: '10.00',
            duePayable: '100.00',
          },
        },
      }),
    ]);
    detectChanges(fixture);

    expect(
      fixture.nativeElement.querySelector('[data-einvoice-verdict]')
        .textContent,
    ).toContain('Checks failed');
    const totals = fixture.nativeElement.querySelector(
      '[data-einvoice-totals]',
    );
    expect(totals.textContent).toContain('10.00');
    expect(totals.textContent).toContain('100.00');
  });

  it('renders the page copy and note in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    component.results.set([result()]);
    detectChanges(fixture);

    const text = fixture.nativeElement.textContent;
    expect(text).toContain('Factur-X y ZUGFeRD');
    expect(text).toContain('no es una certificación EN 16931');
    expect(text).toContain('Comprobaciones');
  });

  it('normalizes malformed invoice details without throwing', async () => {
    await adoptItems([
      {
        inputPath: '/tmp/in/skip.pdf',
        success: false,
        details: { profile: 'en16931' },
      },
      {
        inputPath: '/tmp/in/null.pdf',
        success: true,
        details: null,
      },
      {
        inputPath: '/tmp/in/malformed.pdf',
        success: true,
        details: {
          profile: 'mystery',
          profileUrn: 42,
          attachmentName: null,
          reportPath: ['x'],
          pdfa3: 'true',
          valid: 1,
          summary: { pass: Infinity, fail: -2, warn: '3' },
          invoice: 'not-an-object',
          checks: 'nope',
          note: 123,
        },
      },
    ]);

    expect(component.results()).toHaveLength(1);
    const malformed = component.results()[0];
    expect(malformed).toEqual({
      inputPath: '/tmp/in/malformed.pdf',
      fileName: 'malformed.pdf',
      profile: '',
      profileUrn: '',
      attachmentName: '',
      reportPath: '',
      pdfa3: false,
      valid: false,
      summary: { pass: 0, fail: 0, warn: 0 },
      invoice: {
        number: '',
        issueDate: '',
        typeCode: '',
        currency: '',
        seller: '',
        buyer: '',
        lines: [],
        taxes: [],
        totals: {
          lineTotal: '',
          taxBasis: '',
          taxTotal: '',
          grandTotal: '',
          duePayable: '',
          prepaid: '',
          allowance: '',
          charge: '',
        },
      },
      checks: [],
      note: '',
    });

    expect(component.profileLabel(malformed.profile)).toBe('Unknown');
    expect(component.resultMeta(malformed)).toContain('Unknown');
    expect(component.pdfa3Label(malformed)).toBe('No PDF/A-3 wrapper');
    expect(component.hasPrepaid(malformed)).toBe(false);
  });

  it('filters malformed lines, taxes, checks and totals from details', async () => {
    await adoptItems([
      {
        inputPath: '/tmp/in/invoice.pdf',
        success: true,
        details: {
          profile: 'en16931',
          profileUrn: 'urn:cen.eu:en16931:2017',
          attachmentName: 'factur-x.xml',
          reportPath: '/tmp/in/invoice_invoice.json',
          pdfa3: true,
          valid: true,
          summary: { pass: 2.9, fail: -1, warn: '3' },
          invoice: {
            number: '  INV-1  ',
            issueDate: 2026,
            typeCode: '380',
            currency: 'EUR',
            seller: '  Acme  ',
            buyer: null,
            totals: {
              lineTotal: ' 100.00 ',
              taxBasis: 100,
              taxTotal: ' 10.00 ',
              grandTotal: ' 110.00 ',
              duePayable: ' 110.00 ',
              prepaid: 5,
              allowance: '',
              charge: ' 2.00 ',
            },
            lines: [
              null,
              'bad',
              {
                id: 1,
                name: '  Widget  ',
                quantity: '2',
                unitCode: ' C62 ',
                unitPrice: '',
                lineTotal: 7,
              },
              {
                id: '2',
                name: 'Service',
                quantity: 1,
                unitCode: '',
                unitPrice: ' 5.00 ',
                lineTotal: ' 5.00 ',
              },
            ],
            taxes: [
              42,
              {
                category: ' S ',
                typeCode: '',
                rate: ' 10 ',
                basis: null,
                calculated: ' 5.00 ',
              },
              {
                category: 7,
                typeCode: 'VAT',
                rate: '0',
                basis: '0',
                calculated: '0',
              },
            ],
          },
          checks: [
            null,
            'bad',
            7,
            { id: '   ', label: 'drop', status: 'pass', reason: 'x' },
            {
              id: ' c1 ',
              label: 5,
              status: 'nope',
              reason: null,
              expected: '',
              actual: ' 4 ',
            },
            { id: 'c2', status: 'pass', expected: ' 1 ', actual: '' },
          ],
          note: 'Structural note.',
        },
      },
    ]);

    expect(component.results()).toHaveLength(1);
    const parsed = component.results()[0];
    expect(parsed.profile).toBe('en16931');
    expect(parsed.summary).toEqual({ pass: 2, fail: 0, warn: 0 });
    expect(parsed.invoice.number).toBe('INV-1');
    expect(parsed.invoice.issueDate).toBe('');
    expect(parsed.invoice.seller).toBe('Acme');
    expect(parsed.invoice.buyer).toBe('');
    expect(parsed.invoice.totals).toEqual({
      lineTotal: '100.00',
      taxBasis: '',
      taxTotal: '10.00',
      grandTotal: '110.00',
      duePayable: '110.00',
      prepaid: '',
      allowance: '',
      charge: '2.00',
    });
    expect(parsed.invoice.lines).toEqual([
      {
        id: '',
        name: 'Widget',
        quantity: '2',
        unitCode: 'C62',
        unitPrice: undefined,
        lineTotal: undefined,
      },
      {
        id: '2',
        name: 'Service',
        quantity: '',
        unitCode: undefined,
        unitPrice: '5.00',
        lineTotal: '5.00',
      },
    ]);
    expect(parsed.invoice.taxes).toEqual([
      {
        category: 'S',
        typeCode: undefined,
        rate: '10',
        basis: undefined,
        calculated: '5.00',
      },
      {
        category: '',
        typeCode: 'VAT',
        rate: '0',
        basis: '0',
        calculated: '0',
      },
    ]);
    expect(parsed.checks).toEqual([
      {
        id: 'c1',
        label: '',
        status: 'warn',
        reason: '',
        expected: undefined,
        actual: '4',
      },
      {
        id: 'c2',
        label: '',
        status: 'pass',
        reason: '',
        expected: '1',
        actual: undefined,
      },
    ]);
    expect(component.checkNumbers(parsed.checks[0])).toContain('actual 4');
    expect(component.checkNumbers(parsed.checks[1])).toContain(
      'Expected 1',
    );
    expect(
      component.checkNumbers({
        id: 'empty',
        label: '',
        status: 'warn',
        reason: '',
      }),
    ).toBe('');
  });
});
