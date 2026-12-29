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

import { FileShred } from './file-shred';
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

describe('FileShred', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<FileShred>;
  let component: FileShred;
  let wailsSpy: MockedObject<Wails>;

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: 'txt',
      sizeBytes: 12,
      kind: 'document',
      exists: true,
    };
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const options = request.options ?? {};
    const passes = Number(options['passes'] ?? 1);
    const rows = request.inputPaths.map((path) => {
      const name = path.split(/[\\/]/).pop() ?? path;
      const rejected = name.startsWith('link');
      return {
        path,
        name,
        sizeBytes: 12,
        modifiedAt: 1,
        ...(rejected
          ? {
              problem: `${name} is a symbolic link; shred refuses to follow links`,
              problemCode: 'FILES_SHRED_SYMLINK_REFUSED',
            }
          : {}),
      };
    });
    return {
      success: !rows.some((row) => 'problem' in row),
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: '',
        outputKind: 'file',
        outputCount: 0,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: {
        passes,
        confirmPlan: 'hash-1',
        shreds: rows,
      },
      warnings: ['Shredding cannot be undone.'],
    };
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
      jobId: 'job-shred',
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
      jobId: 'job-shred',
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
      imports: [FileShred],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(FileShred);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the manifest defaults and shows the honest caveat', () => {
    const element = fixture.nativeElement as HTMLElement;

    expect(component.passes()).toBe(1);
    expect(component.canRun()).toBe(false);
    expect(element.textContent).toContain('Irreversible action');
    expect(element.textContent).toContain('SSDs with TRIM');
    expect(
      element.querySelector('[data-passes="1"]')?.getAttribute('aria-pressed'),
    ).toBe('true');
  });

  it('plans without writing and without confirmation until the dialog is accepted', async () => {
    component.onPathsSelected(['/tmp/in/alpha.txt']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    let request = latestPlanRequest();
    expect(request.toolId).toBe('tool.files.shred');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({ passes: 1, confirmPlan: '' });
    expect(component.rows().length).toBe(1);
    expect(component.canRun()).toBe(true);
    expect(element().textContent).toContain('alpha.txt');
    expect(wailsSpy.runJob).not.toHaveBeenCalled();

    component.requestRun();
    detectChanges(fixture);

    const dialog = element().querySelector('[role="dialog"]');
    expect(dialog).not.toBeNull();
    expect(dialog?.textContent).toContain('Shred files irreversibly?');
    expect(dialog?.textContent).toContain('1 file');
    expect(dialog?.textContent).toContain('SSDs with TRIM');
    expect(wailsSpy.runJob).not.toHaveBeenCalled();

    component.cancelConfirm();
    detectChanges(fixture);
    expect(element().querySelector('[role="dialog"]')).toBeNull();
    expect(wailsSpy.runJob).not.toHaveBeenCalled();

    component.requestRun();
    detectChanges(fixture);
    component.confirmRun();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      passes: 1,
      confirmPlan: 'hash-1',
      confirm: true,
    });
  });

  function element(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  it('sends the selected pass count when it changes', async () => {
    component.onPathsSelected(['/tmp/in/alpha.txt']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectPasses(3);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(latestPlanRequest().options?.['passes']).toBe(3);
    expect(latestPlanRequest().options?.['confirm']).toBeUndefined();
  });

  it('marks refused files in the preview and blocks the run', async () => {
    component.onPathsSelected(['/tmp/in/link-secret.txt']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.canRun()).toBe(false);
    const row = element().querySelector('.shred-row');
    expect(row?.getAttribute('data-state')).toBe('error');
    expect(row?.textContent).toContain('Symbolic links are refused');
    expect(
      (element().querySelector('.action-primary') as HTMLButtonElement).disabled,
    ).toBe(true);
  });

  it('never persists options or the last request for shred', async () => {
    component.onPathsSelected(['/tmp/in/alpha.txt']);
    await vi.advanceTimersByTimeAsync(0);
    component.requestRun();
    component.confirmRun();
    await vi.advanceTimersByTimeAsync(0);

    expect(
      Object.keys(localStorage).some(
        (key) =>
          key.includes('tool.files.shred') || key.includes('shred'),
      ),
    ).toBe(false);
  });

  it('renders page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(
      (fixture.nativeElement as HTMLElement).querySelector('.page-title')
        ?.textContent,
    ).toContain('Sobrescribe y');
    expect((fixture.nativeElement as HTMLElement).textContent).toContain(
      'Acción irreversible',
    );
  });
});
