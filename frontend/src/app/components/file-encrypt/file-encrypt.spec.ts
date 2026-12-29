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

import { FileEncrypt } from './file-encrypt';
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

describe('FileEncrypt', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<FileEncrypt>;
  let component: FileEncrypt;
  let wailsSpy: MockedObject<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '.age'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: ['age encrypts file contents only.'],
    };
  }

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: 'txt',
      sizeBytes: 3,
      kind: 'document',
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
      jobId: 'job-encrypt',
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
      jobId: 'job-encrypt',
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
      imports: [FileEncrypt],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(FileEncrypt);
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

  it('renders the passphrase defaults and warnings', () => {
    expect(component.mode()).toBe('passphrase');
    expect(component.canRun()).toBe(false);
    expect(element().querySelector('#file-encrypt-password')).not.toBeNull();
    expect(element().querySelector('#file-encrypt-confirm')).not.toBeNull();
    expect(element().textContent).toContain('There is no password recovery');
    expect(element().textContent).toContain(
      'Passphrases are never saved, remembered or written to presets or history.',
    );
  });

  it('plans only after files, passphrase and confirmation are present', async () => {
    wailsSpy.planJob.mockImplementation((req: JobRequest) =>
      Promise.resolve(planResponse(req)),
    );

    component.onPathsSelected(['/tmp/in/notes.txt']);
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.planJob).not.toHaveBeenCalled();

    await typeInput('#file-encrypt-password', 'correct horse');
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(element().textContent).toContain('The passphrases do not match.');

    await typeInput('#file-encrypt-confirm', 'correct horse');

    const planRequest = latestPlanRequest();
    expect(planRequest.toolId).toBe('tool.files.encrypt');
    expect(planRequest.mode).toBe('single');
    expect(planRequest.outputDir).toBe('');
    expect(planRequest.options).toEqual({
      mode: 'passphrase',
      password: 'correct horse',
    });
    expect(component.plan()?.outputs[0].outputPath).toBe('/tmp/in/notes.age');
    expect(component.canRun()).toBe(true);
  });

  it('submits the passphrase, clears the fields and never persists secrets', async () => {
    component.onPathsSelected(['/tmp/in/notes.txt']);
    await typeInput('#file-encrypt-password', 'sentinel-pass');
    await typeInput('#file-encrypt-confirm', 'sentinel-pass');

    await component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      mode: 'passphrase',
      password: 'sentinel-pass',
    });
    expect(component.password()).toBe('');
    expect(component.confirmPassword()).toBe('');
    expect(
      (element().querySelector('#file-encrypt-password') as HTMLInputElement)
        .value,
    ).toBe('');
    expect(JSON.stringify(localStorage)).not.toContain('sentinel-pass');
    expect(
      Object.keys(localStorage).some((key) =>
        key.includes('tool.files.encrypt'),
      ),
    ).toBe(false);
  });

  it('switches to recipient mode and sends only the public key', async () => {
    component.onPathsSelected(['/tmp/in/notes.txt']);
    await typeInput('#file-encrypt-password', 'temporary');
    await typeInput('#file-encrypt-confirm', 'temporary');

    component.selectMode('recipient');
    detectChanges(fixture);

    expect(element().querySelector('#file-encrypt-password')).toBeNull();
    expect(element().querySelector('#file-encrypt-recipient')).not.toBeNull();
    expect(element().textContent).toContain(
      'Keep the matching age identity file safe',
    );
    expect(component.password()).toBe('');
    expect(component.confirmPassword()).toBe('');

    await typeInput('#file-encrypt-recipient', 'age1example');
    expect(latestPlanRequest().options).toEqual({
      mode: 'recipient',
      recipient: 'age1example',
    });
  });

  it('lets the user pick a destination folder and reset to the originals', async () => {
    component.onPathsSelected(['/tmp/in/notes.txt']);
    await typeInput('#file-encrypt-password', 'pass');
    await typeInput('#file-encrypt-confirm', 'pass');

    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');
    await component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(latestPlanRequest().outputDir).toBe('/tmp/out');
    expect(component.destinationLabel()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);
    expect(element().textContent).toContain('Next to each original');

    component.useOriginalFolders();
    await vi.advanceTimersByTimeAsync(0);
    expect(latestPlanRequest().outputDir).toBe('');
    expect(component.isDefaultDestination()).toBe(true);
  });

  it('renders page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(element().querySelector('.page-title')?.textContent).toContain(
      'Cifra archivos con',
    );
    expect(element().textContent).toContain(
      'No hay recuperación de contraseña',
    );
  });
});
