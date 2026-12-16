import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  type Mock,
  type MockedObject,
  vi,
} from 'vitest';
import { Subject } from 'rxjs';

import { ActivityService, ActivityTask } from '../services/activity.service';
import { DropIntakeService } from '../services/drop-intake.service';
import { I18nService } from '../services/i18n.service';
import { LastRequestService } from '../services/last-request.service';
import { ShortcutService } from '../services/shortcut.service';
import {
  FileInfo,
  JobProgressEvent,
  JobRequest,
  JobResult,
  JobStatusResponse,
  PlanJobResponse,
  RunJobResponse,
  UndoResult,
  VerificationReport,
  Wails,
} from '../services/wails';
import {
  ToolRunController,
  ToolRunControllerConfig,
  toolPathKey,
} from './tool-run-controller';

const REQUEST: JobRequest = {
  toolId: 'tool.pdf.merge',
  mode: 'single',
  inputPaths: ['/tmp/a.pdf'],
  outputDir: '',
  options: {},
};

const MESSAGES: ToolRunControllerConfig['messages'] = {
  start: 'pdfMerge.error.start',
  planFailed: 'pdfMerge.error.plan',
  waiting: 'pdfMerge.status.waiting',
  inspectFailed: 'pdfMerge.error.inspect',
  statusMissing: 'pdfMerge.error.status',
  cancelFailed: 'pdfMerge.error.cancel',
  openFileFailed: 'pdfMerge.error.openFile',
  revealFailed: 'pdfMerge.error.openFolder',
};

const NOTICE: ToolRunControllerConfig['notice'] = {
  rejectedOne: 'pdfMerge.notice.rejectedOne',
  rejectedMany: 'pdfMerge.notice.rejectedMany',
  duplicateOne: 'pdfMerge.notice.duplicateOne',
  duplicateMany: 'pdfMerge.notice.duplicateMany',
  rejectedManyFormat: 'names',
};

const I18N = {
  t: (key: string, params?: Record<string, unknown>) =>
    params ? `${key}:${JSON.stringify(params)}` : key,
  tOr: (_key: string, fallback: string) => fallback,
} as unknown as I18nService;

function planResponse(): PlanJobResponse {
  return {
    success: true,
    message: 'ok',
    outputs: [
      {
        inputPath: '/tmp/a.pdf',
        outputPath: '/tmp/a_merged.pdf',
        outputKind: 'file',
        exists: false,
        adjusted: false,
      },
    ],
  };
}

function runResponse(jobId = 'job-1'): RunJobResponse {
  return {
    success: true,
    message: 'queued',
    jobId,
    status: 'queued',
  };
}

function jobResult(status: JobResult['status'], jobId = 'job-1'): JobResult {
  return {
    jobId,
    success: status === 'success' || status === 'partial_success',
    message: status,
    toolId: 'tool.pdf.merge',
    status,
    progress: {
      current: status === 'running' ? 1 : 2,
      total: 2,
      stage: status,
      message: status,
    },
    items:
      status === 'success' || status === 'partial_success'
        ? [
            {
              inputPath: '/tmp/a.pdf',
              outputPath: '/tmp/a_merged.pdf',
              outputs: ['/tmp/a_merged.pdf'],
              success: true,
              message: 'done',
            },
          ]
        : [],
    startedAt: 1,
    endedAt: status === 'running' ? undefined : 2,
  };
}

function statusResponse(result: JobResult): JobStatusResponse {
  return { success: true, message: result.status, found: true, result };
}

function verificationReport(): VerificationReport {
  return {
    success: true,
    message: 'ok',
    outputs: [
      {
        path: '/tmp/a_merged.pdf',
        exists: true,
        sizeBytes: 10,
        checks: [{ label: 'exists', passed: true }],
      },
    ],
  } as VerificationReport;
}

function undoResult(message: string): UndoResult {
  return { success: true, message, moved: [], skipped: [] };
}

function fileInfo(path: string): FileInfo {
  return {
    path,
    name: path.split('/').pop() ?? path,
    directory: '/tmp',
    extension: 'pdf',
    sizeBytes: 42,
    kind: 'pdf',
    exists: true,
  };
}

describe('ToolRunController', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let wailsSpy: Wails;
  let jobProgress: Subject<JobProgressEvent>;
  let jobState: Subject<JobResult>;
  let activity: ActivityService;
  let dropIntake: DropIntakeService;
  let lastRequests: MockedObject<LastRequestService>;
  let planJob: Mock;
  let runJob: Mock;
  let getJobStatus: Mock;
  let cancelJob: Mock;
  let inspectFiles: Mock;
  let verifyJob: Mock;
  let undoJob: Mock;
  let restoreJob: Mock;
  let controller: ToolRunController;

  function create(
    overrides: Partial<ToolRunControllerConfig> = {},
  ): ToolRunController {
    return new ToolRunController({
      toolId: 'tool.pdf.merge',
      wails: wailsSpy,
      i18n: I18N,
      activity,
      dropIntake,
      lastRequests,
      buildRequest: () => REQUEST,
      acceptsPath: (path) => path.endsWith('.pdf'),
      canPlan: () => true,
      canRun: () => true,
      describeFileInfo: (info) =>
        typeof info.sizeBytes === 'number' ? `${info.sizeBytes} B` : '',
      messages: MESSAGES,
      notice: NOTICE,
      ...overrides,
    });
  }

  beforeEach(() => {
    planJob = vi.fn().mockName('planJob').mockResolvedValue(planResponse());
    runJob = vi.fn().mockName('runJob').mockResolvedValue(runResponse());
    getJobStatus = vi
      .fn()
      .mockName('getJobStatus')
      .mockImplementation((jobId: string) =>
        Promise.resolve(statusResponse(jobResult('running', jobId))),
      );
    cancelJob = vi
      .fn()
      .mockName('cancelJob')
      .mockResolvedValue({
        success: true,
        message: 'cancelled',
        jobId: 'job-1',
      });
    inspectFiles = vi
      .fn()
      .mockName('inspectFiles')
      .mockImplementation((paths: string[]) =>
        Promise.resolve({
          success: true,
          message: 'ok',
          files: paths.map(fileInfo),
        }),
      );
    verifyJob = vi
      .fn()
      .mockName('verifyJob')
      .mockResolvedValue(verificationReport());
    undoJob = vi
      .fn()
      .mockName('undoJob')
      .mockResolvedValue(undoResult('Moved to trash.'));
    restoreJob = vi
      .fn()
      .mockName('restoreJob')
      .mockResolvedValue(undoResult('Restored.'));

    jobProgress = new Subject<JobProgressEvent>();
    jobState = new Subject<JobResult>();

    wailsSpy = {
      jobProgress$: jobProgress.asObservable(),
      jobState$: jobState.asObservable(),
      planJob,
      runJob,
      getJobStatus,
      cancelJob,
      inspectFiles,
      verifyJob,
      undoJob,
      restoreJob,
      getThumbnail: vi.fn().mockName('getThumbnail').mockResolvedValue(null),
      openPath: vi
        .fn()
        .mockName('openPath')
        .mockResolvedValue({ success: true, message: 'opened' }),
      revealInFolder: vi
        .fn()
        .mockName('revealInFolder')
        .mockResolvedValue({ success: true, message: 'revealed' }),
      openFileDialog: vi.fn().mockName('openFileDialog').mockResolvedValue(''),
      openMultipleFilesDialog: vi
        .fn()
        .mockName('openMultipleFilesDialog')
        .mockResolvedValue([]),
    } as unknown as Wails;

    activity = {
      activeJobForTool: vi
        .fn()
        .mockName('activeJobForTool')
        .mockReturnValue(null),
    } as unknown as ActivityService;

    dropIntake = {
      take: vi.fn().mockName('take').mockReturnValue([]),
    } as unknown as DropIntakeService;

    lastRequests = {
      save: vi.fn().mockName('LastRequestService.save'),
      get: vi.fn().mockName('LastRequestService.get'),
      clear: vi.fn().mockName('LastRequestService.clear'),
    } as unknown as MockedObject<LastRequestService>;

    controller = create();
  });

  it('keeps a failed plan as the source of truth and never runs', async () => {
    planJob.mockResolvedValue({
      success: false,
      message: 'invalid page range',
      outputs: [],
      error: {
        code: 'EXEC_IO_TRANSIENT',
        detail_code: 'PDF_MERGE_PAGE_RANGE_INVALID',
        message: 'invalid page range',
      },
    });

    controller.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    expect(controller.plan()?.success).toBe(false);
    expect(controller.planError()?.detail_code).toBe(
      'PDF_MERGE_PAGE_RANGE_INVALID',
    );

    void controller.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(runJob).not.toHaveBeenCalled();
  });

  it('enriches the queue and reports rejected and duplicate intakes', async () => {
    controller.onPathsSelected(['/tmp/notes.txt', '/tmp/a.pdf', '/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    expect(controller.selectedPaths()).toEqual(['/tmp/a.pdf']);
    expect(controller.fileItems().length).toBe(1);
    expect(controller.fileItems()[0].meta).toBe('42 B');
    expect(controller.notice()?.text).toContain('pdfMerge.notice.rejectedOne');
    expect(controller.notice()?.text).toContain('pdfMerge.notice.duplicateOne');
    expect(planJob).toHaveBeenCalledTimes(1);
  });

  it('runs, observes progress and settles the terminal result', async () => {
    controller.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void controller.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(runJob).toHaveBeenCalledTimes(1);

    expect(runJob).toHaveBeenCalledWith(REQUEST);
    expect(controller.activeJobId()).toBe('job-1');
    expect(controller.isPolling()).toBe(true);

    jobProgress.next({
      jobId: 'job-1',
      toolId: 'tool.pdf.merge',
      status: 'running',
      progress: {
        current: 1,
        total: 2,
        stage: 'merge',
        message: 'Merging 1 of 2',
      },
    });

    expect(controller.jobResult()?.progress.stage).toBe('merge');

    jobState.next(jobResult('success'));
    await vi.advanceTimersByTimeAsync(0);

    expect(controller.terminalJob()?.status).toBe('success');
    expect(controller.isPolling()).toBe(false);
    expect(controller.activeJobId()).toBe('');
    expect(controller.outputInfos()['/tmp/a_merged.pdf'].sizeBytes).toBe(42);
  });

  it('stores the accepted request so the result card can repeat it', async () => {
    controller.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void controller.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(lastRequests.save).toHaveBeenCalledTimes(1);

    expect(lastRequests.save).toHaveBeenCalledWith(REQUEST);
  });

  it('does not store a request when the submission is rejected', async () => {
    runJob.mockResolvedValue({
      success: false,
      message: 'Could not start.',
      jobId: '',
      status: 'failed',
    });

    controller.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void controller.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(controller.jobError()?.message).toBe('Could not start.');
    expect(lastRequests.save).not.toHaveBeenCalled();
  });

  it('adopts a job started from run again and reattaches observation', async () => {
    const adopted: JobRequest[] = [];
    const adopting = create({
      onRunAgainAdopted: (request) => adopted.push(request),
    });
    const request: JobRequest = {
      toolId: 'tool.pdf.merge',
      mode: 'single',
      inputPaths: ['/tmp/a.pdf', '/tmp/b.pdf'],
      outputDir: '/tmp/out',
      options: { order: 'auto' },
    };

    adopting.adoptRunAgain({
      jobId: 'job-again',
      request,
      plan: planResponse(),
    });
    await vi.advanceTimersByTimeAsync(0);

    expect(adopted).toEqual([request]);
    expect(adopting.selectedPaths()).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
    expect(adopting.outputDir()).toBe('/tmp/out');
    expect(adopting.activeJobId()).toBe('job-again');
    expect(adopting.isPolling()).toBe(true);
    expect(adopting.jobResult()?.status).toBe('running');
    expect(getJobStatus).toHaveBeenCalledWith('job-again');
  });

  it('cancels the active job and surfaces a failed cancel', async () => {
    controller.activeJobId.set('job-1');
    cancelJob.mockResolvedValue({
      success: false,
      message: 'Could not cancel.',
      jobId: 'job-1',
    });

    void controller.cancel();
    await vi.advanceTimersByTimeAsync(0);

    expect(cancelJob).toHaveBeenCalledTimes(1);

    expect(cancelJob).toHaveBeenCalledWith('job-1');
    expect(controller.actionMessage()).toBe('Could not cancel.');
  });

  it('resumes an active background job after navigation', async () => {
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
      inputCount: 1,
      outputCount: 0,
      errorMessage: '',
    };
    (activity.activeJobForTool as Mock).mockReturnValue(task);

    expect(controller.resume()).toBe(true);
    await vi.advanceTimersByTimeAsync(0);

    expect(controller.activeJobId()).toBe('job-resumed');
    expect(controller.jobResult()?.status).toBe('running');
    expect(controller.isPolling()).toBe(true);
  });

  it('verifies a terminal job and marks verification unavailable without outputs', async () => {
    controller.jobResult.set(jobResult('success'));

    const report = await controller.verifyOutputs();
    expect(verifyJob).toHaveBeenCalledTimes(1);
    expect(verifyJob).toHaveBeenCalledWith('job-1');
    expect(report?.outputs.length).toBe(1);
    expect(controller.verification()?.outputs.length).toBe(1);
    expect(controller.verificationUnavailable()).toBe(false);

    verifyJob.mockResolvedValue({
      success: false,
      message: 'no outputs',
      outputs: [],
    } as VerificationReport);

    const missing = await controller.verifyOutputs();
    expect(missing).toBeNull();
    expect(controller.verification()).toBeNull();
    expect(controller.verificationUnavailable()).toBe(true);
  });

  it('verifies a settled job so the result card can render the report', async () => {
    controller.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    void controller.run();
    await vi.advanceTimersByTimeAsync(0);

    jobState.next(jobResult('success'));
    await vi.advanceTimersByTimeAsync(0);

    expect(verifyJob).toHaveBeenCalledTimes(1);

    expect(verifyJob).toHaveBeenCalledWith('job-1');
    expect(controller.verification()?.outputs.length).toBe(1);
    expect(controller.verificationLoading()).toBe(false);
  });

  it('lets a page override the intake copy and read inspected files', async () => {
    const inspected: FileInfo[][] = [];
    const custom = create({
      noticeText: (rejected) =>
        rejected.length > 0
          ? { tone: 'warning', text: `custom:${rejected.length}` }
          : null,
      onFilesInspected: (infos) => inspected.push(infos),
    });

    custom.onPathsSelected(['/tmp/notes.txt', '/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    expect(custom.notice()?.text).toBe('custom:1');
    expect(inspected.length).toBe(1);
    expect(inspected[0][0].path).toBe('/tmp/a.pdf');
  });

  it('lets a page skip output paths it renders as a folder summary', async () => {
    const grouped = create({
      collectOutputPaths: () => [],
    });

    grouped.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    inspectFiles.mockClear();
    void grouped.run();
    await vi.advanceTimersByTimeAsync(0);

    jobState.next(jobResult('success'));
    await vi.advanceTimersByTimeAsync(0);

    expect(inspectFiles).not.toHaveBeenCalled();
    expect(grouped.outputInfos()).toEqual({});
  });

  it('undoes a job and swaps the action to restore', async () => {
    controller.jobResult.set(jobResult('success'));

    const result = await controller.undo();
    expect(undoJob).toHaveBeenCalledTimes(1);
    expect(undoJob).toHaveBeenCalledWith('job-1');
    expect(result?.message).toBe('Moved to trash.');
    expect(controller.undoMode()).toBe('restore');
    expect(controller.undoMessage()).toBe('Moved to trash.');

    await controller.restore();
    expect(restoreJob).toHaveBeenCalledTimes(1);
    expect(restoreJob).toHaveBeenCalledWith('job-1');
    expect(controller.undoMode()).toBe('undo');
    expect(controller.undoMessage()).toBe('Restored.');
  });

  it('opens the picker and feeds the selection through intake', async () => {
    (wailsSpy.openMultipleFilesDialog as Mock).mockResolvedValue([
      '/tmp/a.pdf',
      '/tmp/b.pdf',
      '/tmp/notes.txt',
    ]);

    expect(controller.requestOpenFiles()).toBe(true);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.openMultipleFilesDialog).toHaveBeenCalledTimes(1);
    expect(controller.selectedPaths()).toEqual(['/tmp/a.pdf', '/tmp/b.pdf']);
    expect(controller.notice()?.text).toContain('pdfMerge.notice.rejectedOne');
    expect(planJob).toHaveBeenCalledTimes(1);
  });

  it('uses the one-file picker when the page accepts a single input', async () => {
    const single = create({ fileDialog: 'single' });
    (wailsSpy.openFileDialog as Mock).mockResolvedValue('/tmp/picked.pdf');

    expect(single.requestOpenFiles()).toBe(true);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.openFileDialog).toHaveBeenCalledTimes(1);
    expect(wailsSpy.openMultipleFilesDialog).not.toHaveBeenCalled();
    expect(single.selectedPaths()).toEqual(['/tmp/picked.pdf']);
  });

  it('does not run from the shortcut when the primary action is disabled', async () => {
    const blocked = create({ canRun: () => false });

    expect(blocked.requestRun()).toBe(false);
    await vi.advanceTimersByTimeAsync(0);
    expect(runJob).not.toHaveBeenCalled();

    expect(controller.requestRun()).toBe(true);
    await vi.advanceTimersByTimeAsync(0);
    expect(runJob).toHaveBeenCalledTimes(1);
    expect(runJob).toHaveBeenCalledWith(REQUEST);
  });

  it('routes Ctrl+Enter through the same run path as the button', async () => {
    const shortcuts = new ShortcutService();
    const page = create({ shortcuts });
    page.onPathsSelected(['/tmp/a.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    const event = new KeyboardEvent('keydown', {
      key: 'Enter',
      ctrlKey: true,
      cancelable: true,
    });

    expect(shortcuts.handlePageShortcut(event, document)).toBe(true);
    await vi.advanceTimersByTimeAsync(0);

    expect(runJob).toHaveBeenCalledTimes(1);

    expect(runJob).toHaveBeenCalledWith(REQUEST);
    expect(event.defaultPrevented).toBe(true);
  });

  it('registers as the active page and releases the slot on dispose', () => {
    const shortcuts = new ShortcutService();
    const first = create({ shortcuts });
    expect(shortcuts.activePageTarget()).toBe(first);

    const second = create({ shortcuts });
    expect(shortcuts.activePageTarget()).toBe(second);

    first.dispose();
    expect(shortcuts.activePageTarget()).toBe(second);

    second.dispose();
    expect(shortcuts.activePageTarget()).toBeNull();
  });

  it('treats Windows and UNC paths case-insensitively', () => {
    expect(toolPathKey('C:\\Docs\\A.pdf')).toBe('c:/docs/a.pdf');
    expect(toolPathKey('//Server/Share/A.pdf')).toBe('//server/share/a.pdf');
    expect(toolPathKey('/tmp/A.pdf')).toBe('/tmp/A.pdf');
  });
});
