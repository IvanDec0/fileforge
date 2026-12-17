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

import { PdfMerge } from './pdf-merge';
import { ActivityService, ActivityTask } from '../../services/activity.service';
import { I18nService } from '../../services/i18n.service';
import {
  FileInfo,
  JobProgressEvent,
  JobRequest,
  JobResult,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('PdfMerge', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfMerge>;
  let component: PdfMerge;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;
  let jobStateSubject: Subject<JobResult>;

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp',
      extension: 'pdf',
      sizeBytes: 4096,
      kind: 'pdf',
      pageCount: 3,
      exists: true,
    };
  }

  function firstDir(path: string): string {
    const index = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'));
    return index > 0 ? path.slice(0, index) : '';
  }

  function plannedOutput(request: JobRequest): string {
    const explicit = String(request.options['outputPath'] ?? '');
    if (explicit) {
      return explicit;
    }
    const first = request.inputPaths[0] ?? '';
    const dir = request.outputDir || firstDir(first);
    const stem = (first.split(/[\\/]/).pop() ?? 'document').replace(
      /\.pdf$/i,
      '',
    );
    const name = `${stem}_merged.pdf`;
    return dir ? `${dir}/${name}` : name;
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const outputPath = plannedOutput(request);
    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath: request.inputPaths.join(','),
          outputPath,
          outputKind: 'file',
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function result(
    jobId: string,
    status: JobResult['status'],
    items: JobResult['items'],
  ): JobStatusResponse {
    return {
      success: true,
      message: status,
      found: true,
      result: {
        jobId,
        success: status === 'success',
        message: status,
        toolId: 'tool.pdf.merge',
        status,
        progress: {
          current: status === 'running' ? 1 : 2,
          total: 2,
          stage: status,
          message: status,
        },
        items,
        startedAt: 1,
        endedAt: status === 'running' ? undefined : 2,
      },
    };
  }

  function runningStatus(jobId: string): JobStatusResponse {
    return result(jobId, 'running', []);
  }

  function successStatus(jobId: string, outputPath: string): JobStatusResponse {
    return result(jobId, 'success', [
      {
        inputPath: '/tmp/a.pdf,/tmp/b.pdf',
        outputPath,
        outputs: [outputPath],
        success: true,
        message: 'PDF merge successful',
      },
    ]);
  }

  function failedStatus(jobId: string): JobStatusResponse {
    return result(jobId, 'failed', [
      {
        inputPath: '/tmp/a.pdf,/tmp/b.pdf',
        outputPath: '',
        success: false,
        message: 'The merge failed.',
        error: {
          code: 'EXEC_IO_TRANSIENT',
          detail_code: 'PDF_MERGE_FAILED',
          message: 'The merge failed.',
        },
      },
    ]);
  }

  function inputEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function lastPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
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
      suggestOutputName: vi.fn().mockName('Wails.suggestOutputName'),
    } as unknown as MockedObject<Wails>;

    jobProgressSubject = new Subject<JobProgressEvent>();
    (
      wailsSpy as unknown as {
        jobProgress$: unknown;
      }
    ).jobProgress$ = jobProgressSubject.asObservable();
    jobStateSubject = new Subject<JobResult>();
    (
      wailsSpy as unknown as {
        jobState$: unknown;
      }
    ).jobState$ = jobStateSubject.asObservable();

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
      Promise.resolve(runningStatus(jobId)),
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
    wailsSpy.suggestOutputName.mockResolvedValue({
      success: true,
      message: 'no title',
      found: false,
    });

    await TestBed.configureTestingModule({
      imports: [PdfMerge],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfMerge);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
  });

  it('plans two PDFs and enables the primary action, while one PDF stays disabled', async () => {
    component.onPathsSelected(['/tmp/one.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(component.canRun()).toBe(false);
    const primary = fixture.nativeElement.querySelector(
      '.action-primary',
    ) as HTMLButtonElement;
    expect(primary.disabled).toBe(true);

    component.onPathsSelected(['/tmp/two.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.planJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.merge');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/one.pdf', '/tmp/two.pdf']);
    expect(request.outputDir).toBe('');
    expect(component.plan()?.success).toBe(true);
    expect(component.plan()?.outputs[0].outputPath).toBe('/tmp/one_merged.pdf');
    expect(component.canRun()).toBe(true);
    expect(component.primaryLabel()).toBe('Merge 2 PDFs');
    expect(primary.disabled).toBe(false);
  });

  it('shows a metadata suggestion and applies it when used', async () => {
    wailsSpy.suggestOutputName.mockResolvedValue({
      success: true,
      message: 'pdf title',
      found: true,
      suggestedName: 'Quarterly Report',
      source: 'pdf-title',
    });

    component.onPathsSelected(['/tmp/one.pdf', '/tmp/two.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.suggestOutputName).toHaveBeenCalledTimes(1);

    expect(wailsSpy.suggestOutputName).toHaveBeenCalledWith(
      'tool.pdf.merge',
      '/tmp/one.pdf',
    );
    const row = fixture.nativeElement.querySelector(
      '.output-plan-suggestion',
    ) as HTMLElement;
    expect(row).not.toBeNull();
    expect(row.textContent).toContain('Quarterly Report');

    const planCalls = vi.mocked(wailsSpy.planJob).mock.calls.length;
    (
      row.querySelector('.output-plan-suggestion-use') as HTMLButtonElement
    ).click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.customName()).toBe('Quarterly Report');
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls + 1);
    expect(lastPlanRequest().options['outputPath']).toBe(
      '/tmp/Quarterly Report.pdf',
    );
    expect(component.plan()?.outputs[0].outputPath).toBe(
      '/tmp/Quarterly Report.pdf',
    );
    expect(
      fixture.nativeElement.querySelector('.output-plan-suggestion'),
    ).toBeNull();
  });

  it('leaves the plan unchanged when the suggestion is ignored', async () => {
    wailsSpy.suggestOutputName.mockResolvedValue({
      success: true,
      message: 'pdf title',
      found: true,
      suggestedName: 'Quarterly Report',
      source: 'pdf-title',
    });

    component.onPathsSelected(['/tmp/one.pdf', '/tmp/two.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.customName()).toBe('');
    expect(lastPlanRequest().options['outputPath']).toBeUndefined();
    expect(component.plan()?.outputs[0].outputPath).toBe('/tmp/one_merged.pdf');
    expect(
      fixture.nativeElement.querySelector('.output-plan-suggestion'),
    ).not.toBeNull();

    component.clear();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.suggestedName()).toBe('');
    expect(
      fixture.nativeElement.querySelector('.output-plan-suggestion'),
    ).toBeNull();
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
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  });

  it('reordering changes the input order in the plan request', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.moveDown('/tmp/a.pdf');
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/b.pdf', '/tmp/a.pdf']);
    expect(component.fileItems().map((item) => item.name)).toEqual([
      'b.pdf',
      'a.pdf',
    ]);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.inputPaths).toEqual(['/tmp/b.pdf', '/tmp/a.pdf']);
    expect(wailsSpy.planJob).toHaveBeenCalledTimes(2);
  });

  it('sends one page range per input in queue order', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    expect(lastPlanRequest().options['inputPageRanges']).toBeUndefined();

    component.onPageRangeInput('/tmp/a.pdf', inputEvent('1-3'));
    component.onPageRangeInput('/tmp/b.pdf', inputEvent('5'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(lastPlanRequest().options['inputPageRanges']).toEqual(['1-3', '5']);
  });

  it('omits page ranges when every file keeps all pages', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onPageRangeInput('/tmp/a.pdf', inputEvent('  '));
    component.onPageRangeInput('/tmp/b.pdf', inputEvent(''));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(lastPlanRequest().options['inputPageRanges']).toBeUndefined();
  });

  it('keeps page ranges attached to the right file after reordering', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onPageRangeInput('/tmp/a.pdf', inputEvent('1'));
    component.onPageRangeInput('/tmp/b.pdf', inputEvent('2-4'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    component.moveDown('/tmp/a.pdf');
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/b.pdf', '/tmp/a.pdf']);
    expect(component.pageRanges()).toEqual({
      '/tmp/a.pdf': '1',
      '/tmp/b.pdf': '2-4',
    });
    expect(lastPlanRequest().options['inputPageRanges']).toEqual(['2-4', '1']);
  });

  it('drag reorder changes the submitted order and keeps each page range with its file', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf', '/tmp/c.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onPageRangeInput('/tmp/a.pdf', inputEvent('1'));
    component.onPageRangeInput('/tmp/b.pdf', inputEvent('2'));
    component.onPageRangeInput('/tmp/c.pdf', inputEvent('3'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const rows = Array.from(
      fixture.nativeElement.querySelectorAll('.file-queue-row'),
    ) as HTMLElement[];
    expect(rows.length).toBe(3);

    const transfer = new DataTransfer();
    const handle = rows[0].querySelector('.file-queue-drag') as HTMLElement;
    handle.dispatchEvent(
      new DragEvent('dragstart', {
        bubbles: true,
        cancelable: true,
        dataTransfer: transfer,
      }),
    );

    vi.spyOn(rows[2], 'getBoundingClientRect').mockReturnValue({
      top: 0,
      bottom: 60,
      height: 60,
      left: 0,
      right: 0,
      width: 0,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    } as DOMRect);
    rows[2].dispatchEvent(
      new DragEvent('dragover', {
        bubbles: true,
        cancelable: true,
        dataTransfer: transfer,
        clientY: 55,
      }),
    );
    rows[2].dispatchEvent(
      new DragEvent('drop', {
        bubbles: true,
        cancelable: true,
        dataTransfer: transfer,
        clientY: 55,
      }),
    );

    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.selectedPaths()).toEqual([
      '/tmp/b.pdf',
      '/tmp/c.pdf',
      '/tmp/a.pdf',
    ]);
    expect(component.fileItems().map((item) => item.name)).toEqual([
      'b.pdf',
      'c.pdf',
      'a.pdf',
    ]);
    expect(lastPlanRequest().inputPaths).toEqual([
      '/tmp/b.pdf',
      '/tmp/c.pdf',
      '/tmp/a.pdf',
    ]);
    expect(lastPlanRequest().options['inputPageRanges']).toEqual([
      '2',
      '3',
      '1',
    ]);
  });

  it('ignores a drag drop on the row itself and keeps the queue order', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const planCalls = vi.mocked(wailsSpy.planJob).mock.calls.length;
    const rows = Array.from(
      fixture.nativeElement.querySelectorAll('.file-queue-row'),
    ) as HTMLElement[];
    const transfer = new DataTransfer();
    const handle = rows[0].querySelector('.file-queue-drag') as HTMLElement;
    handle.dispatchEvent(
      new DragEvent('dragstart', {
        bubbles: true,
        cancelable: true,
        dataTransfer: transfer,
      }),
    );

    vi.spyOn(rows[0], 'getBoundingClientRect').mockReturnValue({
      top: 0,
      bottom: 60,
      height: 60,
      left: 0,
      right: 0,
      width: 0,
      x: 0,
      y: 0,
      toJSON: () => ({}),
    } as DOMRect);
    rows[0].dispatchEvent(
      new DragEvent('drop', {
        bubbles: true,
        cancelable: true,
        dataTransfer: transfer,
        clientY: 10,
      }),
    );

    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
    expect(vi.mocked(wailsSpy.planJob).mock.calls.length).toBe(planCalls);
  });

  it('drops the page range when its file is removed', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf', '/tmp/c.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onPageRangeInput('/tmp/a.pdf', inputEvent('1-2'));
    component.onPageRangeInput('/tmp/b.pdf', inputEvent('3'));
    component.onPageRangeInput('/tmp/c.pdf', inputEvent('4'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    component.removeFile('/tmp/a.pdf');
    await vi.advanceTimersByTimeAsync(0);

    expect(component.pageRanges()).toEqual({
      '/tmp/b.pdf': '3',
      '/tmp/c.pdf': '4',
    });
    expect(lastPlanRequest().inputPaths).toEqual(['/tmp/b.pdf', '/tmp/c.pdf']);
    expect(lastPlanRequest().options['inputPageRanges']).toEqual(['3', '4']);
  });

  it('renders one row per PDF and marks empty ranges as all pages', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const rows = fixture.nativeElement.querySelectorAll('.range-row');
    expect(rows.length).toBe(2);
    expect(fixture.nativeElement.querySelectorAll('.range-badge').length).toBe(
      2,
    );
    expect(
      fixture.nativeElement.querySelector('#pdf-merge-pages-0'),
    ).not.toBeNull();

    component.onPageRangeInput('/tmp/b.pdf', inputEvent('2'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(fixture.nativeElement.querySelectorAll('.range-badge').length).toBe(
      1,
    );
  });

  it('blocks the merge when the plan rejects a page range', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.planJob.mockImplementation((request: JobRequest) => {
      const ranges = request.options['inputPageRanges'] as string[] | undefined;
      if (ranges?.includes('9')) {
        return Promise.resolve({
          success: false,
          message: 'invalid page range',
          outputs: [],
          error: {
            code: 'PDF_MERGE_PAGE_RANGE_INVALID',
            detail_code: 'PDF_MERGE_PAGE_RANGE_INVALID',
            message: 'invalid page range "9" for a.pdf: page 9 is outside 1-3',
          },
        });
      }
      return Promise.resolve(planResponse(request));
    });

    component.onPageRangeInput('/tmp/a.pdf', inputEvent('9'));
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.plan()?.success).toBe(false);
    expect(component.planBlocked()).toBe(true);
    expect(fixture.nativeElement.textContent).toContain(
      'page 9 is outside 1-3',
    );
    const primary = fixture.nativeElement.querySelector(
      '.action-primary',
    ) as HTMLButtonElement;
    expect(primary.disabled).toBe(true);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('runs through runJob without a validation step and starts polling', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.merge');
    expect(request.inputPaths).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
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

    fixture.destroy();
  });

  it('drives progress and the terminal result from job events', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.isPolling()).toBe(true);

    jobProgressSubject.next({
      jobId: 'job-1',
      toolId: 'tool.pdf.merge',
      status: 'running',
      progress: {
        current: 1,
        total: 2,
        stage: 'merge',
        message: 'Merging 1 of 2',
        etaSeconds: 3,
      },
    });
    detectChanges(fixture);

    expect(component.jobResult()?.status).toBe('running');
    expect(component.jobResult()?.progress.stage).toBe('merge');
    expect(fixture.nativeElement.textContent).toContain('Merging 1 of 2');

    const completed = successStatus('job-1', '/tmp/a_merged.pdf');
    jobStateSubject.next(completed.result!);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.terminalJob()?.status).toBe('success');
    expect(component.isPolling()).toBe(false);
    expect(component.activeJobId()).toBe('');
    expect(component.outputInfos()['/tmp/a_merged.pdf'].sizeBytes).toBe(4096);
  });

  it('resumes an active job after navigation and follows its events', async () => {
    const task: ActivityTask = {
      id: 'job-resumed',
      kind: 'tool',
      title: 'PDF Merge',
      route: '/pdf-merge',
      toolId: 'tool.pdf.merge',
      status: 'running',
      stage: 'merge',
      message: 'Merging 1 of 2',
      current: 1,
      total: 2,
      percent: 50,
      startedAt: 1,
      endedAt: null,
      etaSeconds: 3,
      inputCount: 2,
      outputCount: 0,
      errorMessage: '',
    };
    const activity = TestBed.inject(ActivityService);
    vi.spyOn(activity, 'activeJobForTool').mockReturnValue(task);
    wailsSpy.getJobStatus.mockResolvedValue(runningStatus('job-resumed'));

    const resumedFixture = TestBed.createComponent(PdfMerge);
    detectChanges(resumedFixture);
    await vi.advanceTimersByTimeAsync(0);

    const resumed = resumedFixture.componentInstance;
    expect(resumed.activeJobId()).toBe('job-resumed');
    expect(resumed.jobResult()?.status).toBe('running');
    expect(resumed.isPolling()).toBe(true);

    jobProgressSubject.next({
      jobId: 'job-resumed',
      toolId: 'tool.pdf.merge',
      status: 'running',
      progress: {
        current: 2,
        total: 2,
        stage: 'finalize',
        message: 'Writing the merged PDF',
      },
    });
    detectChanges(resumedFixture);

    expect(resumed.jobResult()?.progress.stage).toBe('finalize');
    expect(resumedFixture.nativeElement.textContent).toContain(
      'Writing the merged PDF',
    );

    const completed = successStatus('job-resumed', '/tmp/a_merged.pdf');
    jobStateSubject.next(completed.result!);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(resumedFixture);

    expect(resumed.terminalJob()?.status).toBe('success');
    expect(resumed.isPolling()).toBe(false);
    expect(resumed.activeJobId()).toBe('');

    resumedFixture.destroy();
  });

  it('loads output details on terminal success and opens the result', async () => {
    const outputPath = '/tmp/a_merged.pdf';
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-2',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(successStatus('job-2', outputPath));

    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.terminalJob()?.status).toBe('success');
    expect(component.isPolling()).toBe(false);
    expect(component.activeJobId()).toBe('');

    const inspectedPaths = vi
      .mocked(wailsSpy.inspectFiles)
      .mock.calls.map((args) => args[0] as string[]);
    expect(
      inspectedPaths.some(
        (paths) => paths.length === 1 && paths[0] === outputPath,
      ),
    ).toBe(true);
    expect(component.outputInfos()[outputPath].sizeBytes).toBe(4096);

    detectChanges(fixture);
    expect(fixture.nativeElement.textContent).toContain('PDF converted');

    void component.onOpen(outputPath);
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.openPath).toHaveBeenCalledWith(outputPath);

    void component.onReveal(outputPath);
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.revealInFolder).toHaveBeenCalledWith(outputPath);

    fixture.destroy();
  });

  it('uses the chosen folder in the plan request', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);
    expect(component.destinationLabel()).toBe('/tmp/out');

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.outputDir).toBe('/tmp/out');
    expect(component.plan()?.outputs[0].outputPath).toBe(
      '/tmp/out/a_merged.pdf',
    );

    component.useFirstPdfFolder();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('');
    expect(component.destinationLabel()).toBe('Next to the first PDF');
    const resetRequest = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(resetRequest.outputDir).toBe('');
  });

  it('builds options.outputPath from a custom file name', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    component.onCustomNameInput({
      target: { value: 'Final.PDF' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['outputPath']).toBe('/tmp/out/Final.pdf');
    expect(component.plan()?.outputs[0].outputPath).toBe('/tmp/out/Final.pdf');

    component.onCustomNameInput({
      target: { value: 'nested/Final' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(component.customNameInvalid()).toBe(true);
    expect(request.options['outputPath']).toBeUndefined();
    expect(fixture.nativeElement.textContent).toContain(
      'Use a file name, not a path.',
    );
    const primary = fixture.nativeElement.querySelector(
      '.action-primary',
    ) as HTMLButtonElement;
    expect(primary.disabled).toBe(true);
  });

  it('keeps Windows separators when joining a custom name', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('C:\\Out');

    component.onPathsSelected(['C:\\Docs\\a.pdf', 'C:\\Docs\\b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    component.onCustomNameInput({
      target: { value: 'Final' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['outputPath']).toBe('C:\\Out\\Final.pdf');
  });

  it('keeps the plan as the source of truth when the custom name exists', async () => {
    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.planJob.mockImplementation(() =>
      Promise.resolve({
        success: false,
        message: 'output file already exists',
        outputs: [],
        error: {
          code: 'VALIDATION_INVALID_INPUT',
          detail_code: 'PDF_MERGE_OUTPUT_ALREADY_EXISTS',
          message: 'output file already exists: /tmp/taken.pdf',
        },
      }),
    );

    component.onCustomNameInput({
      target: { value: 'taken' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.plan()?.success).toBe(false);
    expect(component.planBlocked()).toBe(true);
    expect(fixture.nativeElement.textContent).toContain(
      'A file with that name already exists.',
    );

    const primary = fixture.nativeElement.querySelector(
      '.action-primary',
    ) as HTMLButtonElement;
    expect(primary.disabled).toBe(true);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('retries a failed merge with the same inputs and options', async () => {
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-3',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(failedStatus('job-3'));

    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.terminalJob()?.status).toBe('failed');

    void component.retry();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(2);
    const firstRequest = vi.mocked(wailsSpy.runJob).mock
      .calls[0][0] as JobRequest;
    const retryRequest = vi.mocked(wailsSpy.runJob).mock
      .lastCall![0] as JobRequest;
    expect(retryRequest.inputPaths).toEqual(firstRequest.inputPaths);
    expect(retryRequest.options).toEqual(firstRequest.options);

    fixture.destroy();
  });

  it('no longer exposes the old validate step or confirmation modal', () => {
    detectChanges(fixture);

    const text = fixture.nativeElement.textContent as string;
    expect(text).not.toContain('Check settings');
    expect(text).not.toContain('Confirm merge order');
    expect(fixture.nativeElement.querySelector('.modal-backdrop')).toBeNull();

    const legacy = component as unknown as Record<string, unknown>;
    expect(legacy['showRunOrderConfirmation']).toBeUndefined();
    expect(legacy['validate']).toBeUndefined();
    expect(legacy['confirmRunOrderAndExecute']).toBeUndefined();
    expect(legacy['cancelRunOrderConfirmation']).toBeUndefined();
  });

  it('reset clears inputs and the custom name but keeps the output folder', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);

    component.onCustomNameInput({
      target: { value: 'custom' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    component.reset();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual([]);
    expect(component.fileItems()).toEqual([]);
    expect(component.customName()).toBe('');
    expect(component.plan()).toBeNull();
    expect(component.outputDir()).toBe('/tmp/out');
  });

  it('round-trips the advanced disclosure state', () => {
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const details = element.querySelector(
      'details.advanced',
    ) as HTMLDetailsElement;
    expect(details).toBeTruthy();
    expect(details.open).toBe(false);
    expect(component.advancedOpen()).toBe(false);

    details.open = true;
    details.dispatchEvent(new Event('toggle'));
    detectChanges(fixture);
    expect(component.advancedOpen()).toBe(true);

    component.advancedOpen.set(false);
    detectChanges(fixture);
    expect(details.open).toBe(false);

    component.advancedOpen.set(true);
    detectChanges(fixture);
    expect(details.open).toBe(true);
  });

  it('offers run again after a merge and repeats the same request once confirmed', async () => {
    let runs = 0;
    wailsSpy.runJob.mockImplementation(() => {
      runs += 1;
      return Promise.resolve({
        success: true,
        message: 'queued',
        jobId: runs === 1 ? 'job-first' : 'job-again',
        status: 'queued',
      });
    });

    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    const planned = lastPlanRequest();

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    jobStateSubject.next(
      successStatus('job-first', '/tmp/a_merged.pdf').result!,
    );
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const runAgain = fixture.nativeElement.querySelector(
      '.result-run-again',
    ) as HTMLButtonElement;
    expect(runAgain).not.toBeNull();

    runAgain.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.planJob).toHaveBeenCalledWith(planned);
    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);

    (
      fixture.nativeElement.querySelector(
        '.result-run-again-confirm',
      ) as HTMLButtonElement
    ).click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(2);
    expect(vi.mocked(wailsSpy.runJob).mock.lastCall![0]).toEqual(planned);
    expect(component.activeJobId()).toBe('job-again');
    expect(component.isPolling()).toBe(true);
    expect(component.selectedPaths()).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();

    component.onPathsSelected(['/tmp/a.pdf', '/tmp/b.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Unir');
    expect(title).toContain('PDF');
    expect(element.textContent).toContain('Todas las páginas');
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir PDF');
  });
});
