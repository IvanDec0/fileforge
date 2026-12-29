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

import { FileDecrypt } from './file-decrypt';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('FileDecrypt', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<FileDecrypt>;
  let component: FileDecrypt;
  let wailsSpy: MockedObject<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.age$/i, ''),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: { mode: request.options?.['mode'] ?? 'passphrase' },
      warnings: ['Decryption needs the matching passphrase or identity file.'],
    };
  }

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: 'age',
      sizeBytes: 120,
      kind: 'other',
      exists: true,
    };
  }

  function latestPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  async function typeInput(
    selector: string,
    value: string,
  ): Promise<HTMLInputElement> {
    const input = fixture.nativeElement.querySelector(
      selector,
    ) as HTMLInputElement;
    input.value = value;
    input.dispatchEvent(new Event('input'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    return input;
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
      verifyJob: vi.fn().mockName('Wails.verifyJob'),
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
      jobId: 'job-decrypt',
      status: 'queued',
    });
    const running: JobStatusResponse = {
      success: true,
      message: 'running',
      found: false,
    };
    wailsSpy.getJobStatus.mockResolvedValue(running);
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancelled',
      jobId: 'job-decrypt',
    });
    wailsSpy.verifyJob.mockResolvedValue({
      success: true,
      message: 'ok',
      outputs: [],
    });
    wailsSpy.openPath.mockResolvedValue({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openFileDialog.mockResolvedValue('');
    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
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
    wailsSpy.getThumbnail.mockResolvedValue(null);

    await TestBed.configureTestingModule({
      imports: [FileDecrypt],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(FileDecrypt);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  function element(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  it('renders the passphrase defaults and permanent-loss warning', () => {
    expect(component.mode()).toBe('passphrase');
    expect(component.canRun()).toBe(false);
    expect(element().querySelector('#file-decrypt-password')).not.toBeNull();
    expect(element().textContent).toContain(
      'Decryption needs the matching passphrase or identity file.',
    );
    expect(element().textContent).toContain(
      'Passphrases and identity contents are never saved, remembered or written to presets or history.',
    );
  });

  it('plans with the passphrase and clears it after running', async () => {
    component.onPathsSelected(['/tmp/in/notes.age']);
    await typeInput('#file-decrypt-password', 'sentinel-decrypt');

    const request = latestPlanRequest();
    expect(request.toolId).toBe('tool.files.decrypt');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      mode: 'passphrase',
      password: 'sentinel-decrypt',
    });
    expect(component.plan()?.outputs[0].outputPath).toBe('/tmp/in/notes');
    expect(component.canRun()).toBe(true);

    await component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const runRequest = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(runRequest.options).toEqual({
      mode: 'passphrase',
      password: 'sentinel-decrypt',
    });
    expect(component.password()).toBe('');
    expect(JSON.stringify(localStorage)).not.toContain('sentinel-decrypt');
    expect(
      Object.keys(localStorage).some((key) =>
        key.includes('tool.files.decrypt'),
      ),
    ).toBe(false);
  });

  it('switches to identity mode and sends only the identity file path', async () => {
    component.onPathsSelected(['/tmp/in/notes.age']);
    await typeInput('#file-decrypt-password', 'temporary');

    component.selectMode('identity');
    detectChanges(fixture);

    expect(element().querySelector('#file-decrypt-password')).toBeNull();
    expect(element().querySelector('#file-decrypt-identity')).not.toBeNull();
    expect(component.password()).toBe('');

    wailsSpy.openFileDialog.mockResolvedValue('/tmp/keys/age-key.txt');
    await component.chooseIdentityFile();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.identityPath()).toBe('/tmp/keys/age-key.txt');
    expect(latestPlanRequest().options).toEqual({
      mode: 'identity',
      identityPath: '/tmp/keys/age-key.txt',
    });
    expect(latestPlanRequest().options?.['password']).toBeUndefined();
    expect(component.canRun()).toBe(true);
  });

  it('accepts a pasted identity path', async () => {
    component.onPathsSelected(['/tmp/in/notes.age']);
    component.selectMode('identity');
    detectChanges(fixture);
    await typeInput('#file-decrypt-identity', '/tmp/pasted/key.txt');

    expect(latestPlanRequest().options).toEqual({
      mode: 'identity',
      identityPath: '/tmp/pasted/key.txt',
    });
  });

  it('renders page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(element().querySelector('.page-title')?.textContent).toContain(
      'Descifra archivos age',
    );
    expect(element().textContent).toContain(
      'Para descifrar se necesita la frase de contraseña',
    );
  });
});
