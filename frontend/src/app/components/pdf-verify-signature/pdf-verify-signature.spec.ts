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

import { PdfVerifySignature } from './pdf-verify-signature';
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

describe('PdfVerifySignature', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<PdfVerifySignature>;
  let component: PdfVerifySignature;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_signatures.json'),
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

  function signatureRecord(overrides: Record<string, unknown> = {}) {
    return {
      fieldName: 'Signature1',
      page: 1,
      filter: 'Adobe.PPKLite',
      subFilter: 'ETSI.CAdES.detached',
      name: 'Ada Lovelace',
      reason: 'Approval',
      location: 'Buenos Aires',
      signingTime: '2026-12-28T12:00:00Z',
      hasSigningTime: true,
      digestAlgorithm: 'SHA-256',
      byteRange: [0, 100, 200, 300],
      byteRangeValid: true,
      contentsRangeValid: true,
      coversWholeDocument: true,
      trailingChanges: 0,
      contentsLength: 512,
      cmsSize: 1200,
      signerSubject: 'CN=FileForge Test Signer,O=FileForge',
      signerIssuer: 'CN=FileForge Test Root,O=FileForge',
      serialNumber: '2002',
      certNotBefore: '2026-12-27T00:00:00Z',
      certNotAfter: '2027-12-28T00:00:00Z',
      certValidAtSigningTime: true,
      chainTrusted: true,
      signatureValid: true,
      digestValid: true,
      signedAttributesValid: true,
      timestamped: false,
      revocationChecked: false,
      warnings: [
        {
          code: 'no-timestamp',
          message: 'no verified timestamp is present',
        },
        {
          code: 'revocation-not-checked',
          message: 'revocation was not checked',
        },
      ],
      ...overrides,
    };
  }

  function signedDetails(overrides: Record<string, unknown> = {}) {
    return {
      fileName: 'doc_signed.pdf',
      outputPath: '/tmp/in/doc_signed_signatures.json',
      reportPath: '/tmp/in/doc_signed_signatures.json',
      trustBundleUsed: true,
      signatureCount: 1,
      allSignaturesValid: true,
      summary: {
        total: 1,
        valid: 1,
        invalid: 0,
        trusted: 1,
        withWarnings: 1,
        withErrors: 0,
      },
      signatures: [signatureRecord()],
      ...overrides,
    };
  }

  async function adoptItems(
    items: unknown[],
    options: Record<string, unknown> = {},
  ): Promise<void> {
    const request: JobRequest = {
      toolId: 'tool.pdf.verify_signature',
      mode: 'single',
      inputPaths: ['/tmp/in/doc.pdf'],
      outputDir: '',
      options,
    };
    component.onRunAgainStarted({
      jobId: 'job-verify-raw',
      request,
      plan: planResponse(request),
    });
    jobStateSubject.next({
      jobId: 'job-verify-raw',
      success: true,
      message: 'done',
      toolId: 'tool.pdf.verify_signature',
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
      openFileDialog: vi.fn().mockName('Wails.openFileDialog'),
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
      jobId: 'job-verify',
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
      jobId: 'job-verify',
    });
    wailsSpy.openPath.mockResolvedValue({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openFileDialog.mockResolvedValue('');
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
      imports: [PdfVerifySignature],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfVerifySignature);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts without results and sends an empty trust bundle to the planner', async () => {
    expect(component.results().length).toBe(0);
    expect(
      fixture.nativeElement.querySelector('[data-verify-results]'),
    ).toBeNull();

    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.verify_signature');
    expect(request.options).toEqual({ trustBundlePath: '' });
  });

  it('chooses, clears and plans with a trust bundle', async () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.openFileDialog.mockResolvedValueOnce('/tmp/certs/roots.pem');
    const button = fixture.nativeElement.querySelector(
      '[data-verify-browse-bundle]',
    ) as HTMLButtonElement;
    button.click();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.trustBundlePath()).toBe('/tmp/certs/roots.pem');
    const input = fixture.nativeElement.querySelector(
      '#pdf-verify-trust-bundle',
    ) as HTMLInputElement;
    expect(input.value).toBe('/tmp/certs/roots.pem');
    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      trustBundlePath: '/tmp/certs/roots.pem',
    });

    component.clearTrustBundle();
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.trustBundlePath()).toBe('');
    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({ trustBundlePath: '' });
  });

  it('renders a valid signature with green checks and warnings', async () => {
    await adoptItems([
      {
        inputPath: '/tmp/in/doc_signed.pdf',
        success: true,
        outputPath: '/tmp/in/doc_signed_signatures.json',
        details: signedDetails(),
      },
    ]);

    expect(component.results()).toHaveLength(1);
    const card = fixture.nativeElement.querySelector(
      '[data-signature-field="Signature1"]',
    ) as HTMLElement;
    expect(card).not.toBeNull();
    expect(card.getAttribute('data-signature-valid')).toBe('true');
    expect(card.textContent).toContain('FileForge Test Signer');
    expect(card.textContent).toContain('FileForge Test Root');
    expect(card.textContent).toContain('2002');
    expect(card.textContent).toContain('SHA-256 · page 1');
    const verdict = card.querySelector(
      '[data-signature-verdict]',
    ) as HTMLElement;
    expect(verdict.textContent).toContain('Valid');
    expect(verdict.classList.contains('badge-success')).toBe(true);

    const signatureCheck = card.querySelector(
      '[data-check="signatureValid"]',
    ) as HTMLElement;
    expect(signatureCheck.getAttribute('data-pass')).toBe('true');
    expect(signatureCheck.classList.contains('badge-success')).toBe(true);
    const trustCheck = card.querySelector(
      '[data-check="chainTrusted"]',
    ) as HTMLElement;
    expect(trustCheck.textContent).toContain('Trusted');
    expect(trustCheck.classList.contains('badge-success')).toBe(true);

    expect(
      card.querySelector('[data-warning-code="no-timestamp"]')?.textContent,
    ).toContain('no verified timestamp');
    expect(
      fixture.nativeElement.querySelector('[data-verify-verdict]').textContent,
    ).toContain('Signatures valid');
  });

  it('renders invalid, tampered and untrusted signatures with red badges', async () => {
    await adoptItems([
      {
        inputPath: '/tmp/in/tampered.pdf',
        success: true,
        details: signedDetails({
          fileName: 'tampered.pdf',
          allSignaturesValid: false,
          trustBundleUsed: false,
          summary: {
            total: 1,
            valid: 0,
            invalid: 1,
            trusted: 0,
            withWarnings: 1,
            withErrors: 1,
          },
          signatures: [
            signatureRecord({
              signatureValid: false,
              digestValid: false,
              signedAttributesValid: false,
              chainTrusted: false,
              coversWholeDocument: false,
              trailingChanges: 12,
              error: 'malformed CMS',
              warnings: [
                {
                  code: 'digest-mismatch',
                  message: 'messageDigest does not match',
                },
              ],
            }),
          ],
        }),
      },
    ]);

    const card = fixture.nativeElement.querySelector(
      '[data-signature-field="Signature1"]',
    ) as HTMLElement;
    expect(card.getAttribute('data-signature-valid')).toBe('false');
    const verdict = card.querySelector(
      '[data-signature-verdict]',
    ) as HTMLElement;
    expect(verdict.textContent).toContain('Invalid');
    expect(verdict.classList.contains('badge-danger')).toBe(true);
    const digestCheck = card.querySelector('[data-check="digestValid"]') as HTMLElement;
    expect(digestCheck.getAttribute('data-pass')).toBe('false');
    expect(digestCheck.classList.contains('badge-danger')).toBe(true);
    const trustCheck = card.querySelector(
      '[data-check="chainTrusted"]',
    ) as HTMLElement;
    expect(trustCheck.textContent).toContain('Untrusted');
    expect(card.querySelector('[data-trailing-changes]')?.textContent).toContain(
      '12 byte(s)',
    );
    expect(card.querySelector('[data-signature-error]')?.textContent).toContain(
      'malformed CMS',
    );
    expect(
      fixture.nativeElement.querySelector('[data-verify-verdict]').textContent,
    ).toContain('Signature issues');
  });

  it('renders an unsigned PDF as a zero-count success message', async () => {
    await adoptItems([
      {
        inputPath: '/tmp/in/unsigned.pdf',
        success: true,
        details: {
          fileName: 'unsigned.pdf',
          trustBundleUsed: false,
          signatureCount: 0,
          allSignaturesValid: false,
          message: 'No signatures found in this PDF.',
          summary: {
            total: 0,
            valid: 0,
            invalid: 0,
            trusted: 0,
            withWarnings: 0,
            withErrors: 0,
          },
          signatures: [],
        },
      },
    ]);

    expect(
      fixture.nativeElement.querySelector('[data-no-signatures]').textContent,
    ).toContain('No signatures found in this PDF.');
    expect(
      fixture.nativeElement.querySelector('[data-verify-verdict]').textContent,
    ).toContain('No signatures');
    expect(
      fixture.nativeElement.querySelectorAll('[data-signature-field]').length,
    ).toBe(0);
  });

  it('skips failed, null and malformed items while keeping valid results', async () => {
    await adoptItems([
      { inputPath: '/tmp/in/fail.pdf', success: false, details: signedDetails() },
      { inputPath: '/tmp/in/null.pdf', success: true, details: null },
      { inputPath: '/tmp/in/empty.pdf', success: true, details: {} },
      {
        inputPath: '/tmp/in/malformed.pdf',
        success: true,
        details: {
          signatureCount: 1,
          fileName: 5,
          trustBundleUsed: 'yes',
          allSignaturesValid: 1,
          summary: 'nope',
          signatures: {
            fieldName: 'not-array',
          },
        },
      },
    ]);

    expect(component.results()).toHaveLength(1);
    const result = component.results()[0];
    expect(result.fileName).toBe('malformed.pdf');
    expect(result.trustBundleUsed).toBe(false);
    expect(result.allSignaturesValid).toBe(false);
    expect(result.signatures).toEqual([]);
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain('Inspeccionar firmas');
    expect(fixture.nativeElement.textContent).toContain(
      'Paquete de confianza (opcional)',
    );
  });
});
