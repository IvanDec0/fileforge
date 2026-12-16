import { describe, expect, it, type Mock, vi } from 'vitest';
import { Subject } from 'rxjs';

import { flushMicrotasks } from '../../testing/flush';

import { observeJob, observeRecipe } from './job-stream';
import {
  JobProgressEvent,
  JobResult,
  JobStatusResponse,
  RecipeProgressEvent,
  RecipeResult,
  RecipeStatusResponse,
  Wails,
} from '../services/wails';

function jobResult(jobId: string, status: JobResult['status']): JobResult {
  return {
    jobId,
    success: status === 'success',
    message: status,
    toolId: 'tool.pdf.merge',
    status,
    progress: { current: 1, total: 2, stage: status, message: status },
    items: [],
    startedAt: 1,
    endedAt: status === 'running' ? undefined : 2,
  };
}

function jobStatus(result: JobResult): JobStatusResponse {
  return { success: true, found: true, message: result.status, result };
}

function recipeResult(
  jobId: string,
  status: RecipeResult['status'],
): RecipeResult {
  return {
    jobId,
    recipeId: 'recipe.email_pdf',
    status,
    message: status,
    currentStep: 1,
    totalSteps: 2,
    steps: [],
    outputs: [],
    startedAt: 1,
    endedAt: status === 'running' ? undefined : 2,
  };
}

function recipeStatus(result: RecipeResult): RecipeStatusResponse {
  return { success: true, found: true, message: result.status, result };
}

interface FakeWails {
  wails: Wails;
  progress: Subject<JobProgressEvent>;
  state: Subject<JobResult>;
  recipeProgress: Subject<RecipeProgressEvent>;
  recipeState: Subject<RecipeResult>;
  getJobStatus: Mock;
  getRecipeStatus: Mock;
}

function fakeWails(): FakeWails {
  const progress = new Subject<JobProgressEvent>();
  const state = new Subject<JobResult>();
  const recipeProgress = new Subject<RecipeProgressEvent>();
  const recipeState = new Subject<RecipeResult>();
  const getJobStatus = vi.fn().mockName('getJobStatus');
  const getRecipeStatus = vi.fn().mockName('getRecipeStatus');

  const wails = {
    jobProgress$: progress.asObservable(),
    jobState$: state.asObservable(),
    recipeProgress$: recipeProgress.asObservable(),
    recipeState$: recipeState.asObservable(),
    getJobStatus,
    getRecipeStatus,
  } as unknown as Wails;

  return {
    wails,
    progress,
    state,
    recipeProgress,
    recipeState,
    getJobStatus,
    getRecipeStatus,
  };
}

describe('observeJob', () => {
  it('forwards progress and state events for the observed job only', () => {
    const fake = fakeWails();
    fake.getJobStatus.mockResolvedValue(
      jobStatus(jobResult('job-1', 'running')),
    );
    const progress = vi.fn().mockName('onProgress');
    const state = vi.fn().mockName('onState');

    observeJob(fake.wails, 'job-1', { onProgress: progress, onState: state });

    fake.progress.next({
      jobId: 'job-2',
      toolId: 'tool.pdf.merge',
      status: 'running',
      progress: { current: 1, total: 2, stage: 'other', message: 'other' },
    });
    fake.state.next(jobResult('job-2', 'success'));

    expect(progress).not.toHaveBeenCalled();
    expect(state).not.toHaveBeenCalled();

    fake.progress.next({
      jobId: 'job-1',
      toolId: 'tool.pdf.merge',
      status: 'running',
      progress: { current: 1, total: 2, stage: 'merge', message: 'merging' },
    });
    fake.state.next(jobResult('job-1', 'success'));

    expect(progress).toHaveBeenCalledTimes(1);
    expect(vi.mocked(progress).mock.lastCall![0].progress.stage).toBe('merge');
    expect(state).toHaveBeenCalledWith(jobResult('job-1', 'success'));
  });

  it('seeds the current snapshot with one status fetch', async () => {
    const fake = fakeWails();
    const seeded = jobResult('job-1', 'running');
    fake.getJobStatus.mockResolvedValue(jobStatus(seeded));
    const state = vi.fn().mockName('onState');

    observeJob(fake.wails, 'job-1', { onState: state });
    await flushMicrotasks();

    expect(fake.getJobStatus).toHaveBeenCalledTimes(1);

    expect(fake.getJobStatus).toHaveBeenCalledWith('job-1');
    expect(state).toHaveBeenCalledTimes(1);
    expect(state).toHaveBeenCalledWith(seeded);
  });

  it('reports a missing job through onMissing', async () => {
    const fake = fakeWails();
    const response: JobStatusResponse = {
      success: false,
      found: false,
      message: 'job not found',
    };
    fake.getJobStatus.mockResolvedValue(response);
    const missing = vi.fn().mockName('onMissing');

    observeJob(fake.wails, 'job-missing', { onMissing: missing });
    await flushMicrotasks();

    expect(missing).toHaveBeenCalledTimes(1);

    expect(missing).toHaveBeenCalledWith(response);
  });

  it('keeps a newer state event when the seed resolves late', async () => {
    const fake = fakeWails();
    let resolveSeed: (value: JobStatusResponse) => void = () => undefined;
    fake.getJobStatus.mockReturnValue(
      new Promise<JobStatusResponse>((resolve) => {
        resolveSeed = resolve;
      }),
    );
    const state = vi.fn().mockName('onState');

    observeJob(fake.wails, 'job-1', { onState: state });

    const terminal = jobResult('job-1', 'success');
    fake.state.next(terminal);
    expect(state).toHaveBeenCalledTimes(1);
    expect(state).toHaveBeenCalledWith(terminal);

    resolveSeed(jobStatus(jobResult('job-1', 'running')));
    await flushMicrotasks();

    expect(state).toHaveBeenCalledTimes(1);
  });

  it('still seeds when the replayed state event is not terminal', async () => {
    const fake = fakeWails();
    const seeded = jobResult('job-1', 'running');
    fake.getJobStatus.mockResolvedValue(jobStatus(seeded));
    const state = vi.fn().mockName('onState');

    observeJob(fake.wails, 'job-1', { onState: state });
    fake.state.next(jobResult('job-1', 'queued'));
    await flushMicrotasks();

    expect(state).toHaveBeenCalledTimes(2);
    expect(vi.mocked(state).mock.lastCall![0]).toBe(seeded);
  });

  it('stops forwarding once the subscription is closed', async () => {
    const fake = fakeWails();
    fake.getJobStatus.mockResolvedValue(
      jobStatus(jobResult('job-1', 'running')),
    );
    const progress = vi.fn().mockName('onProgress');

    const subscription = observeJob(fake.wails, 'job-1', {
      onProgress: progress,
    });
    subscription.unsubscribe();

    fake.progress.next({
      jobId: 'job-1',
      toolId: 'tool.pdf.merge',
      status: 'running',
      progress: { current: 1, total: 2, stage: 'merge', message: 'merging' },
    });
    await flushMicrotasks();

    expect(progress).not.toHaveBeenCalled();
  });
});

describe('observeRecipe', () => {
  it('filters recipe events and seeds the run snapshot', async () => {
    const fake = fakeWails();
    const seeded = recipeResult('recipe-job-1', 'running');
    fake.getRecipeStatus.mockResolvedValue(recipeStatus(seeded));
    const progress = vi.fn().mockName('onProgress');
    const state = vi.fn().mockName('onState');

    observeRecipe(fake.wails, 'recipe-job-1', {
      onProgress: progress,
      onState: state,
    });
    await flushMicrotasks();

    expect(fake.getRecipeStatus).toHaveBeenCalledTimes(1);

    expect(fake.getRecipeStatus).toHaveBeenCalledWith('recipe-job-1');
    expect(state).toHaveBeenCalledTimes(1);
    expect(state).toHaveBeenCalledWith(seeded);

    fake.recipeProgress.next({
      jobId: 'other-job',
      recipeId: 'recipe.email_pdf',
      status: 'running',
      currentStep: 1,
      totalSteps: 2,
      stepName: 'other',
      stage: 'running',
      message: 'other',
      percent: 10,
    });
    expect(progress).not.toHaveBeenCalled();

    const event: RecipeProgressEvent = {
      jobId: 'recipe-job-1',
      recipeId: 'recipe.email_pdf',
      status: 'running',
      currentStep: 1,
      totalSteps: 2,
      stepName: 'Optimize',
      stage: 'running',
      message: 'Optimizing',
      percent: 50,
    };
    fake.recipeProgress.next(event);
    expect(progress).toHaveBeenCalledTimes(1);
    expect(progress).toHaveBeenCalledWith(event);

    const terminal = recipeResult('recipe-job-1', 'success');
    fake.recipeState.next(terminal);
    expect(state).toHaveBeenCalledWith(terminal);
  });

  it('reports a missing run through onMissing', async () => {
    const fake = fakeWails();
    const response: RecipeStatusResponse = {
      success: false,
      found: false,
      message: 'recipe run not found',
    };
    fake.getRecipeStatus.mockResolvedValue(response);
    const missing = vi.fn().mockName('onMissing');

    observeRecipe(fake.wails, 'recipe-job-1', { onMissing: missing });
    await flushMicrotasks();

    expect(missing).toHaveBeenCalledTimes(1);

    expect(missing).toHaveBeenCalledWith(response);
  });
});
