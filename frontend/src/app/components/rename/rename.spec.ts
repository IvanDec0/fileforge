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

import { Rename } from './rename';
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

interface RenameRowFixture {
  source: string;
  target: string;
  sourceName: string;
  targetName: string;
  sizeBytes: number;
  modifiedAt: number;
  changed: boolean;
  needsHop: boolean;
  warnings: string[];
  problem?: string;
  problemCode?: string;
}

describe('Rename', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<Rename>;
  let component: Rename;
  let wailsSpy: MockedObject<Wails>;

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

  function renderRows(request: JobRequest): RenameRowFixture[] {
    const options = request.options ?? {};
    const template = String(options['template'] ?? '');
    const start = Number(options['start'] ?? 1);
    const step = Number(options['step'] ?? 1);
    const pad = Number(options['pad'] ?? 3);

    return request.inputPaths.map((path, index) => {
      const name = path.split(/[\\/]/).pop() ?? path;
      const match = name.match(/(\.[^.]+)$/);
      const extension = match ? match[1] : '';
      const stem = match ? name.slice(0, name.length - extension.length) : name;
      const counter = String(start + index * step).padStart(pad, '0');
      const targetName = template
        .replace(/\{name\}/g, stem)
        .replace(/\{ext\}/g, extension)
        .replace(/\{counter\}/g, counter)
        .replace(/\{date\}/g, '2024-01-02')
        .replace(/\{time\}/g, '03-04-05');
      return {
        source: path,
        target: `/tmp/in/${targetName}`,
        sourceName: name,
        targetName,
        sizeBytes: 3,
        modifiedAt: 1,
        changed: targetName !== name,
        needsHop: false,
        warnings: [],
      };
    });
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const rows = renderRows(request);
    const options = request.options ?? {};
    return {
      success: true,
      message: 'ok',
      outputs: rows
        .filter((row) => row.changed)
        .map((row) => ({
          inputPath: row.source,
          outputPath: '',
          outputKind: 'file',
          outputCount: 0,
          exists: false,
          adjusted: false,
        })),
      effectiveOptions: {
        template: options['template'],
        start: options['start'],
        step: options['step'],
        pad: options['pad'],
        case: options['case'],
        normalize: options['normalize'],
        confirmPlan: 'hash-1',
        dir: '/tmp/in',
        renames: rows,
      },
      warnings: [],
    };
  }

  function status(): JobStatusResponse {
    return { success: true, message: 'running', found: false };
  }

  function latestPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  function runButton(): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      '.action-primary',
    ) as HTMLButtonElement;
  }

  function templateInput(): HTMLInputElement {
    return fixture.nativeElement.querySelector(
      '#rename-template',
    ) as HTMLInputElement;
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
      jobId: 'job-rename',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockImplementation(() => Promise.resolve(status()));
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancelled',
      jobId: 'job-rename',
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
      imports: [Rename],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(Rename);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the manifest defaults and keeps the run disabled', () => {
    expect(templateInput().value).toBe('');
    expect(component.start()).toBe(1);
    expect(component.step()).toBe(1);
    expect(component.pad()).toBe(3);
    expect(component.caseMode()).toBe('keep');
    expect(component.normalize()).toBe('NFC');
    expect(component.canRun()).toBe(false);
    expect(runButton().disabled).toBe(true);
  });

  it('sends exactly the manifest option keys and shows the preview', async () => {
    component.onPathsSelected(['/tmp/in/alpha.txt', '/tmp/in/beta.txt']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.plan()).toBeNull();

    const input = templateInput();
    input.value = '{date}-{counter}-{name}{ext}';
    input.dispatchEvent(new Event('input'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = latestPlanRequest();
    expect(request.toolId).toBe('tool.files.rename');
    expect(request.mode).toBe('batch');
    expect(request.outputDir).toBe('');
    expect(request.options).toEqual({
      template: '{date}-{counter}-{name}{ext}',
      start: 1,
      step: 1,
      pad: 3,
      case: 'keep',
      normalize: 'NFC',
      confirmPlan: '',
    });

    expect(component.rows().length).toBe(2);
    expect(component.rows()[0].targetName).toBe('2024-01-02-001-alpha.txt');
    expect(component.rows()[1].targetName).toBe('2024-01-02-002-beta.txt');
    expect(component.changedCount()).toBe(2);
    expect(component.canRun()).toBe(true);

    const element = fixture.nativeElement as HTMLElement;
    const rows = element.querySelectorAll('.rename-row');
    expect(rows.length).toBe(2);
    expect(rows[0].textContent).toContain('alpha.txt');
    expect(rows[0].textContent).toContain('2024-01-02-001-alpha.txt');
  });

  it('inserts a token at the caret', () => {
    const input = templateInput();
    input.value = 'ab';
    input.dispatchEvent(new Event('input'));
    input.focus();
    input.setSelectionRange(1, 1);

    component.insertToken('{name}');

    expect(component.template()).toBe('a{name}b');
  });

  it('marks collisions in the preview and keeps the run disabled', async () => {
    wailsSpy.planJob.mockImplementation((request: JobRequest) => {
      const response = planResponse(request);
      response.success = false;
      response.message = 'collision';
      response.error = {
        code: 'VALIDATION_INVALID_INPUT',
        detail_code: 'RENAME_TARGET_EXISTS',
        message: 'beta.txt already exists',
      };
      const rows = response.effectiveOptions?.['renames'] as
        RenameRowFixture[] | undefined;
      if (rows && rows.length > 0) {
        rows[0].changed = true;
        rows[0].problem = 'beta.txt already exists';
        rows[0].problemCode = 'RENAME_TARGET_EXISTS';
      }
      return Promise.resolve(response);
    });

    component.onPathsSelected(['/tmp/in/alpha.txt', '/tmp/in/beta.txt']);
    await vi.advanceTimersByTimeAsync(0);

    const input = templateInput();
    input.value = 'beta.txt';
    input.dispatchEvent(new Event('input'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.collisions()).toBeGreaterThan(0);
    expect(component.canRun()).toBe(false);
    expect(runButton().disabled).toBe(true);

    const row = (fixture.nativeElement as HTMLElement).querySelector(
      '.rename-row',
    );
    expect(row?.getAttribute('data-state')).toBe('error');
    expect(row?.textContent).toContain(
      'A file with the new name already exists in this folder.',
    );
  });

  it('requires the blocking confirmation before running', async () => {
    component.onPathsSelected(['/tmp/in/alpha.txt']);
    await vi.advanceTimersByTimeAsync(0);

    const input = templateInput();
    input.value = 'new-{name}{ext}';
    input.dispatchEvent(new Event('input'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.canRun()).toBe(true);
    component.requestRun();
    detectChanges(fixture);

    const dialog = (fixture.nativeElement as HTMLElement).querySelector(
      '[role="dialog"]',
    );
    expect(dialog).not.toBeNull();
    expect(dialog?.textContent).toContain('Rename files in place?');
    expect(dialog?.textContent).toContain('1 file');
    expect(wailsSpy.runJob).not.toHaveBeenCalled();

    component.cancelConfirm();
    detectChanges(fixture);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();

    component.requestRun();
    detectChanges(fixture);
    component.confirmRun();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.options?.['confirmPlan']).toBe('hash-1');
    expect(request.options?.['template']).toBe('new-{name}{ext}');
  });

  it('clamps the counter options before planning', async () => {
    component.onPathsSelected(['/tmp/in/alpha.txt']);
    await vi.advanceTimersByTimeAsync(0);

    const input = templateInput();
    input.value = '{counter}{ext}';
    input.dispatchEvent(new Event('input'));

    component.onCounterInput('start', {
      target: { value: '-4' },
    } as unknown as Event);
    component.onCounterInput('step', {
      target: { value: '0' },
    } as unknown as Event);
    component.onCounterInput('pad', {
      target: { value: '30' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.start()).toBe(0);
    expect(component.step()).toBe(1);
    expect(component.pad()).toBe(12);

    const request = latestPlanRequest();
    expect(request.options?.['start']).toBe(0);
    expect(request.options?.['step']).toBe(1);
    expect(request.options?.['pad']).toBe(12);
  });
});
