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

import { AudioMerge } from './audio-merge';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobProgressEvent,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('AudioMerge', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<AudioMerge>;
  let component: AudioMerge;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const first = request.inputPaths[0] ?? '/tmp/audio.wav';
    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath: request.inputPaths.join(','),
          outputPath: first.replace(/(\.[^./\\]+)$/, '_merged$1'),
          outputKind: 'file',
          outputCount: 1,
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
      name: path.split(/[\\/]/).pop() ?? path,
      directory: '/tmp',
      extension: 'wav',
      sizeBytes: 4096,
      durationSeconds: 30,
      kind: 'audio',
      exists: true,
    };
  }

  function changeEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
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

    jobProgressSubject = new Subject<JobProgressEvent>();
    (
      wailsSpy as unknown as { jobProgress$: unknown }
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
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue({
      success: true,
      message: 'missing',
      found: false,
    });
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
      imports: [AudioMerge],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(AudioMerge);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('requires two files and sends a single-job request in queue order', async () => {
    component.onPathsSelected(['/tmp/first.wav']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.canRun()).toBe(false);
    expect(component.primaryLabel()).toBe('Merge audio');
    expect(component.actionHelper()).toBe('Add one more audio file to merge.');
    expect(wailsSpy.planJob).not.toHaveBeenCalled();

    component.onPathsSelected(['/tmp/second.mp3']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.audio.merge');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/first.wav', '/tmp/second.mp3']);
    expect(request.options).toEqual({
      mode: 'concat',
      fadeInSeconds: 0,
      fadeOutSeconds: 0,
    });
    expect(component.canRun()).toBe(true);
    expect(component.outputBadge()).toBe('Concatenate in order · 2 files');
    expect(component.primaryLabel()).toBe('Merge 2 audio files');
  });

  it('preserves the reordered queue when planning', async () => {
    component.onPathsSelected(['/tmp/first.wav', '/tmp/second.wav']);
    await vi.advanceTimersByTimeAsync(0);

    component.moveDown('/tmp/first.wav');
    await vi.advanceTimersByTimeAsync(0);

    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.inputPaths).toEqual(['/tmp/second.wav', '/tmp/first.wav']);

    component.onReorder({ path: '/tmp/first.wav', to: 0 });
    await vi.advanceTimersByTimeAsync(0);

    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.inputPaths).toEqual(['/tmp/first.wav', '/tmp/second.wav']);
  });

  it('sends mix mode and fade durations', async () => {
    component.onPathsSelected(['/tmp/first.wav', '/tmp/second.wav']);
    await vi.advanceTimersByTimeAsync(0);

    component.onModeChange(changeEvent('mix'));
    component.onFadeInInput(changeEvent('0.5'));
    component.onFadeOutInput(changeEvent('1.5'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      mode: 'mix',
      fadeInSeconds: 0.5,
      fadeOutSeconds: 1.5,
    });
    expect(component.outputBadge()).toBe('Mix / overlay · 2 files');
  });

  it('blocks the run and clears the plan for invalid fades', async () => {
    component.onPathsSelected(['/tmp/first.wav', '/tmp/second.wav']);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.plan()).not.toBeNull();

    component.onFadeOutInput(changeEvent('61'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.fadeError()).toContain('0');
    expect(component.fadeError()).toContain('60');
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();

    component.onFadeInInput(changeEvent(''));
    expect(component.fadeError()).not.toBe('');
  });

  it('renders the reorderable queue and page copy in Spanish', async () => {
    component.onPathsSelected(['/tmp/first.wav', '/tmp/second.wav']);
    await vi.advanceTimersByTimeAsync(0);

    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Unir',
    );
    expect(element.textContent).toContain('Modo de unión');
    expect(element.querySelector('#audio-merge-mode')).not.toBeNull();
    expect(element.querySelectorAll('.file-queue-row').length).toBe(2);
  });
});
