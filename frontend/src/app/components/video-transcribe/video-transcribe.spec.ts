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
import { provideRouter } from '@angular/router';
import { EMPTY, Subject } from 'rxjs';

import { VideoTranscribe } from './video-transcribe';
import { I18nService } from '../../services/i18n.service';
import {
  PREFERENCES_STORAGE_KEY,
  TOOL_OPTIONS_STORAGE_PREFIX,
  toolOptionsStorageKey,
} from '../../services/preferences.service';
import { LAST_REQUEST_STORAGE_PREFIX } from '../../services/last-request.service';
import {
  FileInfo,
  JobProgress,
  JobRequest,
  JobResultItem,
  JobResult,
  JobStatusResponse,
  PlanJobResponse,
  TranscriptionCapabilitiesResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('VideoTranscribe', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<VideoTranscribe>;
  let component: VideoTranscribe;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function capabilities(
    overrides: Partial<TranscriptionCapabilitiesResponse> = {},
  ): TranscriptionCapabilitiesResponse {
    return {
      success: true,
      message: 'Local transcription is available.',
      available: true,
      whisperPath: '/home/user/.local/share/fileforge/whisper/whisper-cli',
      whisperPresent: true,
      modelPath: '/home/user/.local/share/fileforge/models/ggml-base.bin',
      modelPresent: true,
      modelName: 'ggml-base',
      modelSizeBytes: 142 * 1024 * 1024,
      languages: ['auto', 'en', 'es', 'fr', 'ja'],
      defaultLanguage: 'auto',
      ...overrides,
    };
  }

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split(/[\\/]/).pop() ?? path,
      directory: '/tmp/in',
      extension: 'mp4',
      sizeBytes: 2 * 1024 * 1024,
      kind: 'video',
      durationSeconds: 65,
      exists: true,
    };
  }

  function firstDir(path: string): string {
    const index = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'));
    return index > 0 ? path.slice(0, index) : '';
  }

  function fileStem(path: string): string {
    const name = path.split(/[\\/]/).pop() ?? 'media';
    return name.replace(/\.[^.]+$/, '');
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const formats = Array.isArray(request.options['formats'])
      ? (request.options['formats'] as string[])
      : [];
    const outputs = request.inputPaths.flatMap((inputPath) => {
      const dir = request.outputDir || firstDir(inputPath);
      const stem = fileStem(inputPath);
      return formats.map((format) => ({
        inputPath,
        outputPath: dir ? `${dir}/${stem}.${format}` : `${stem}.${format}`,
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      }));
    });

    return {
      success: true,
      message: 'Ready to transcribe 1 file.',
      outputs,
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function status(
    jobId: string,
    jobStatus: JobResult['status'],
    items: JobResultItem[],
    progress: Partial<JobProgress> = {},
  ): JobStatusResponse {
    return {
      success: true,
      message: jobStatus,
      found: true,
      result: {
        jobId,
        success: jobStatus === 'success',
        message: jobStatus,
        toolId: 'tool.video.transcribe',
        status: jobStatus,
        progress: {
          current: items.length,
          total: items.length || 1,
          stage: jobStatus,
          message: jobStatus,
          ...progress,
        },
        items,
        startedAt: 1,
        endedAt: jobStatus === 'running' ? undefined : 2,
      },
    };
  }

  /** Creates the page with the given capabilities and renders the first frame. */
  function create(
    caps: TranscriptionCapabilitiesResponse = capabilities(),
  ): void {
    wailsSpy.getTranscriptionCapabilities.mockResolvedValue(caps);
    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(VideoTranscribe);
    component = fixture.componentInstance;
    detectChanges(fixture);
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
      toolOptionsStorageKey('tool.video.transcribe'),
      JSON.stringify({ schemaVersion: 1, values }),
    );
  }

  function storedOptions(): Record<string, unknown> {
    return JSON.parse(
      localStorage.getItem(toolOptionsStorageKey('tool.video.transcribe')) ??
        '{}',
    );
  }

  beforeEach(async () => {
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
    clearToolStorage();
    wailsSpy = {
      getTranscriptionCapabilities: vi
        .fn()
        .mockName('Wails.getTranscriptionCapabilities'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
      planJob: vi.fn().mockName('Wails.planJob'),
      runJob: vi.fn().mockName('Wails.runJob'),
      getJobStatus: vi.fn().mockName('Wails.getJobStatus'),
      cancelJob: vi.fn().mockName('Wails.cancelJob'),
      openDirectoryDialog: vi.fn().mockName('Wails.openDirectoryDialog'),
      openMultipleFilesDialog: vi
        .fn()
        .mockName('Wails.openMultipleFilesDialog'),
      openPath: vi.fn().mockName('Wails.openPath'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
    } as unknown as MockedObject<Wails>;
    (
      wailsSpy as unknown as {
        jobProgress$: unknown;
      }
    ).jobProgress$ = EMPTY;
    jobStateSubject = new Subject<JobResult>();
    (
      wailsSpy as unknown as {
        jobState$: unknown;
      }
    ).jobState$ = jobStateSubject.asObservable();

    wailsSpy.getTranscriptionCapabilities.mockResolvedValue(capabilities());
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map(fileInfo),
      }),
    );
    wailsSpy.planJob.mockImplementation((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'transcribe-job-1',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockImplementation((jobId: string) =>
      Promise.resolve(status(jobId, 'running', [])),
    );
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancel requested',
      jobId: 'transcribe-job-1',
    });
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    wailsSpy.openPath.mockResolvedValue({ success: true, message: '' });
    wailsSpy.revealInFolder.mockResolvedValue({ success: true, message: '' });

    await TestBed.configureTestingModule({
      imports: [VideoTranscribe],
      providers: [provideRouter([]), { provide: Wails, useValue: wailsSpy }],
    }).compileComponents();
  });

  afterEach(() => {
    fixture?.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
    clearToolStorage();
  });

  it('loads capabilities, applies the default language and renders the page', async () => {
    create(capabilities({ defaultLanguage: 'en' }));
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.getTranscriptionCapabilities).toHaveBeenCalledWith('', '');
    expect(component.transcribeAvailable()).toBe(true);
    expect(component.transcriptionBlocked()).toBe(false);
    expect(component.language()).toBe('en');
    expect(component.formats()).toEqual(['srt', 'vtt', 'txt']);
    expect(component.modelSummary()).toBe(
      'Whisper ready · ggml-base · 142 MB · 4 languages',
    );

    const select = query<HTMLSelectElement>('#video-transcribe-language');
    expect(select).not.toBeNull();
    expect(select?.value).toBe('en');
    expect(
      Array.from(select?.options ?? []).map((option) => option.value),
    ).toEqual(['auto', 'en', 'es', 'fr', 'ja']);
    expect(
      Array.from(select?.options ?? []).map((option) =>
        option.textContent?.trim(),
      ),
    ).toEqual(['Auto', 'English', 'Spanish', 'French', 'Japanese']);

    expect(
      (
        query<HTMLInputElement>(
          '#video-transcribe-format-srt',
        ) as HTMLInputElement
      ).checked,
    ).toBe(true);
    expect(
      (
        query<HTMLInputElement>(
          '#video-transcribe-format-vtt',
        ) as HTMLInputElement
      ).checked,
    ).toBe(true);
    expect(
      (
        query<HTMLInputElement>(
          '#video-transcribe-format-txt',
        ) as HTMLInputElement
      ).checked,
    ).toBe(true);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Video Transcribe');
    expect(text).toContain('Drop video or audio here');
    expect(text).toContain('Whisper ready');
    expect(text).toContain(
      'Whisper runs locally. Long files take longer on CPU.',
    );
    expect(text).not.toContain('Local transcription is unavailable.');
    expect(component.actionHelper()).toBe(
      'Add at least one video or audio file.',
    );
  });

  it('shows install guidance, a Settings link and blocks the run when Whisper is unavailable', async () => {
    create(
      capabilities({
        message:
          'Local transcription is unavailable: whisper-cli was not found.',
        available: false,
        whisperPresent: false,
        modelPresent: false,
        modelName: '',
        modelSizeBytes: 0,
        defaultLanguage: '',
      }),
    );
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.transcribeAvailable()).toBe(false);
    expect(component.transcriptionBlocked()).toBe(true);
    expect(component.modelSummary()).toBe('');

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Local transcription is unavailable.');
    expect(text).toContain(
      '/home/user/.local/share/fileforge/whisper/whisper-cli',
    );
    expect(text).toContain(
      '/home/user/.local/share/fileforge/models/ggml-base.bin',
    );
    expect(text).toContain(
      'Install the whisper.cpp binary and a Whisper model, then choose the paths in Settings.',
    );

    const link = query<HTMLAnchorElement>('.banner-link');
    expect(link?.textContent).toContain('Choose paths in Settings');
    expect(link?.getAttribute('href')).toBe('/settings');

    component.onPathsSelected(['/tmp/in/talk.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe(
      'Local transcription is unavailable on this machine.',
    );
    expect(query<HTMLButtonElement>('.action-primary')?.disabled).toBe(true);
    expect(wailsSpy.planJob).not.toHaveBeenCalled();

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('plans with the chosen language, formats and saved whisper paths', async () => {
    localStorage.setItem(
      PREFERENCES_STORAGE_KEY,
      JSON.stringify({
        defaultOutputDir: '/tmp/default',
        whisperPath: '/opt/whisper-cli',
        whisperModelPath: '/models/ggml-base.bin',
      }),
    );

    create(capabilities({ defaultLanguage: 'auto' }));
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/talk.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.video.transcribe');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/in/talk.mp4']);
    expect(request.outputDir).toBe('/tmp/default');
    expect(request.options).toEqual({
      language: 'auto',
      formats: ['srt', 'vtt', 'txt'],
      whisperPath: '/opt/whisper-cli',
      modelPath: '/models/ggml-base.bin',
    });
    expect(
      component.plan()?.outputs.map((output) => output.outputPath),
    ).toEqual([
      '/tmp/default/talk.srt',
      '/tmp/default/talk.vtt',
      '/tmp/default/talk.txt',
    ]);
    expect(component.primaryLabel()).toBe('Transcribe 1 file');

    component.onLanguageChange({ target: { value: 'fr' } } as unknown as Event);
    component.onFormatToggle('txt', {
      target: { checked: false },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      language: 'fr',
      formats: ['srt', 'vtt'],
      whisperPath: '/opt/whisper-cli',
      modelPath: '/models/ggml-base.bin',
    });
    expect(
      component.plan()?.outputs.map((output) => output.outputPath),
    ).toEqual(['/tmp/default/talk.srt', '/tmp/default/talk.vtt']);
  });

  it('uses batch mode for several files and rejects non-media drops', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected([
      '/tmp/in/a.mp4',
      '/tmp/in/b.mp3',
      '/tmp/in/notes.txt',
    ]);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.mode).toBe('batch');
    expect(request.inputPaths).toEqual(['/tmp/in/a.mp4', '/tmp/in/b.mp3']);
    expect(component.notice()?.text).toContain("isn't a video or audio file");
    expect(component.primaryLabel()).toBe('Transcribe 2 files');
    expect(component.plan()?.outputs.length).toBe(6);
  });

  it('blocks the run when no output format is selected', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/talk.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    for (const id of ['srt', 'vtt', 'txt']) {
      component.onFormatToggle(id, {
        target: { checked: false },
      } as unknown as Event);
    }
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.formats()).toEqual([]);
    expect(component.formatsMissing()).toBe(true);
    expect(component.canRun()).toBe(false);
    expect(component.actionHelper()).toBe('Choose at least one output format.');
    expect(fixture.nativeElement.textContent).toContain(
      'Choose at least one output format.',
    );

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('runs, observes to terminal and shows the transcript summary and result', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.getJobStatus.mockResolvedValue(
      status('transcribe-job-1', 'running', [], {
        stage: 'transcribe',
        current: 40,
        total: 100,
        message: 'Transcribing audio with Whisper…',
      }),
    );
    const completed = status('transcribe-job-1', 'success', [
      {
        inputPath: '/tmp/in/talk.mp4',
        outputPath: '/tmp/in/talk.srt',
        outputs: ['/tmp/in/talk.srt', '/tmp/in/talk.vtt', '/tmp/in/talk.txt'],
        outputCount: 3,
        success: true,
        message: 'Transcribed: 8 segments, 412 characters.',
      },
    ]);

    component.onPathsSelected(['/tmp/in/talk.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    expect(component.activeJobId()).toBe('transcribe-job-1');
    expect(component.isPolling()).toBe(true);
    expect(component.primaryLabel()).toBe('Transcribing…');
    expect(fixture.nativeElement.textContent).toContain(
      'Transcribing audio with Whisper…',
    );

    jobStateSubject.next(completed.result!);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.terminalJob()?.status).toBe('success');
    expect(component.transcriptSummary()?.tone).toBe('success');
    expect(component.transcriptSummary()?.text).toBe(
      'Transcribed: 8 segments, 412 characters.',
    );

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Transcribed: 8 segments, 412 characters.');
    expect(text).toContain('1 file transcribed');
    expect(query('app-result-card')).not.toBeNull();
    expect(text).toContain('talk.srt');
    expect(text).toContain('talk.vtt');
    expect(text).toContain('talk.txt');

    const inspectedPaths = vi
      .mocked(wailsSpy.inspectFiles)
      .mock.calls.map((args) => args[0] as string[]);
    expect(
      inspectedPaths.some(
        (paths) =>
          paths.includes('/tmp/in/talk.srt') &&
          paths.includes('/tmp/in/talk.vtt') &&
          paths.includes('/tmp/in/talk.txt'),
      ),
    ).toBe(true);

    (query<HTMLButtonElement>('.result-open') as HTMLButtonElement).click();
    expect(wailsSpy.openPath).toHaveBeenCalledWith('/tmp/in/talk.srt');
  });

  it('uses the warning tone when no speech was recognized', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.getJobStatus.mockResolvedValue(
      status('transcribe-job-1', 'success', [
        {
          inputPath: '/tmp/in/silent.mp4',
          outputPath: '/tmp/in/silent.srt',
          outputs: [
            '/tmp/in/silent.srt',
            '/tmp/in/silent.vtt',
            '/tmp/in/silent.txt',
          ],
          outputCount: 3,
          success: true,
          message:
            'Transcribed: 0 segments, 0 characters. No speech was recognized.',
        },
      ]),
    );

    component.onPathsSelected(['/tmp/in/silent.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.transcriptSummary()?.tone).toBe('warning');
    const summary = query<HTMLElement>('.transcript-summary');
    expect(summary?.classList.contains('banner-warning')).toBe(true);
    expect(summary?.classList.contains('banner-success')).toBe(false);
  });

  it('cancels the running job', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/talk.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.isPolling()).toBe(true);

    void component.cancel();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.cancelJob).toHaveBeenCalledWith('transcribe-job-1');

    component.reset();
    await vi.advanceTimersByTimeAsync(0);
    expect(component.isPolling()).toBe(false);
  });

  it('uses the chosen output folder in the plan', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');

    component.onPathsSelected(['/tmp/in/talk.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('/tmp/out');
    expect(component.destinationLabel()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);
    expect(vi.mocked(wailsSpy.planJob).mock.lastCall![0].outputDir).toBe(
      '/tmp/out',
    );
    expect(component.plan()?.outputs[0].outputPath).toBe('/tmp/out/talk.srt');

    component.useDefaultOutputFolder();
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.outputDir()).toBe('');
    expect(vi.mocked(wailsSpy.planJob).mock.lastCall![0].outputDir).toBe('');
  });

  it('seeds the destination from the saved preferences', async () => {
    localStorage.setItem(
      PREFERENCES_STORAGE_KEY,
      JSON.stringify({
        defaultOutputDir: '/tmp/default',
        whisperPath: '',
        whisperModelPath: '',
      }),
    );

    create();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.outputDir()).toBe('/tmp/default');
    expect(component.destinationLabel()).toBe('/tmp/default');
  });

  it('renders the page copy in Spanish', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const title = element.querySelector('.page-title')?.textContent ?? '';
    expect(title).toContain('Transcribir');
    expect(title).toContain('video');

    expect(
      element.querySelector('#video-transcribe-language option[value="en"]')
        ?.textContent,
    ).toContain('Inglés');
    expect(
      element.querySelector('#video-transcribe-language option[value="fr"]')
        ?.textContent,
    ).toContain('Francés');
    expect(
      element.querySelector('.toolbar .btn-secondary')?.textContent,
    ).toContain('Elegir archivos');
  });

  it('restores the remembered options on init', async () => {
    seedOptions({ language: 'es', formats: ['txt'] });

    create();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.language()).toBe('es');
    expect(component.formats()).toEqual(['txt']);
  });

  it('restores a remembered language from the expanded Whisper list', async () => {
    seedOptions({ language: 'fr', formats: ['txt'] });

    create();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.language()).toBe('fr');
    expect(component.formats()).toEqual(['txt']);
  });

  it('falls back gracefully when a remembered language is not offered', async () => {
    seedOptions({ language: 'xx', formats: ['txt'] });

    create();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.language()).toBe('auto');
    expect(component.formats()).toEqual(['txt']);
  });

  it('saves the options and the submitted request after a successful run', async () => {
    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onLanguageChange({ target: { value: 'es' } } as unknown as Event);
    component.onFormatToggle('vtt', {
      target: { checked: false },
    } as unknown as Event);
    component.onFormatToggle('txt', {
      target: { checked: false },
    } as unknown as Event);
    component.onPathsSelected(['/tmp/in/talk.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(storedOptions()).toEqual({
      schemaVersion: 1,
      values: { language: 'es', formats: ['srt'] },
    });

    const request = JSON.parse(
      localStorage.getItem(
        `${LAST_REQUEST_STORAGE_PREFIX}tool.video.transcribe`,
      ) ?? '{}',
    );
    expect(request.request.inputPaths).toEqual(['/tmp/in/talk.mp4']);
    expect(request.request.options['language']).toBe('es');
    expect(request.request.options['formats']).toEqual(['srt']);
  });

  it('keeps the remembered options when reset clears the form', async () => {
    seedOptions({ language: 'es', formats: ['txt'] });

    create();
    await vi.advanceTimersByTimeAsync(0);

    component.onPathsSelected(['/tmp/in/talk.mp4']);
    await vi.advanceTimersByTimeAsync(250);
    await vi.advanceTimersByTimeAsync(0);
    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    component.reset();
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual([]);
    expect(component.jobResult()).toBeNull();
    expect(component.language()).toBe('es');
    expect(component.formats()).toEqual(['txt']);
    expect(storedOptions()['schemaVersion']).toBe(1);
  });
});
