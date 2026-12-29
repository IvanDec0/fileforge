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

import { PdfCompare } from './pdf-compare';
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

describe('PdfCompare', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<PdfCompare>;
  let component: PdfCompare;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const first = request.inputPaths[0] ?? '';
    return {
      success: true,
      message: 'Ready to compare 2 PDFs.',
      outputs: [
        {
          inputPath: first,
          outputPath: first.replace(/\.[^./\\]+$/, '_compare'),
          outputKind: 'directory',
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string, pageCount = 1): FileInfo {
    return {
      path,
      name: path.split('/').pop() ?? path,
      directory: '/tmp/in',
      extension: 'pdf',
      sizeBytes: 4096,
      pageCount,
      kind: 'pdf',
      exists: true,
    };
  }

  function changeEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function checkedEvent(checked: boolean): Event {
    return { target: { checked } } as unknown as Event;
  }

  async function settlePlan(): Promise<void> {
    await vi.advanceTimersByTimeAsync(0);
  }

  async function advanceOptions(): Promise<void> {
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
  }

  function compareDetails(): Record<string, unknown> {
    return {
      outputPath: '/tmp/in/original_compare',
      reportPath: '/tmp/in/original_compare/report.json',
      reportSchemaVersion: 1,
      mode: 'both',
      visualDpi: 120,
      threshold: 24,
      ignoreWhitespace: false,
      base: { name: 'original.pdf', pageCount: 2 },
      revised: { name: 'revised.pdf', pageCount: 3 },
      summary: {
        pagesCompared: 2,
        pagesAdded: 1,
        pagesRemoved: 0,
        textChangedPages: 1,
        textAddedLines: 0,
        textRemovedLines: 0,
        textChangedLines: 1,
        textHunks: 1,
        visualComparedPages: 2,
        visualChangedPages: 1,
        sizeMismatchPages: 1,
        diffImages: 1,
        identical: false,
      },
      diffImages: 1,
      warnings: ['Page sizes differ (100x100 vs 120x100 px at 120 DPI).'],
      pages: [
        {
          page: 1,
          status: 'compared',
          text: {
            changed: true,
            baseLines: 2,
            revisedLines: 2,
            addedLines: 0,
            removedLines: 0,
            changedLines: 1,
            truncated: false,
            hunks: [
              {
                kind: 'changed',
                baseStart: 2,
                baseEnd: 2,
                revisedStart: 2,
                revisedEnd: 2,
                baseLines: ['beta'],
                revisedLines: ['beta revised'],
              },
            ],
          },
          visual: {
            compared: true,
            width: 100,
            height: 100,
            dpi: 120,
            metrics: {
              mae: 0,
              rmse: 0,
              psnr: null,
              ssim: 1,
              diffPixels: 0,
              diffRatio: 0,
            },
          },
        },
        {
          page: 2,
          status: 'compared',
          text: {
            changed: false,
            baseLines: 1,
            revisedLines: 1,
            addedLines: 0,
            removedLines: 0,
            changedLines: 0,
            hunks: [],
          },
          visual: {
            compared: true,
            sizeMismatch: true,
            baseWidth: 100,
            baseHeight: 100,
            revisedWidth: 120,
            revisedHeight: 100,
            width: 120,
            height: 100,
            dpi: 120,
            diffImage: 'diff/page-0002.png',
            metrics: {
              mae: 12.5,
              rmse: 30.1,
              psnr: 28.4,
              ssim: 0.91,
              diffPixels: 400,
              diffRatio: 0.16,
              diffBounds: { x: 10, y: 12, width: 20, height: 20 },
            },
          },
          warnings: ['Page sizes differ; padded with white at the top-left.'],
        },
        {
          page: 3,
          status: 'added',
          added: true,
          warnings: [],
        },
      ],
    };
  }

  async function adoptItems(items: unknown[]): Promise<void> {
    const request: JobRequest = {
      toolId: 'tool.pdf.compare',
      mode: 'single',
      inputPaths: ['/tmp/in/original.pdf', '/tmp/in/revised.pdf'],
      outputDir: '',
      options: {
        mode: 'both',
        visualDpi: 120,
        threshold: 24,
        ignoreWhitespace: false,
      },
    };
    component.onRunAgainStarted({
      jobId: 'job-compare-raw',
      request,
      plan: planResponse(request),
    });
    jobStateSubject.next({
      jobId: 'job-compare-raw',
      success: true,
      message: 'done',
      toolId: 'tool.pdf.compare',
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
      jobId: 'job-compare',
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
      jobId: 'job-compare',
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
      imports: [PdfCompare],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfCompare);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts in text + visual mode with no results', () => {
    expect(component.mode()).toBe('both');
    expect(component.visualDpiText()).toBe('120');
    expect(component.thresholdText()).toBe('24');
    expect(component.ignoreWhitespace()).toBe(false);
    expect(component.results()).toHaveLength(0);
    expect(component.canRun()).toBe(false);
    expect(
      fixture.nativeElement.querySelector('[data-compare-results]'),
    ).toBeNull();
    expect(
      fixture.nativeElement
        .querySelector('[data-compare-mode="both"]')
        .getAttribute('aria-pressed'),
    ).toBe('true');
  });

  it('plans a single job with exactly two PDFs in queue order', async () => {
    component.onPathsSelected([
      '/tmp/in/original.pdf',
      '/tmp/in/revised.pdf',
    ]);
    await settlePlan();
    detectChanges(fixture);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.compare');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual([
      '/tmp/in/original.pdf',
      '/tmp/in/revised.pdf',
    ]);
    expect(request.options).toEqual({
      mode: 'both',
      visualDpi: 120,
      threshold: 24,
      ignoreWhitespace: false,
    });
    expect(component.canRun()).toBe(true);

    const roles = Array.from(
      fixture.nativeElement.querySelectorAll(
        '.compare-role',
      ) as NodeListOf<HTMLElement>,
    ).map((element) => ({
      badge: element
        .querySelector('.compare-role-badge')
        ?.textContent?.trim(),
      name: element.querySelector('.compare-role-name')?.textContent?.trim(),
    }));
    expect(roles).toEqual([
      { badge: 'Original', name: 'original.pdf' },
      { badge: 'Revised', name: 'revised.pdf' },
    ]);
    expect(
      fixture.nativeElement.querySelector('.order-hint').textContent,
    ).toContain('first PDF is the original');
  });

  it('reorders the pair and keeps the plan in sync', async () => {
    component.onPathsSelected([
      '/tmp/in/original.pdf',
      '/tmp/in/revised.pdf',
    ]);
    await settlePlan();

    component.onReorder({ path: '/tmp/in/revised.pdf', to: 0 });
    await settlePlan();
    detectChanges(fixture);

    const request = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(request.inputPaths).toEqual([
      '/tmp/in/revised.pdf',
      '/tmp/in/original.pdf',
    ]);
    const roles = Array.from(
      fixture.nativeElement.querySelectorAll(
        '.compare-role-badge',
      ) as NodeListOf<HTMLElement>,
    ).map((element) => element.textContent?.trim());
    expect(roles).toEqual(['Original', 'Revised']);
  });

  it('sends mode, dpi, threshold and whitespace options to the planner', async () => {
    component.onPathsSelected([
      '/tmp/in/original.pdf',
      '/tmp/in/revised.pdf',
    ]);
    await settlePlan();

    component.selectMode('visual');
    component.onVisualDpiInput(changeEvent('150'));
    component.onThresholdInput(changeEvent('40'));
    component.onIgnoreWhitespaceChange(checkedEvent(true));
    await advanceOptions();
    detectChanges(fixture);

    const request = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      mode: 'visual',
      visualDpi: 150,
      threshold: 40,
      ignoreWhitespace: true,
    });
    expect(
      fixture.nativeElement.querySelector('[data-compare-mode-badge]')
        .textContent,
    ).toContain('Visual diff');
  });

  it('blocks run and clears the plan when options are invalid', async () => {
    component.onPathsSelected([
      '/tmp/in/original.pdf',
      '/tmp/in/revised.pdf',
    ]);
    await settlePlan();
    detectChanges(fixture);
    expect(component.plan()).not.toBeNull();

    component.onVisualDpiInput(changeEvent('20'));
    detectChanges(fixture);

    expect(component.visualDpiValid()).toBe(false);
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(
      fixture.nativeElement.querySelector('.action-helper').textContent,
    ).toContain('between 72 and 200');
    expect(
      fixture.nativeElement.querySelector('.action-primary').disabled,
    ).toBe(true);

    component.onVisualDpiInput(changeEvent('120'));
    component.onThresholdInput(changeEvent('999'));
    detectChanges(fixture);
    expect(component.thresholdValid()).toBe(false);
    expect(component.canRun()).toBe(false);
    expect(
      fixture.nativeElement.querySelector('.action-helper').textContent,
    ).toContain('between 0 and 255');
  });

  it('renders per-page text hunks, visual metrics, size mismatch and warnings', async () => {
    await adoptItems([
      {
        success: true,
        inputPath: '/tmp/in/original.pdf',
        outputPath: '/tmp/in/original_compare',
        details: compareDetails(),
      },
    ]);

    expect(component.results()).toHaveLength(1);
    const result = component.results()[0];
    expect(result.base.name).toBe('original.pdf');
    expect(result.revised.pageCount).toBe(3);
    expect(result.pages).toHaveLength(3);
    expect(result.pages[0].text?.hunks[0].baseLines).toEqual(['beta']);
    expect(result.pages[1].visual?.metrics?.psnr).toBe(28.4);

    const panel = fixture.nativeElement.querySelector(
      '[data-compare-results]',
    ) as HTMLElement;
    expect(panel).not.toBeNull();
    expect(panel.textContent).toContain('original.pdf → revised.pdf');
    expect(panel.textContent).toContain(
      '/tmp/in/original_compare/report.json',
    );
    expect(panel.textContent).toContain('Differences found');
    expect(panel.textContent).toContain(
      'Page sizes differ (100x100 vs 120x100 px at 120 DPI).',
    );

    const page1 = panel.querySelector(
      '[data-compare-page="1"]',
    ) as HTMLElement;
    expect(page1.getAttribute('data-page-status')).toBe('changed');
    expect(page1.querySelector('[data-hunk-kind="changed"]')).not.toBeNull();
    expect(page1.textContent).toContain('beta revised');
    expect(page1.textContent).toContain('∞ (identical)');

    const page2 = panel.querySelector(
      '[data-compare-page="2"]',
    ) as HTMLElement;
    expect(page2.getAttribute('data-page-status')).toBe('changed');
    expect(page2.textContent).toContain('MAE');
    expect(page2.textContent).toContain('28.40 dB');
    expect(page2.textContent).toContain('16.00%');
    expect(page2.textContent).toContain('diff/page-0002.png');
    expect(
      page2.querySelector('[data-diff-image="diff/page-0002.png"]'),
    ).not.toBeNull();
    expect(page2.textContent).toContain('padded with white');

    const page3 = panel.querySelector(
      '[data-compare-page="3"]',
    ) as HTMLElement;
    expect(page3.getAttribute('data-page-status')).toBe('added');
    expect(page3.textContent).toContain('Added in revised');
  });

  it('skips failed or malformed items in the report panel', async () => {
    await adoptItems([
      { success: false, details: compareDetails() },
      { success: true, details: { mode: 'both' } },
    ]);

    expect(component.results()).toHaveLength(0);
    expect(
      fixture.nativeElement.querySelector('[data-compare-results]'),
    ).toBeNull();
  });

  it('applies options from a run-again request', () => {
    const request: JobRequest = {
      toolId: 'tool.pdf.compare',
      mode: 'single',
      inputPaths: ['/tmp/in/original.pdf', '/tmp/in/revised.pdf'],
      outputDir: '',
      options: {
        mode: 'text',
        visualDpi: 96,
        threshold: 8,
        ignoreWhitespace: true,
      },
    };
    component.onRunAgainStarted({
      jobId: 'job-compare-again',
      request,
      plan: planResponse(request),
    });

    expect(component.mode()).toBe('text');
    expect(component.visualDpiText()).toBe('96');
    expect(component.thresholdText()).toBe('8');
    expect(component.ignoreWhitespace()).toBe(true);
  });
});
