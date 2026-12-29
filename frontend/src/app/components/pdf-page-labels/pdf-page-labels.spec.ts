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

import { PdfPageLabels } from './pdf-page-labels';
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

describe('PdfPageLabels', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<PdfPageLabels>;
  let component: PdfPageLabels;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'Ready to set page labels.',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_labels.pdf'),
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
      pageCount: 4,
      kind: 'pdf',
      exists: true,
    };
  }

  async function settlePlan(): Promise<void> {
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
  }

  function rows(): HTMLElement[] {
    return Array.from(
      fixture.nativeElement.querySelectorAll(
        '[data-label-row]',
      ) as NodeListOf<HTMLElement>,
    );
  }

  async function adoptItems(items: unknown[]): Promise<void> {
    const request: JobRequest = {
      toolId: 'tool.pdf.page_labels',
      mode: 'single',
      inputPaths: ['/tmp/in/doc.pdf'],
      outputDir: '',
      options: {
        mode: 'set',
        ranges:
          '[{"startPage":1,"style":"D","prefix":"","startNumber":1}]',
      },
    };
    component.onRunAgainStarted({
      jobId: 'job-page-labels-raw',
      request,
      plan: planResponse(request),
    });
    jobStateSubject.next({
      jobId: 'job-page-labels-raw',
      success: true,
      message: 'done',
      toolId: 'tool.pdf.page_labels',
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
      jobId: 'job-page-labels',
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
      jobId: 'job-page-labels',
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
      imports: [PdfPageLabels],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfPageLabels);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts in set mode with one decimal range and no results', () => {
    expect(component.mode()).toBe('set');
    expect(component.rows()).toHaveLength(1);
    expect(component.rows()[0]).toMatchObject({
      startPage: '1',
      style: 'D',
      prefix: '',
      startNumber: '1',
    });
    expect(component.results()).toHaveLength(0);
    expect(component.canRun()).toBe(false);
    expect(
      fixture.nativeElement
        .querySelector('[data-page-labels-mode="set"]')
        .getAttribute('aria-pressed'),
    ).toBe('true');
    expect(rows()).toHaveLength(1);
    expect(
      fixture.nativeElement.querySelector('[data-page-labels-results]'),
    ).toBeNull();
  });

  it('plans a single PDF with the default label range', async () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await settlePlan();
    detectChanges(fixture);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.page_labels');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/in/doc.pdf']);
    expect(request.options).toEqual({
      mode: 'set',
      ranges: '[{"startPage":1,"style":"D","prefix":"","startNumber":1}]',
    });
    expect(component.canRun()).toBe(true);
    expect(
      fixture.nativeElement.querySelector('[data-page-labels-badge]')
        .textContent,
    ).toContain('1 range(s)');
  });

  it('builds multiple ranges with add, edit, remove and emits strict JSON', async () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await settlePlan();
    detectChanges(fixture);

    component.addRow();
    detectChanges(fixture);
    expect(rows()).toHaveLength(2);
    const second = component.rows()[1];
    component.updateRow(second.id, 'startPage', '3');
    component.updateRow(second.id, 'style', 'r');
    component.updateRow(second.id, 'prefix', 'front-');
    component.updateRow(second.id, 'startNumber', '2');
    await settlePlan();

    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(JSON.parse(String(request.options?.['ranges']))).toEqual([
      { startPage: 1, style: 'D', prefix: '', startNumber: 1 },
      { startPage: 3, style: 'r', prefix: 'front-', startNumber: 2 },
    ]);

    component.removeRow(component.rows()[0].id);
    await settlePlan();
    detectChanges(fixture);
    expect(rows()).toHaveLength(1);
    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(JSON.parse(String(request.options?.['ranges']))).toEqual([
      { startPage: 3, style: 'r', prefix: 'front-', startNumber: 2 },
    ]);
  });

  it('switches between set and clear modes and sends empty ranges for clear', async () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await settlePlan();
    detectChanges(fixture);

    component.selectMode('clear');
    await settlePlan();
    detectChanges(fixture);

    const request = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(request.options).toEqual({ mode: 'clear', ranges: '[]' });
    expect(
      fixture.nativeElement.querySelector('[data-page-labels-rows]'),
    ).toBeNull();
    expect(
      fixture.nativeElement
        .querySelector('[data-page-labels-mode="clear"]')
        .getAttribute('aria-pressed'),
    ).toBe('true');
    expect(component.rows()).toHaveLength(1);

    component.selectMode('set');
    detectChanges(fixture);
    expect(
      fixture.nativeElement.querySelector('[data-page-labels-rows]'),
    ).not.toBeNull();
  });

  it('blocks run and clears the plan when a range is invalid', async () => {
    component.onPathsSelected(['/tmp/in/doc.pdf']);
    await settlePlan();
    detectChanges(fixture);
    expect(component.plan()).not.toBeNull();

    const row = component.rows()[0];
    component.updateRow(row.id, 'startPage', '0');
    detectChanges(fixture);
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(
      fixture.nativeElement.querySelector('.action-helper').textContent,
    ).toContain('Start page must be a whole number');

    component.updateRow(row.id, 'startPage', '5');
    detectChanges(fixture);
    expect(
      fixture.nativeElement.querySelector('.action-helper').textContent,
    ).toContain('must not exceed the PDF page count (4)');

    component.updateRow(row.id, 'startPage', '1');
    component.updateRow(row.id, 'style', '');
    component.updateRow(row.id, 'prefix', '');
    detectChanges(fixture);
    expect(
      fixture.nativeElement.querySelector('.action-helper').textContent,
    ).toContain('needs a style or a prefix');

    component.updateRow(row.id, 'prefix', 'Cover ');
    component.updateRow(row.id, 'startNumber', '-1');
    detectChanges(fixture);
    expect(
      fixture.nativeElement.querySelector('.action-helper').textContent,
    ).toContain('Start number must be empty or a whole number');

    component.updateRow(row.id, 'startNumber', '1');
    component.addRow();
    const added = component.rows()[1];
    component.updateRow(added.id, 'startPage', '1');
    detectChanges(fixture);
    expect(
      fixture.nativeElement.querySelector('.action-helper').textContent,
    ).toContain('unique and in ascending order');
  });

  it('renders set and clear results and skips malformed items', async () => {
    await adoptItems([
      {
        success: true,
        inputPath: '/tmp/in/doc.pdf',
        outputPath: '/tmp/in/doc_labels.pdf',
        details: {
          outputPath: '/tmp/in/doc_labels.pdf',
          mode: 'set',
          pageCount: 4,
          rangeCount: 2,
          ranges: [
            { startPage: 1, style: 'r', prefix: '', startNumber: 1 },
            { startPage: 3, style: 'D', prefix: 'p-', startNumber: 5 },
          ],
        },
      },
      {
        success: true,
        inputPath: '/tmp/in/plain.pdf',
        outputPath: '/tmp/in/plain_labels.pdf',
        details: {
          outputPath: '/tmp/in/plain_labels.pdf',
          mode: 'clear',
          pageCount: 3,
          rangeCount: 0,
          ranges: [],
        },
      },
      { success: false, details: { mode: 'set' } },
      { success: true, details: {} },
    ]);

    expect(component.results()).toHaveLength(2);
    const panel = fixture.nativeElement.querySelector(
      '[data-page-labels-results]',
    ) as HTMLElement;
    expect(panel).not.toBeNull();
    expect(panel.textContent).toContain('doc.pdf → doc_labels.pdf');
    expect(panel.textContent).toContain('Labels set');
    expect(panel.textContent).toContain('2 range(s) across 4 page(s)');
    const rangeRows = Array.from(
      panel.querySelectorAll('[data-label-range]'),
    ) as HTMLElement[];
    expect(rangeRows).toHaveLength(2);
    expect(rangeRows[0].textContent).toContain('Page 1');
    expect(rangeRows[0].textContent).toContain('roman lower');
    expect(rangeRows[1].textContent).toContain('prefix "p-"');
    expect(rangeRows[1].textContent).toContain('starts at 5');
    expect(panel.textContent).toContain('Labels cleared');
    expect(panel.textContent).toContain('Labels cleared across 3 page(s)');
    expect(
      panel.querySelector('[data-page-labels-no-labels]')?.textContent,
    ).toContain('No page labels remain');
  });

  it('applies set and clear options from a run-again request', () => {
    const setRequest: JobRequest = {
      toolId: 'tool.pdf.page_labels',
      mode: 'single',
      inputPaths: ['/tmp/in/doc.pdf'],
      outputDir: '',
      options: {
        mode: 'set',
        ranges:
          '[{"startPage":1,"style":"R","prefix":"","startNumber":1},{"startPage":3,"style":"D","prefix":"p-","startNumber":2}]',
      },
    };
    component.onRunAgainStarted({
      jobId: 'job-page-labels-set',
      request: setRequest,
      plan: planResponse(setRequest),
    });

    expect(component.mode()).toBe('set');
    expect(component.rows()).toHaveLength(2);
    expect(component.rows()[0]).toMatchObject({
      startPage: '1',
      style: 'R',
      startNumber: '1',
    });
    expect(component.rows()[1]).toMatchObject({
      startPage: '3',
      style: 'D',
      prefix: 'p-',
      startNumber: '2',
    });

    const clearRequest: JobRequest = {
      toolId: 'tool.pdf.page_labels',
      mode: 'single',
      inputPaths: ['/tmp/in/doc.pdf'],
      outputDir: '',
      options: { mode: 'clear', ranges: '[]' },
    };
    component.onRunAgainStarted({
      jobId: 'job-page-labels-clear',
      request: clearRequest,
      plan: planResponse(clearRequest),
    });

    expect(component.mode()).toBe('clear');
    expect(component.rows()).toHaveLength(0);
  });
});
