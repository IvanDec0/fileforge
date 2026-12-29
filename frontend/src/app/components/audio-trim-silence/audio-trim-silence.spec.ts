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

import { AudioTrimSilence } from './audio-trim-silence';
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

describe('AudioTrimSilence', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<AudioTrimSilence>;
  let component: AudioTrimSilence;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/(\.[^./\\]+)$/, '_trimmed$1'),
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
      name: path.split(/[\\/]/).pop() ?? path,
      directory: '/tmp',
      extension: 'wav',
      sizeBytes: 4096,
      durationSeconds: 60,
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
      imports: [AudioTrimSilence],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(AudioTrimSilence);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('plans with the documented silence defaults', async () => {
    const element = fixture.nativeElement as HTMLElement;
    expect(
      (element.querySelector('#audio-trim-threshold') as HTMLInputElement)
        .value,
    ).toBe('-50');
    expect(
      (element.querySelector('#audio-trim-min-silence') as HTMLInputElement)
        .value,
    ).toBe('0.5');
    expect(
      (element.querySelector('#audio-trim-padding') as HTMLInputElement).value,
    ).toBe('0.1');

    component.onPathsSelected(['/tmp/talk.wav']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.audio.trim_silence');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      thresholdDb: -50,
      minSilenceSeconds: 0.5,
      paddingSeconds: 0.1,
    });
    expect(component.outputBadge()).toBe('-50 dB · 0.5 s min · 0.1 s pad');
    expect(component.primaryLabel()).toBe('Trim silence from 1 audio file');
  });

  it('sends updated threshold, minimum silence and padding', async () => {
    component.onPathsSelected(['/tmp/talk.wav']);
    await vi.advanceTimersByTimeAsync(0);

    component.onThresholdInput(changeEvent('-40'));
    component.onMinSilenceInput(changeEvent('0.8'));
    component.onPaddingInput(changeEvent('0.25'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      thresholdDb: -40,
      minSilenceSeconds: 0.8,
      paddingSeconds: 0.25,
    });
    expect(component.optionError()).toBe('');
  });

  it('blocks the run and clears the plan for an invalid numeric field', async () => {
    component.onPathsSelected(['/tmp/talk.wav']);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.plan()).not.toBeNull();

    component.onThresholdInput(changeEvent('-10'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.optionError()).toContain('allowed ranges');
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();

    component.onPaddingInput(changeEvent('3'));
    expect(component.optionError()).not.toBe('');
  });

  it('shows the plan no_silence_removed warning', async () => {
    vi.mocked(wailsSpy.planJob).mockImplementation((request: JobRequest) =>
      Promise.resolve({
        ...planResponse(request),
        warnings: [
          'no_silence_removed: talk.wav has no removable silence; it will be re-encoded unchanged.',
        ],
      }),
    );
    component.onPathsSelected(['/tmp/talk.wav']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(
      (fixture.nativeElement as HTMLElement).textContent,
    ).toContain('no_silence_removed');
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Recortar',
    );
    expect(element.textContent).toContain('Umbral de silencio');
  });
});
