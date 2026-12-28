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

import { PdfSign } from './pdf-sign';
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

describe('PdfSign', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<PdfSign>;
  let component: PdfSign;
  let wailsSpy: MockedObject<Wails>;

  const sentinel = 'sentinel-sign-password';

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_signed.pdf'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      // The backend must never echo the password. The fake mirrors it.
      effectiveOptions: {
        certificatePath: request.options?.['certificatePath'],
        visible: request.options?.['visible'],
      },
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

  function input(selector: string): HTMLInputElement {
    return fixture.nativeElement.querySelector(selector) as HTMLInputElement;
  }

  function typeInto(selector: string, value: string): void {
    const element = input(selector);
    element.value = value;
    element.dispatchEvent(new Event('input'));
    detectChanges(fixture);
  }

  function clickToggle(selector: string, checked: boolean): void {
    const element = input(selector);
    element.checked = checked;
    element.dispatchEvent(new Event('change'));
    detectChanges(fixture);
  }

  function terminalResult(): JobResult {
    return {
      jobId: 'job-sign',
      success: true,
      message: 'done',
      toolId: 'tool.pdf.sign',
      status: 'success',
      progress: { current: 1, total: 1, stage: 'success', message: 'done' },
      items: [
        {
          inputPath: '/tmp/in/doc.pdf',
          outputPath: '/tmp/in/doc_signed.pdf',
          outputs: ['/tmp/in/doc_signed.pdf'],
          outputCount: 1,
          success: true,
          message: 'PDF signed',
          details: {
            fieldName: 'Signature1',
            signerSubject: 'CN=FileForge Test Signer',
            page: 1,
            visible: false,
            outputPath: '/tmp/in/doc_signed.pdf',
            verified: true,
            verification: {
              signatureValid: true,
              digestValid: true,
              signedAttributesValid: true,
              chainTrusted: false,
              coversWholeDocument: true,
              warningCount: 3,
            },
          },
        },
      ],
      startedAt: 1,
      endedAt: 2,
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
      jobId: 'job-sign',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue({
      success: true,
      message: 'ok',
      found: true,
      result: terminalResult(),
    });
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancelled',
      jobId: 'job-sign',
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
      imports: [PdfSign],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfSign);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders empty certificate, password and geometry defaults', () => {
    expect(input('#pdf-sign-certificate').value).toBe('');
    expect(input('#pdf-sign-key').value).toBe('');
    expect(input('#pdf-sign-password').type).toBe('password');
    expect(input('#pdf-sign-password').value).toBe('');
    expect(input('#pdf-sign-visible').checked).toBe(false);
    expect(fixture.nativeElement.querySelector('#pdf-sign-page')).toBeNull();
    expect(component.outputBadge()).toBe('Invisible signature');
  });

  it('blocks signing until a certificate is chosen and unhides visible geometry', () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    detectChanges(fixture);
    expect(component.canRun()).toBe(false);
    expect(fixture.nativeElement.textContent).toContain(
      'Choose a certificate file to sign.',
    );

    typeInto('#pdf-sign-certificate', '/tmp/certs/signer.p12');
    expect(component.canRun()).toBe(true);
    expect(component.outputBadge()).toBe('Invisible signature');

    clickToggle('#pdf-sign-visible', true);
    expect(component.outputBadge()).toBe('Visible signature');
    expect(input('#pdf-sign-page').value).toBe('1');
    expect(input('#pdf-sign-width').value).toBe('200');
    expect(input('#pdf-sign-height').value).toBe('60');
  });

  it('picks certificate and key files with the native dialog', async () => {
    wailsSpy.openFileDialog.mockResolvedValueOnce('/tmp/certs/signer.p12');
    const certButton = fixture.nativeElement.querySelector(
      '[data-sign-browse-certificate]',
    ) as HTMLButtonElement;
    certButton.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(component.certificatePath()).toBe('/tmp/certs/signer.p12');
    expect(input('#pdf-sign-certificate').value).toBe('/tmp/certs/signer.p12');

    wailsSpy.openFileDialog.mockResolvedValueOnce('/tmp/certs/key.pem');
    const keyButton = fixture.nativeElement.querySelector(
      '[data-sign-browse-key]',
    ) as HTMLButtonElement;
    keyButton.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(component.privateKeyPath()).toBe('/tmp/certs/key.pem');
    expect(input('#pdf-sign-key').value).toBe('/tmp/certs/key.pem');
  });

  it('sends certificate, metadata and visible geometry to the planner', async () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    typeInto('#pdf-sign-certificate', '  /tmp/certs/signer.pfx  ');
    typeInto('#pdf-sign-key', '/tmp/certs/key.pem');
    typeInto('#pdf-sign-password', sentinel);
    typeInto('#pdf-sign-reason', 'Approval');
    typeInto('#pdf-sign-location', 'Buenos Aires');
    typeInto('#pdf-sign-name', 'Ada Lovelace');
    typeInto('#pdf-sign-contact', 'ada@example.test');
    clickToggle('#pdf-sign-visible', true);
    typeInto('#pdf-sign-page', '2');
    typeInto('#pdf-sign-x', '40');
    typeInto('#pdf-sign-y', '50');
    typeInto('#pdf-sign-width', '210');
    typeInto('#pdf-sign-height', '75');
    typeInto('#pdf-sign-font-size', '11');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.sign');
    expect(request.options).toEqual({
      certificatePath: '/tmp/certs/signer.pfx',
      privateKeyPath: '/tmp/certs/key.pem',
      password: sentinel,
      reason: 'Approval',
      location: 'Buenos Aires',
      name: 'Ada Lovelace',
      contactInfo: 'ada@example.test',
      visible: true,
      page: 2,
      x: 40,
      y: 50,
      width: 210,
      height: 75,
      fontSize: 11,
    });

    clickToggle('#pdf-sign-visible', false);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    const invisibleRequest = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(invisibleRequest.options?.['visible']).toBe(false);
    expect(invisibleRequest.options).not.toHaveProperty('page');
    expect(invisibleRequest.options).not.toHaveProperty('width');
  });

  it('blocks invalid visible geometry and explains why', () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    typeInto('#pdf-sign-certificate', '/tmp/certs/signer.p12');
    clickToggle('#pdf-sign-visible', true);

    typeInto('#pdf-sign-page', '0');
    expect(component.canRun()).toBe(false);
    expect(fixture.nativeElement.textContent).toContain(
      'The visible page must be 1 or higher.',
    );

    typeInto('#pdf-sign-page', '1');
    typeInto('#pdf-sign-width', '0');
    expect(component.canRun()).toBe(false);
    expect(fixture.nativeElement.textContent).toContain(
      'The visible box needs a positive width and height.',
    );

    typeInto('#pdf-sign-width', '200');
    typeInto('#pdf-sign-font-size', '0');
    expect(component.canRun()).toBe(false);
    expect(fixture.nativeElement.textContent).toContain(
      'The visible font size must be greater than 0.',
    );

    typeInto('#pdf-sign-font-size', '9');
    expect(component.canRun()).toBe(true);
  });

  it('clears the password and persists nothing after a successful run', async () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    typeInto('#pdf-sign-certificate', '/tmp/certs/signer.p12');
    typeInto('#pdf-sign-password', sentinel);
    detectChanges(fixture);
    expect(component.canRun()).toBe(true);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.password()).toBe('');
    expect(input('#pdf-sign-password').value).toBe('');
    expect(localStorage.getItem('ff-tool-options:tool.pdf.sign')).toBeNull();
    expect(localStorage.getItem('ff-last-request:tool.pdf.sign')).toBeNull();
    expect(JSON.stringify(localStorage)).not.toContain(sentinel);
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain('Firmar PDF con');
    expect(fixture.nativeElement.textContent).toContain(
      'Contraseña del certificado',
    );
  });
});
