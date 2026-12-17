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

import { Checksum } from './checksum';
import { ClipboardService } from '../../services/clipboard.service';
import { I18nService } from '../../services/i18n.service';
import { PreferencesService } from '../../services/preferences.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  JobResultItem,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

const SHA256_HELLO =
  'ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad';
const SHA256_OTHER =
  '9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08';
const SHA256_EXPECTED =
  '0000000000000000000000000000000000000000000000000000000000000000';

describe('Checksum', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<Checksum>;
  let component: Checksum;
  let wailsSpy: MockedObject<Wails>;
  let clipboardSpy: MockedObject<ClipboardService>;

  function sidecarPathFor(inputPath: string, algorithm = 'sha256'): string {
    return inputPath.replace(/\.[^./\\]+$/, `.${algorithm}`);
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: sidecarPathFor(inputPath),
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

  function terminalStatus(
    status: JobResult['status'],
    items: JobResultItem[],
  ): JobStatusResponse {
    const result: JobResult = {
      jobId: 'job-checksum',
      success: status === 'success',
      message: 'done',
      toolId: 'tool.files.checksum',
      status,
      progress: {
        current: 100,
        total: 100,
        stage: 'checksum',
        message: 'Done',
      },
      items,
      startedAt: 1,
      endedAt: 2,
    };
    return { success: true, message: 'done', found: true, result };
  }

  function algorithmButton(algorithm: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-algorithm="${algorithm}"]`,
    ) as HTMLButtonElement;
  }

  function modeButton(mode: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-mode="${mode}"]`,
    ) as HTMLButtonElement;
  }

  function latestPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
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
    clipboardSpy = {
      writeText: vi.fn().mockName('ClipboardService.writeText'),
    } as unknown as MockedObject<ClipboardService>;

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
      jobId: 'job-checksum',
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
      jobId: 'job-checksum',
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
    clipboardSpy.writeText.mockResolvedValue(true);

    await TestBed.configureTestingModule({
      imports: [Checksum],
      providers: [
        { provide: Wails, useValue: wailsSpy },
        { provide: ClipboardService, useValue: clipboardSpy },
      ],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(Checksum);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the manifest defaults', () => {
    const element = fixture.nativeElement as HTMLElement;

    expect(modeButton('generate').getAttribute('aria-pressed')).toBe('true');
    expect(modeButton('verify').getAttribute('aria-pressed')).toBe('false');
    expect(algorithmButton('sha256').getAttribute('aria-pressed')).toBe('true');
    expect(algorithmButton('sha1').getAttribute('aria-pressed')).toBe('false');
    expect(element.querySelector('#checksum-write-sidecar')).not.toBeNull();
    expect(component.canRun()).toBe(false);
    expect(component.primaryLabel()).toBe('Generate checksums');
    expect(component.outputBadge()).toBe('SHA-256 · Sidecars to write');
  });

  it('sends exactly the manifest option keys', async () => {
    component.onPathsSelected(['/tmp/in/hello.txt']);
    await vi.advanceTimersByTimeAsync(0);

    let request = latestPlanRequest();
    expect(request.toolId).toBe('tool.files.checksum');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/in/hello.txt']);
    expect(request.options).toEqual({
      mode: 'generate',
      algorithms: ['sha256'],
      writeSidecar: true,
    });

    component.selectAlgorithm('md5');
    await vi.advanceTimersByTimeAsync(0);

    request = latestPlanRequest();
    expect(request.options['algorithms']).toEqual(['md5']);
    expect(component.canRun()).toBe(true);

    component.selectMode('verify');
    await vi.advanceTimersByTimeAsync(0);

    request = latestPlanRequest();
    expect(request.options).toEqual({
      mode: 'verify',
      algorithms: ['md5'],
      writeSidecar: false,
    });
  });

  it('hides the sidecar toggle in verify mode and shows the checksum file field', async () => {
    component.onPathsSelected(['/tmp/in/hello.txt']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(
      (fixture.nativeElement as HTMLElement).querySelector(
        '#checksum-write-sidecar',
      ),
    ).not.toBeNull();

    component.selectMode('verify');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('#checksum-write-sidecar')).toBeNull();
    expect(element.querySelector('#checksum-sidecar-path')).not.toBeNull();
    expect(element.textContent).toContain('Checksums to read');
    expect(component.outputBadge()).toBe('SHA-256 · Verify');
    expect(component.primaryLabel()).toBe('Verify checksum');
  });

  it('switches the plan to digest-only when sidecar writing is off', async () => {
    component.onPathsSelected(['/tmp/in/hello.txt']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.textContent).toContain('Sidecars to write');

    const toggle = element.querySelector(
      '#checksum-write-sidecar',
    ) as HTMLInputElement;
    toggle.checked = false;
    toggle.dispatchEvent(new Event('change'));
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(element.textContent).toContain('Files to hash');
    expect(element.textContent).toContain('Nothing is written');
    expect(latestPlanRequest().options['writeSidecar']).toBe(false);
    expect(component.outputBadge()).toBe('SHA-256 · Digest only');
  });

  it('includes an explicit checksum file only in verify mode', async () => {
    component.onPathsSelected(['/tmp/in/hello.txt']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectMode('verify');
    component.sidecarPath.set('/tmp/in/SHA256SUMS');
    await vi.advanceTimersByTimeAsync(0);

    component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(latestPlanRequest().options['sidecarPath']).toBe(
      '/tmp/in/SHA256SUMS',
    );
    expect(component.destinationLabel()).toBe('/tmp/in/SHA256SUMS');
  });

  it('renders the planned sidecars before running', async () => {
    component.onPathsSelected(['/tmp/in/alpha.txt', '/tmp/in/beta.txt']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const text = (fixture.nativeElement as HTMLElement).textContent ?? '';
    expect(text).toContain('Sidecars to write');
    expect(text).toContain('alpha.sha256');
    expect(text).toContain('beta.sha256');
    expect(latestPlanRequest().mode).toBe('batch');
  });

  it('renders a verified digest with a copy action', async () => {
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('success', [
        {
          inputPath: '/tmp/in/hello.txt',
          outputPath: '',
          success: true,
          message: 'SHA-256 digest verified',
          details: {
            digest: SHA256_HELLO,
            algorithm: 'sha256',
            sizeBytes: 3,
            expectedDigest: SHA256_HELLO,
          },
        },
      ]),
    );

    component.onPathsSelected(['/tmp/in/hello.txt']);
    await vi.advanceTimersByTimeAsync(0);
    component.selectMode('verify');
    await vi.advanceTimersByTimeAsync(0);
    component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(component.terminalJob()?.status).toBe('success');
    expect(element.textContent).toContain('1 file verified');
    expect(element.textContent).toContain(SHA256_HELLO);
    expect(element.querySelector('.badge-success')?.textContent).toContain(
      'Verified',
    );

    const copy = element.querySelector(
      'button.digest-copy',
    ) as HTMLButtonElement;
    copy.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(clipboardSpy.writeText).toHaveBeenCalledWith(SHA256_HELLO);
    expect(element.textContent).toContain('Digest copied.');
  });

  it('renders a mismatch state with both digests', async () => {
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('partial_success', [
        {
          inputPath: '/tmp/in/hello.txt',
          outputPath: '',
          success: true,
          message: 'SHA-256 digest verified',
          details: {
            digest: SHA256_HELLO,
            algorithm: 'sha256',
            sizeBytes: 3,
            expectedDigest: SHA256_HELLO,
          },
        },
        {
          inputPath: '/tmp/in/other.txt',
          outputPath: '',
          success: false,
          message: 'checksum mismatch',
          details: {
            digest: SHA256_OTHER,
            algorithm: 'sha256',
            sizeBytes: 3,
            expectedDigest: SHA256_EXPECTED,
          },
          error: {
            code: 'ERROR_UNCLASSIFIED',
            detail_code: 'CHECKSUM_MISMATCH',
            message: 'SHA-256 checksum mismatch',
            details: {
              algorithm: 'sha256',
              expectedDigest: SHA256_EXPECTED,
              actualDigest: SHA256_OTHER,
            },
          },
        },
      ]),
    );

    component.onPathsSelected(['/tmp/in/hello.txt', '/tmp/in/other.txt']);
    await vi.advanceTimersByTimeAsync(0);
    component.selectMode('verify');
    await vi.advanceTimersByTimeAsync(0);
    component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const mismatch = element.querySelector(
      '.digest-row[data-state="mismatch"]',
    ) as HTMLElement | null;
    expect(mismatch).not.toBeNull();
    expect(mismatch?.textContent).toContain('Mismatch');
    expect(mismatch?.textContent).toContain(SHA256_OTHER);
    expect(mismatch?.textContent).toContain(SHA256_EXPECTED);
    expect(element.textContent).toContain(
      'This file does not match the expected digest.',
    );
    expect(element.querySelector('.badge-success')).not.toBeNull();
    expect(element.querySelector('.badge-danger')).not.toBeNull();
  });

  it('blocks the run above the 100-file cap', async () => {
    const paths = Array.from(
      { length: 101 },
      (_, index) => `/tmp/in/file-${index}.txt`,
    );

    component.onPathsSelected(paths);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(component.overLimit()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(element.textContent).toContain(
      'Remove 1 to stay within the 100-file limit.',
    );
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  });

  it('remembers the accepted options and restores them on init', async () => {
    component.onPathsSelected(['/tmp/in/hello.txt']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectAlgorithm('sha1');
    component.selectMode('verify');
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    component.run();
    await vi.advanceTimersByTimeAsync(0);

    const stored = TestBed.inject(PreferencesService).readToolOptions(
      'tool.files.checksum',
      1,
      ['mode', 'algorithm', 'writeSidecar'],
    );
    expect(stored).toEqual({
      mode: 'verify',
      algorithm: 'sha1',
      writeSidecar: true,
    });

    const restoredFixture = TestBed.createComponent(Checksum);
    detectChanges(restoredFixture);
    const restored = restoredFixture.componentInstance;

    expect(restored.mode()).toBe('verify');
    expect(restored.algorithm()).toBe('sha1');
    restoredFixture.destroy();
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Calcula y verifica',
    );
    expect(element.textContent).toContain('Algoritmo');
    expect(element.textContent).toContain('SHA-256');
    expect(element.textContent).toContain('Recomendado');
  });
});
