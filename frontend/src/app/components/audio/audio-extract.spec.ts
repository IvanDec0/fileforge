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

import { AudioExtract } from './audio-extract';
import { I18nService } from '../../services/i18n.service';
import { PreferencesService } from '../../services/preferences.service';
import { clearToolStorage } from '../../../testing/tool-storage';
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

describe('AudioExtract', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<AudioExtract>;
  let component: AudioExtract;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const format = String(request.options['format'] ?? 'mp3');
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, `_audio.${format}`),
        outputKind: 'file',
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp',
      extension: name.split('.').pop() ?? '',
      sizeBytes: 2048,
      durationSeconds: 83,
      kind: 'audio',
      exists: true,
    };
  }

  function runningStatus(jobId: string): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: false,
      message: 'running',
      toolId: 'tool.audio.extract',
      status: 'running',
      progress: {
        current: 0,
        total: 1,
        stage: 'audio.extract',
        message: 'Extracting audio',
      },
      items: [],
      startedAt: 1,
    };
    return { success: true, message: 'running', found: true, result };
  }

  function terminalStatus(
    jobId: string,
    inputPath: string,
    outputPath: string,
  ): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: true,
      message: 'done',
      toolId: 'tool.audio.extract',
      status: 'success',
      progress: {
        current: 100,
        total: 100,
        stage: 'audio.extract',
        message: 'Finished',
      },
      items: [
        {
          inputPath,
          outputPath,
          outputs: [outputPath],
          success: true,
          message: 'Audio extraction successful',
        },
      ],
      startedAt: 1,
      endedAt: 2,
    };
    return { success: true, message: 'done', found: true, result };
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
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-default',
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
      imports: [AudioExtract],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(AudioExtract);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the five manifest formats in the option form', () => {
    const element = fixture.nativeElement as HTMLElement;
    const options = Array.from(
      element.querySelectorAll('#audio-tool-format option'),
    ).map((option) => (option as HTMLOptionElement).value);

    expect(options).toEqual(['mp3', 'm4a', 'opus', 'wav', 'flac']);
    expect(
      (element.querySelector('#audio-tool-format') as HTMLSelectElement).value,
    ).toBe('mp3');
    expect(
      (element.querySelector('#audio-tool-bitrate') as HTMLSelectElement).value,
    ).toBe('');
  });

  it('plans with the manifest defaults', async () => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.audio.extract');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/clip.mp4']);
    expect(request.options['format']).toBe('mp3');
    expect('bitrateKbps' in request.options).toBe(false);
    expect('startTime' in request.options).toBe(false);
    expect('endTime' in request.options).toBe(false);
    expect(component.plan()?.outputs[0].outputPath).toBe('/tmp/clip_audio.mp3');
    expect(component.primaryLabel()).toBe('Extract audio from 1 file');
    expect(component.canRun()).toBe(true);
  });

  it('sends the range only when the fields are filled', async () => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    await vi.advanceTimersByTimeAsync(0);

    component.onRangeStartInput(changeEvent('0:30'));
    component.onRangeEndInput(changeEvent('1:00'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['startTime']).toBe(30);
    expect(request.options['endTime']).toBe(60);
    expect(component.rangeError()).toBe('');
    expect(component.canRun()).toBe(true);

    component.onRangeStartInput(changeEvent(''));
    component.onRangeEndInput(changeEvent(''));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const cleared = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect('startTime' in cleared.options).toBe(false);
    expect('endTime' in cleared.options).toBe(false);
  });

  it('blocks the run when the end is not after the start', async () => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.plan()).not.toBeNull();

    component.onRangeStartInput(changeEvent('10'));
    component.onRangeEndInput(changeEvent('5'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.rangeError()).toContain('after the start');
    expect(component.rangeValid()).toBe(false);
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
  });

  it('sends a chosen lossy format and bitrate', async () => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    await vi.advanceTimersByTimeAsync(0);

    component.onFormatChange(changeEvent('m4a'));
    component.onBitrateChange(changeEvent('320'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['format']).toBe('m4a');
    expect(request.options['bitrateKbps']).toBe(320);
    expect(component.outputBadge()).toBe('M4A · 320 kbps');
  });

  it('disables bitrate for a lossless format and states the warning', async () => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    await vi.advanceTimersByTimeAsync(0);

    component.onBitrateChange(changeEvent('192'));
    component.onFormatChange(changeEvent('wav'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['format']).toBe('wav');
    expect('bitrateKbps' in request.options).toBe(false);
    expect(component.bitrateKbps()).toBeNull();
    expect(component.outputBadge()).toBe('WAV · Lossless');
    expect(component.losslessWarning()).toContain('WAV');

    detectChanges(fixture);
    const element = fixture.nativeElement as HTMLElement;
    expect(
      (element.querySelector('#audio-tool-bitrate') as HTMLSelectElement)
        .disabled,
    ).toBe(true);
    expect(element.querySelector('.lossless-warning')?.textContent).toContain(
      'because the format is lossless',
    );
  });

  it('stores the accepted options and renders the terminal job', async () => {
    const inputPath = '/tmp/in/clip.mp4';
    const outputPath = '/tmp/in/clip_audio.mp3';

    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-2',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('job-2', inputPath, outputPath),
    );

    component.onPathsSelected([inputPath]);
    await vi.advanceTimersByTimeAsync(0);

    component.onFormatChange(changeEvent('flac'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    const stored = TestBed.inject(PreferencesService).readToolOptions(
      'tool.audio.extract',
      1,
      ['format', 'bitrateKbps'],
    );
    expect(stored).toEqual({ format: 'flac', bitrateKbps: null });

    expect(component.terminalJob()?.status).toBe('success');
    detectChanges(fixture);
    expect(fixture.nativeElement.textContent).toContain('1 file extracted');
  });

  it('rejects unsupported files with the shared notice', async () => {
    component.onPathsSelected(['/tmp/notes.txt']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual([]);
    expect(component.notice()?.text).toBe(
      "1 file wasn't added. TXT isn't supported.",
    );
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Extraer',
    );
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir archivos');
  });
});
