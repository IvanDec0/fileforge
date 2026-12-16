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

import { ArchiveCreate } from './archive-create';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('ArchiveCreate', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<ArchiveCreate>;
  let component: ArchiveCreate;
  let wailsSpy: MockedObject<Wails>;
  let engineAvailable: boolean;
  let planEntryCount: number;
  let planTotalBytes: number;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath: request.inputPaths.join(','),
          outputPath: '/tmp/out/archive.zip',
          outputKind: 'file',
          outputCount: 1,
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: {
        ...request.options,
        entryCount: planEntryCount,
        totalBytes: planTotalBytes,
        encrypted: typeof request.options['password'] === 'string',
      },
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split(/[\\/]/).pop() ?? path,
      directory: '/tmp/in',
      extension: '',
      sizeBytes: 1024,
      kind: 'document',
      exists: true,
    };
  }

  function latestPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  function formatButton(format: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-format="${format}"]`,
    ) as HTMLButtonElement;
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();

    engineAvailable = true;
    planEntryCount = 3;
    planTotalBytes = 4096;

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
      jobId: 'job-archive',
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
      jobId: 'job-archive',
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
    wailsSpy.getLocalCapabilities.mockImplementation(() =>
      Promise.resolve({
        success: true,
        message: 'ok',
        checks: [
          {
            id: 'sevenzip',
            label: '7-Zip',
            available: engineAvailable,
            required: false,
            detail: '',
            suggestion: '',
          },
        ],
        ocrLanguages: [],
      } as never),
    );

    await TestBed.configureTestingModule({
      imports: [ArchiveCreate],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(ArchiveCreate);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('sends the manifest defaults and switches format', async () => {
    component.onPathsSelected(['/tmp/in/photos']);
    await vi.advanceTimersByTimeAsync(0);

    let request = latestPlanRequest();
    expect(request.toolId).toBe('tool.files.archive');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      format: 'zip',
      level: 6,
      includeHidden: true,
      followSymlinks: false,
    });

    formatButton('tar.gz').click();
    await vi.advanceTimersByTimeAsync(0);

    request = latestPlanRequest();
    expect(request.options['format']).toBe('tar.gz');
    expect(component.format()).toBe('tar.gz');
  });

  it('shows password controls only when the engine is available', async () => {
    component.onPathsSelected(['/tmp/in/photos']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-password-section]')).not.toBeNull();

    component.onPassword({ target: { value: 'secret' } } as unknown as Event);
    component.onConfirmPassword({
      target: { value: 'secret' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(0);

    const request = latestPlanRequest();
    expect(request.options['password']).toBe('secret');
    expect(request.options['encryptHeaders']).toBe(false);
  });

  it('hides encryption and disables 7z without the engine', async () => {
    engineAvailable = false;
    fixture.destroy();
    fixture = TestBed.createComponent(ArchiveCreate);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-password-section]')).toBeNull();
    expect(element.querySelector('[data-engine-hint]')).not.toBeNull();
    expect(formatButton('7z').disabled).toBe(true);
    expect(component.engineAvailable()).toBe(false);
  });

  it('blocks a mismatched password confirmation', async () => {
    component.onPathsSelected(['/tmp/in/photos']);
    await vi.advanceTimersByTimeAsync(0);

    component.onPassword({ target: { value: 'one' } } as unknown as Event);
    component.onConfirmPassword({
      target: { value: 'two' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.passwordMismatch()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(component.helperText()).toContain('do not match');
  });

  it('renders the entry count and size estimate from the plan', async () => {
    planEntryCount = 12;
    planTotalBytes = 2048;
    component.onPathsSelected(['/tmp/in/photos']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const summary = (fixture.nativeElement as HTMLElement).querySelector(
      '.plan-summary',
    );
    expect(summary?.textContent).toContain('12 entries');
    expect(summary?.textContent).toContain('2 KB');
  });
});
