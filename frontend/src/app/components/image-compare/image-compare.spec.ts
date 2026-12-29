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

import { ImageCompare } from './image-compare';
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

describe('ImageCompare', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<ImageCompare>;
  let component: ImageCompare;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const first = request.inputPaths[0] ?? '';
    return {
      success: true,
      message: 'Ready to compare 2 images.',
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

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split('/').pop() ?? path,
      directory: '/tmp/in',
      extension: 'png',
      sizeBytes: 2048,
      width: 64,
      height: 48,
      kind: 'image',
      exists: true,
    } as FileInfo;
  }

  function changeEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  async function settlePlan(): Promise<void> {
    await vi.advanceTimersByTimeAsync(0);
  }

  async function advanceOptions(): Promise<void> {
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
  }

  function changedDetails(overrides: Record<string, unknown> = {}): Record<string, unknown> {
    return {
      outputPath: '/tmp/in/base_compare',
      reportPath: '/tmp/in/base_compare/report.json',
      reportSchemaVersion: 1,
      threshold: 24,
      sizeMismatch: false,
      base: { name: 'base.png', width: 64, height: 48 },
      revised: { name: 'revised.png', width: 64, height: 48 },
      metrics: {
        mae: 12.5,
        rmse: 30.25,
        psnr: 28.4,
        ssim: 0.91,
        diffPixels: 320,
        diffRatio: 0.1042,
        diffBounds: { x: 10, y: 12, width: 20, height: 16 },
      },
      diffImage: 'diff.png',
      warnings: ['Images differ only within the threshold; no diff image was written.'],
      ...overrides,
    };
  }

  async function adoptItems(items: unknown[]): Promise<void> {
    const request: JobRequest = {
      toolId: 'tool.image.compare',
      mode: 'single',
      inputPaths: ['/tmp/in/base.png', '/tmp/in/revised.png'],
      outputDir: '',
      options: { threshold: 24 },
    };
    component.onRunAgainStarted({
      jobId: 'job-image-compare-raw',
      request,
      plan: planResponse(request),
    });
    jobStateSubject.next({
      jobId: 'job-image-compare-raw',
      success: true,
      message: 'done',
      toolId: 'tool.image.compare',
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
      jobId: 'job-image-compare',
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
      jobId: 'job-image-compare',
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
      imports: [ImageCompare],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(ImageCompare);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts with threshold 24 and no results', () => {
    expect(component.thresholdText()).toBe('24');
    expect(component.results()).toHaveLength(0);
    expect(component.canRun()).toBe(false);
    expect(
      fixture.nativeElement.querySelector('[data-image-compare-results]'),
    ).toBeNull();
    expect(
      fixture.nativeElement.querySelector('#image-compare-threshold'),
    ).not.toBeNull();
  });

  it('plans a single job with exactly two images in queue order', async () => {
    component.onPathsSelected(['/tmp/in/base.png', '/tmp/in/revised.png']);
    await settlePlan();
    detectChanges(fixture);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.image.compare');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual([
      '/tmp/in/base.png',
      '/tmp/in/revised.png',
    ]);
    expect(request.options).toEqual({ threshold: 24 });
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
      { badge: 'Base', name: 'base.png' },
      { badge: 'Revised', name: 'revised.png' },
    ]);
    expect(
      fixture.nativeElement.querySelector('.order-hint').textContent,
    ).toContain('first image is the base');
  });

  it('reorders the pair and keeps the plan in sync', async () => {
    component.onPathsSelected(['/tmp/in/base.png', '/tmp/in/revised.png']);
    await settlePlan();

    component.onReorder({ path: '/tmp/in/revised.png', to: 0 });
    await settlePlan();
    detectChanges(fixture);

    const request = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(request.inputPaths).toEqual([
      '/tmp/in/revised.png',
      '/tmp/in/base.png',
    ]);
    const badges = Array.from(
      fixture.nativeElement.querySelectorAll(
        '.compare-role-badge',
      ) as NodeListOf<HTMLElement>,
    ).map((element) => element.textContent?.trim());
    expect(badges).toEqual(['Base', 'Revised']);
  });

  it('sends threshold changes to the planner and blocks invalid values', async () => {
    component.onPathsSelected(['/tmp/in/base.png', '/tmp/in/revised.png']);
    await settlePlan();
    detectChanges(fixture);
    expect(component.plan()).not.toBeNull();

    component.onThresholdInput(changeEvent('40'));
    await advanceOptions();
    const request = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(request.options).toEqual({ threshold: 40 });
    expect(
      fixture.nativeElement.querySelector('[data-image-compare-badge]')
        .textContent,
    ).toContain('Threshold 40');

    component.onThresholdInput(changeEvent('999'));
    detectChanges(fixture);
    expect(component.thresholdValid()).toBe(false);
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(
      fixture.nativeElement.querySelector('.action-helper').textContent,
    ).toContain('between 0 and 255');
    expect(
      fixture.nativeElement.querySelector('[data-image-compare-run]').disabled,
    ).toBe(true);
  });

  it('renders metrics, size mismatch, diff path and warnings from job details', async () => {
    await adoptItems([
      {
        success: true,
        inputPath: '/tmp/in/base.png',
        outputPath: '/tmp/in/base_compare',
        details: changedDetails(),
      },
      {
        success: true,
        inputPath: '/tmp/other/base.png',
        outputPath: '/tmp/other/base_compare',
        details: changedDetails({
          outputPath: '/tmp/other/base_compare',
          reportPath: '/tmp/other/base_compare/report.json',
          sizeMismatch: true,
          base: { name: 'wide.png', width: 80, height: 40 },
          revised: { name: 'narrow.png', width: 40, height: 40 },
          metrics: null,
          diffImage: '',
          warnings: ['Image sizes differ (80x40 vs 40x40); pixel comparison was skipped.'],
        }),
      },
    ]);

    expect(component.results()).toHaveLength(2);
    expect(component.results()[0].metrics?.diffPixels).toBe(320);
    expect(component.results()[1].sizeMismatch).toBe(true);

    const panel = fixture.nativeElement.querySelector(
      '[data-image-compare-results]',
    ) as HTMLElement;
    expect(panel).not.toBeNull();
    expect(panel.textContent).toContain('base.png → revised.png');
    expect(panel.textContent).toContain('Differences found');
    expect(panel.textContent).toContain('/tmp/in/base_compare/report.json');
    expect(panel.textContent).toContain('28.40 dB');
    expect(panel.textContent).toContain('10.42%');
    expect(panel.textContent).toContain('diff.png');
    expect(
      panel.querySelector('[data-image-compare-diff][data-diff-image="diff.png"]'),
    ).not.toBeNull();
    expect(panel.textContent).toContain('Size mismatch');
    expect(panel.textContent).toContain('80×40');
    expect(panel.textContent).toContain('pixel comparison was skipped');

    const results = Array.from(
      panel.querySelectorAll('[data-image-compare-result]'),
    ) as HTMLElement[];
    expect(results).toHaveLength(2);
    expect(
      results[1].querySelector('[data-image-compare-metrics]'),
    ).toBeNull();
  });

  it('renders identical metrics with the null PSNR label', async () => {
    await adoptItems([
      {
        success: true,
        inputPath: '/tmp/in/base.png',
        outputPath: '/tmp/in/base_compare',
        details: changedDetails({
          metrics: {
            mae: 0,
            rmse: 0,
            psnr: null,
            ssim: 1,
            diffPixels: 0,
            diffRatio: 0,
            diffBounds: null,
          },
          diffImage: '',
          warnings: [],
        }),
      },
    ]);

    const panel = fixture.nativeElement.querySelector(
      '[data-image-compare-results]',
    ) as HTMLElement;
    expect(panel.textContent).toContain('Identical');
    expect(panel.textContent).toContain('∞ (identical)');
    expect(panel.textContent).toContain('No pixels exceed the threshold');
    expect(panel.querySelector('[data-image-compare-diff]')).toBeNull();
  });

  it('skips failed or malformed items in the report panel', async () => {
    await adoptItems([
      { success: false, details: changedDetails() },
      { success: true, details: {} },
    ]);

    expect(component.results()).toHaveLength(0);
    expect(
      fixture.nativeElement.querySelector('[data-image-compare-results]'),
    ).toBeNull();
  });

  it('applies options from a run-again request', () => {
    const request: JobRequest = {
      toolId: 'tool.image.compare',
      mode: 'single',
      inputPaths: ['/tmp/in/base.png', '/tmp/in/revised.png'],
      outputDir: '',
      options: { threshold: 8 },
    };
    component.onRunAgainStarted({
      jobId: 'job-image-compare-again',
      request,
      plan: planResponse(request),
    });

    expect(component.thresholdText()).toBe('8');
  });
});
