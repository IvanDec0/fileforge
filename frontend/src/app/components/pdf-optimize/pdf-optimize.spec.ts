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
import { Subject } from 'rxjs';

import { PdfOptimize } from './pdf-optimize';
import { DESTINATION_PRESETS } from '../../config/destination-presets';
import { I18nService } from '../../services/i18n.service';
import {
  TOOL_OPTIONS_STORAGE_PREFIX,
  toolOptionsStorageKey,
} from '../../services/preferences.service';
import { LAST_REQUEST_STORAGE_PREFIX } from '../../services/last-request.service';
import {
  FileInfo,
  JobProgressEvent,
  JobRequest,
  JobResultItem,
  JobResult,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('PdfOptimize', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfOptimize>;
  let component: PdfOptimize;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp',
      extension: 'pdf',
      sizeBytes: 2 * 1024 * 1024,
      kind: 'pdf',
      pageCount: 4,
      exists: true,
    };
  }

  function firstDir(path: string): string {
    const index = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'));
    return index > 0 ? path.slice(0, index) : '';
  }

  function fileStem(path: string): string {
    const name = path.split(/[\\/]/).pop() ?? 'document';
    return name.replace(/\.pdf$/i, '');
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const outputs = request.inputPaths.map((inputPath) => {
      const dir = request.outputDir || firstDir(inputPath);
      const name = `${fileStem(inputPath)}_optimized.pdf`;
      return {
        inputPath,
        outputPath: dir ? `${dir}/${name}` : name,
        outputKind: 'file',
        exists: false,
        adjusted: false,
      };
    });

    return {
      success: true,
      message: 'ok',
      outputs,
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function status(
    jobId: string,
    jobStatus: JobResult['status'],
    items: JobResultItem[],
  ): JobStatusResponse {
    return {
      success: true,
      message: jobStatus,
      found: true,
      result: {
        jobId,
        success: jobStatus === 'success',
        message: jobStatus,
        toolId: 'tool.pdf.optimize',
        status: jobStatus,
        progress: {
          current: jobStatus === 'running' ? 1 : items.length,
          total: items.length || 1,
          stage: jobStatus,
          message: jobStatus,
        },
        items,
        startedAt: 1,
        endedAt: jobStatus === 'running' ? undefined : 2,
      },
    };
  }

  function inputEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function checkedEvent(checked: boolean): Event {
    return { target: { checked } } as unknown as Event;
  }

  function preset(id: string) {
    const found = DESTINATION_PRESETS.find((candidate) => candidate.id === id);
    if (!found) {
      throw new Error(`missing preset ${id}`);
    }
    return found;
  }

  function lastPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  function clearToolStorage(): void {
    const prefixes = [TOOL_OPTIONS_STORAGE_PREFIX, LAST_REQUEST_STORAGE_PREFIX];
    const keys: string[] = [];
    for (let index = 0; index < localStorage.length; index += 1) {
      const key = localStorage.key(index);
      if (key && prefixes.some((prefix) => key.startsWith(prefix))) {
        keys.push(key);
      }
    }
    for (const key of keys) {
      localStorage.removeItem(key);
    }
  }

  function seedOptions(values: Record<string, unknown>): void {
    localStorage.setItem(
      toolOptionsStorageKey('tool.pdf.optimize'),
      JSON.stringify({ schemaVersion: 1, values }),
    );
  }

  function storedOptions(): Record<string, unknown> {
    return JSON.parse(
      localStorage.getItem(toolOptionsStorageKey('tool.pdf.optimize')) ?? '{}',
    );
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();

    wailsSpy = {
      planJob: vi.fn().mockName('Wails.planJob'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
      getThumbnail: vi.fn().mockName('Wails.getThumbnail'),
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
      listPresets: vi.fn().mockName('Wails.listPresets'),
    } as unknown as MockedObject<Wails>;
    wailsSpy.listPresets.mockResolvedValue({
      success: true,
      message: 'ok',
      presets: [],
    });

    jobProgressSubject = new Subject<JobProgressEvent>();
    (
      wailsSpy as unknown as {
        jobProgress$: unknown;
      }
    ).jobProgress$ = jobProgressSubject.asObservable();

    wailsSpy.planJob.mockImplementation((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map(fileInfo),
      }),
    );
    wailsSpy.getThumbnail.mockResolvedValue(null);
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockImplementation((jobId: string) =>
      Promise.resolve(status(jobId, 'running', [])),
    );
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancelled',
      jobId: 'job-1',
    });
    wailsSpy.openPath.mockResolvedValue({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
    wailsSpy.isRuntimeAvailable.mockReturnValue(true);
    wailsSpy.listTools.mockResolvedValue({
      success: true,
      message: 'ok',
      tools: [],
    });

    await TestBed.configureTestingModule({
      imports: [PdfOptimize],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfOptimize);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('plans one PDF with default compression and no metadata', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = lastPlanRequest();
    expect(request.toolId).toBe('tool.pdf.optimize');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/a.pdf']);
    expect(request.outputDir).toBe('');
    expect(request.options).toEqual({});
    expect(component.plan()?.outputs[0].outputPath).toBe(
      '/tmp/a_optimized.pdf',
    );
    expect(component.primaryLabel()).toBe('Optimize 1 PDF');
    expect(component.canRun()).toBe(true);
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(false);
  });

  it('rejects non-PDFs and duplicates with a notice', async () => {
    component.onPathsSelected(['/tmp/notes.txt', '/tmp/a.pdf', '/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/a.pdf']);
    expect(component.notice()?.text).toContain('notes.txt');
    expect(component.notice()?.text).toContain("isn't a PDF");
    expect(component.notice()?.text).toContain(
      'a.pdf is already in the queue.',
    );
  });

  it('adds and removes PDFs, switching between single and batch mode', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
    expect(lastPlanRequest().mode).toBe('batch');
    expect(component.primaryLabel()).toBe('Optimize 2 PDFs');
    expect(component.plan()?.outputs.length).toBe(2);
    expect(component.plan()?.outputs[1].outputPath).toBe(
      '/tmp/b_optimized.pdf',
    );

    component.removeFile('/tmp/a.pdf');
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/b.pdf']);
    expect(lastPlanRequest().mode).toBe('single');
    expect(component.primaryLabel()).toBe('Optimize 1 PDF');
  });

  it('sends trimmed metadata and the compression opt-out', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onCompressToggle({
      target: { checked: false },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(0);

    component.onMetadataInput('title', inputEvent('  Annual report  '));
    component.onMetadataInput('keywords', inputEvent('pdf, report'));
    component.onMetadataInput('author', inputEvent('   '));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    const request = lastPlanRequest();
    expect(request.options['compress']).toBe(false);
    expect(request.options['metadata']).toEqual({
      title: 'Annual report',
      keywords: 'pdf, report',
    });
    expect(request.mode).toBe('single');
  });

  it('turns compression on and plans a preset target', async () => {
    component.onCompressToggle(checkedEvent(false));
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.compress()).toBe(false);

    component.selectTargetPreset(preset('discord'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.compress()).toBe(true);
    expect(component.targetMb()).toBe(9.5);
    expect(component.activeTargetPresetId()).toBe('discord');
    expect(component.targetValid()).toBe(true);
    expect(component.targetSizeBytes()).toBe(9961472);

    const request = lastPlanRequest();
    expect(request.options['targetSizeBytes']).toBe(9961472);
    expect(request.options['compress']).toBeUndefined();
  });

  it('turns compression on when a custom target is typed', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onCompressToggle(checkedEvent(false));
    await vi.advanceTimersByTimeAsync(0);
    expect(component.compress()).toBe(false);

    component.onTargetInput(inputEvent('5'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.compress()).toBe(true);
    expect(component.activeTargetPresetId()).toBeNull();
    expect(lastPlanRequest().options['targetSizeBytes']).toBe(5242880);
  });

  it('blocks a target without compression', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectTargetPreset(preset('discord'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    const planCalls = vi.mocked(wailsSpy.planJob).mock.calls.length;

    component.onCompressToggle(checkedEvent(false));
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.targetValid()).toBe(true);
    expect(component.targetRequiresCompression()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(component.actionHelper()).toBe(
      'Enable compression to use a target size.',
    );
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(true);
  });

  it('shows the target preset on the plan card', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectTargetPreset(preset('discord'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const targetRow = fixture.nativeElement.querySelector(
      '.output-plan-target',
    ) as HTMLElement;
    expect(targetRow.textContent).toContain('Target');
    expect(targetRow.textContent).toContain('9.5 MB');
    expect(targetRow.textContent).toContain('Discord');
  });

  it('omits compression and metadata when nothing changes them', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onMetadataInput('title', inputEvent('  '));
    component.onMetadataInput('creator', inputEvent(''));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    const request = lastPlanRequest();
    expect(request.options['compress']).toBeUndefined();
    expect(request.options['metadata']).toBeUndefined();
  });

  it('resets compression and metadata to the defaults', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onCompressToggle({
      target: { checked: false },
    } as unknown as Event);
    component.onMetadataInput('title', inputEvent('Draft'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    component.resetAdvanced();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.compress()).toBe(true);
    expect(component.metadata()['title']).toBe('');
    expect(lastPlanRequest().options).toEqual({});
    expect(
      (
        fixture.nativeElement.querySelector(
          '#pdf-optimize-compress',
        ) as HTMLInputElement
      ).checked,
    ).toBe(true);
  });

  it('blocks the action and clears the plan for oversized metadata', async () => {
    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onMetadataInput('subject', inputEvent('a'.repeat(513)));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.metadataInvalid()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(component.actionHelper()).toBe(
      'Shorten each metadata value to 512 characters or fewer.',
    );
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(true);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('uses the chosen destination folder in the plan', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.destinationLabel()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);

    let request = lastPlanRequest();
    expect(request.outputDir).toBe('/tmp/out');
    expect(
      component.plan()?.outputs.map((output) => output.outputPath),
    ).toEqual(['/tmp/out/a_optimized.pdf', '/tmp/out/b_optimized.pdf']);

    component.useOriginalFolders();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('');
    expect(component.destinationLabel()).toBe('Next to each PDF');
    request = lastPlanRequest();
    expect(request.outputDir).toBe('');
  });

  it('keeps a failed plan as the source of truth and blocks the run', async () => {
    wailsSpy.planJob.mockResolvedValue({
      success: false,
      message: 'options.metadata.title must be at most 512 characters',
      outputs: [],
      error: {
        code: 'VALIDATION_INVALID_INPUT',
        detail_code: 'PDF_OPTIMIZE_METADATA_INVALID',
        message: 'options.metadata.title must be at most 512 characters',
      },
    });

    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.plan()?.success).toBe(false);
    expect(component.planBlocked()).toBe(true);
    expect(
      (
        fixture.nativeElement.querySelector(
          '.action-primary',
        ) as HTMLButtonElement
      ).disabled,
    ).toBe(true);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('plans and runs without a validation step, then observes', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.optimize');
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
    expect(wailsSpy.planJob).toHaveBeenCalledTimes(2);
    expect(
      (
        wailsSpy as unknown as {
          validateJob?: unknown;
        }
      ).validateJob,
    ).toBeUndefined();
    expect(wailsSpy.getJobStatus).toHaveBeenCalled();
    expect(component.isPolling()).toBe(true);
    expect(component.activeJobId()).toBe('job-1');
  });

  it('renders the optimized result and opens the output', async () => {
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-2',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(
      status('job-2', 'success', [
        {
          inputPath: '/tmp/a.pdf',
          outputPath: '/tmp/a_optimized.pdf',
          outputs: ['/tmp/a_optimized.pdf'],
          outputCount: 1,
          success: true,
          message: 'PDF optimized',
        },
      ]),
    );

    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.terminalJob()?.status).toBe('success');
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('1 PDF optimized');
    expect(text).toContain('a_optimized.pdf');

    const inspectedPaths = vi
      .mocked(wailsSpy.inspectFiles)
      .mock.calls.map((args) => args[0] as string[]);
    expect(
      inspectedPaths.some((paths) => paths.includes('/tmp/a_optimized.pdf')),
    ).toBe(true);

    (
      fixture.nativeElement.querySelector('.result-open') as HTMLButtonElement
    ).click();
    expect(wailsSpy.openPath).toHaveBeenCalledWith('/tmp/a_optimized.pdf');
  });

  it('renders the workbench header and no legacy validate step', () => {
    const element = fixture.nativeElement as HTMLElement;

    expect(element.querySelector('.eyebrow')?.textContent).toContain('PDF');
    expect(element.querySelector('.page-title')?.textContent).toContain('PDF');
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Optimize',
    );
    expect(element.querySelectorAll('.page-head a').length).toBe(0);

    const text = element.textContent as string;
    expect(text).toContain(
      'Compress PDFs and edit document metadata. Everything runs on this machine.',
    );
    expect(text).toContain('Leave blank to keep the existing value.');

    const legacy = component as unknown as Record<string, unknown>;
    expect(legacy['validate']).toBeUndefined();
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Optimizar');
    expect(title).toContain('PDF');
    expect(element.textContent).toContain('Comprimir PDF');
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir PDF');
  });

  it('restores the remembered options on init', async () => {
    seedOptions({
      compress: false,
      metadata: { title: 'Kept title' },
    });

    const recreated = TestBed.createComponent(PdfOptimize);
    detectChanges(recreated);
    await vi.advanceTimersByTimeAsync(0);

    expect(recreated.componentInstance.compress()).toBe(false);
    expect(recreated.componentInstance.metadata()['title']).toBe('Kept title');

    recreated.destroy();
  });

  it('saves the options and the submitted request after a successful run', async () => {
    component.onCompressToggle({
      target: { checked: false },
    } as unknown as Event);
    component.onMetadataInput('title', inputEvent('Draft'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(storedOptions()).toEqual({
      schemaVersion: 1,
      values: {
        compress: false,
        targetMb: null,
        metadata: {
          title: 'Draft',
          author: '',
          subject: '',
          keywords: '',
          creator: '',
        },
      },
    });

    const request = JSON.parse(
      localStorage.getItem(`${LAST_REQUEST_STORAGE_PREFIX}tool.pdf.optimize`) ??
        '{}',
    );
    expect(request.request.inputPaths).toEqual(['/tmp/a.pdf']);
    expect(request.request.options).toEqual({
      compress: false,
      metadata: { title: 'Draft' },
    });
  });

  it('keeps the remembered options when reset clears the form', async () => {
    seedOptions({ compress: false, metadata: { title: 'Kept title' } });

    const recreated = TestBed.createComponent(PdfOptimize);
    detectChanges(recreated);
    await vi.advanceTimersByTimeAsync(0);
    const page = recreated.componentInstance;

    page.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    void page.run();
    await vi.advanceTimersByTimeAsync(0);

    page.reset();
    await vi.advanceTimersByTimeAsync(0);

    expect(page.selectedPaths()).toEqual([]);
    expect(page.jobResult()).toBeNull();
    expect(page.compress()).toBe(false);
    expect(page.metadata()['title']).toBe('Kept title');
    expect(storedOptions()).toEqual({
      schemaVersion: 1,
      values: {
        compress: false,
        targetMb: null,
        metadata: {
          title: 'Kept title',
          author: '',
          subject: '',
          keywords: '',
          creator: '',
        },
      },
    });

    recreated.destroy();
  });

  it('adopts and observes a job started from run again', async () => {
    const request: JobRequest = {
      toolId: 'tool.pdf.optimize',
      mode: 'single',
      inputPaths: ['/tmp/a.pdf'],
      outputDir: '/tmp/out',
      options: {},
    };

    component.onRunAgainStarted({
      jobId: 'job-again-1',
      request,
      plan: planResponse(request),
    });
    await vi.advanceTimersByTimeAsync(0);

    expect(component.activeJobId()).toBe('job-again-1');
    expect(component.isPolling()).toBe(true);
    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.selectedPaths()).toEqual(['/tmp/a.pdf']);
    expect(component.jobResult()?.status).toBe('running');
    expect(wailsSpy.getJobStatus).toHaveBeenCalledWith('job-again-1');
  });
});
