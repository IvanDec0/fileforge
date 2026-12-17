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

import { PdfProtect } from './pdf-protect';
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

describe('PdfProtect', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfProtect>;
  let component: PdfProtect;
  let wailsSpy: MockedObject<Wails>;

  const sentinel = 'sentinel-password';

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_protected.pdf'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      // The backend must never echo the password. The fake mirrors it.
      effectiveOptions: {
        mode: request.options?.['mode'],
        encryption: request.options?.['encryption'],
        permissions: request.options?.['permissions'],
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

  function userPasswordInput(): HTMLInputElement {
    return fixture.nativeElement.querySelector(
      '#pdf-protect-user-password',
    ) as HTMLInputElement;
  }

  function confirmPasswordInput(): HTMLInputElement {
    return fixture.nativeElement.querySelector(
      '#pdf-protect-confirm-password',
    ) as HTMLInputElement;
  }

  function typeInto(input: HTMLInputElement, value: string): void {
    input.value = value;
    input.dispatchEvent(new Event('input'));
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
      jobId: 'job-protect',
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
      jobId: 'job-protect',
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
      imports: [PdfProtect],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfProtect);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  function terminalResult(): JobResult {
    return {
      jobId: 'job-protect',
      success: true,
      message: 'done',
      toolId: 'tool.pdf.protect',
      status: 'success',
      progress: { current: 1, total: 1, stage: 'success', message: 'done' },
      items: [
        {
          inputPath: '/tmp/in/doc.pdf',
          outputPath: '/tmp/in/doc_protected.pdf',
          outputs: ['/tmp/in/doc_protected.pdf'],
          outputCount: 1,
          success: true,
          message: 'PDF encrypted',
          details: {
            pageCount: 1,
            passwordRequired: true,
            encryption: 'aes-256',
            permissions: {
              print: true,
              copy: false,
              modify: false,
              annotate: false,
            },
          },
        },
      ],
      startedAt: 1,
      endedAt: 2,
    };
  }

  it('renders empty password fields and never prefills them', () => {
    expect(userPasswordInput().type).toBe('password');
    expect(userPasswordInput().value).toBe('');
    expect(confirmPasswordInput().type).toBe('password');
    expect(confirmPasswordInput().value).toBe('');
    expect(fixture.nativeElement.textContent).not.toContain(sentinel);
  });

  it('blocks encrypt when the confirmation does not match', () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    detectChanges(fixture);

    typeInto(userPasswordInput(), sentinel);
    typeInto(confirmPasswordInput(), `${sentinel}-different`);

    expect(component.canRun()).toBe(false);
    expect(fixture.nativeElement.textContent).toContain('do not match');
  });

  it('clears the passwords and persists nothing after a successful run', async () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    typeInto(userPasswordInput(), sentinel);
    typeInto(confirmPasswordInput(), sentinel);
    detectChanges(fixture);

    expect(component.canRun()).toBe(true);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    detectChanges(fixture);

    expect(component.userPassword()).toBe('');
    expect(component.confirmPassword()).toBe('');
    expect(userPasswordInput().value).toBe('');
    expect(localStorage.getItem('ff-tool-options:tool.pdf.protect')).toBeNull();
    expect(localStorage.getItem('ff-last-request:tool.pdf.protect')).toBeNull();
    expect(JSON.stringify(localStorage)).not.toContain(sentinel);
  });

  it('sends the permissions and encryption the form shows', async () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    typeInto(userPasswordInput(), sentinel);
    typeInto(confirmPasswordInput(), sentinel);
    component.selectEncryption('aes-128');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options?.['encryption']).toBe('aes-128');
    expect(request.options?.['permissions']).toEqual({
      print: true,
      copy: false,
      modify: false,
      annotate: false,
    });
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain('Cifrar, desbloquear');
    expect(fixture.nativeElement.textContent).toContain(
      'Contraseña de usuario',
    );
  });
});
