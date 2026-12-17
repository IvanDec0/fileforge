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

import { AudioTags } from './audio-tags';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobProgressEvent,
  JobRequest,
  JobResult,
  JobResultItem,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('AudioTags', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<AudioTags>;
  let component: AudioTags;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function planResponse(request: JobRequest): PlanJobResponse {
    const input = request.inputPaths[0] ?? '/tmp/voice.mp3';
    const writing = request.options['mode'] === 'write';
    const unchanged =
      writing &&
      (request.options['fields'] as Record<string, string>)?.['title'] ===
        'Unchanged';
    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath: input,
          outputPath: unchanged
            ? ''
            : writing
              ? '/tmp/voice_tagged.mp3'
              : '/tmp/voice_tags.json',
          outputKind: 'file',
          outputCount: unchanged ? 0 : 1,
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: {
        mode: writing ? 'write' : 'read',
        skipped: unchanged ? 1 : 0,
      },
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
      sizeBytes: 4096,
      durationSeconds: 180,
      kind: 'audio',
      exists: true,
    };
  }

  function terminalStatus(
    jobId: string,
    items: JobResultItem[],
  ): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: true,
      message: 'done',
      toolId: 'tool.audio.tags',
      status: 'success',
      progress: {
        current: 100,
        total: 100,
        stage: 'audio.tags.read',
        message: 'Finished',
      },
      items,
      startedAt: 1,
      endedAt: 2,
    };
    return { success: true, message: 'done', found: true, result };
  }

  function runningStatus(jobId: string): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: false,
      message: 'running',
      toolId: 'tool.audio.tags',
      status: 'running',
      progress: {
        current: 0,
        total: 1,
        stage: 'audio.tags.read',
        message: 'Reading',
      },
      items: [],
      startedAt: 1,
    };
    return { success: true, message: 'running', found: true, result };
  }

  function inputEvent(value: string): Event {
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
      jobId: 'job-tags',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockImplementation((jobId: string) =>
      Promise.resolve(runningStatus(jobId)),
    );
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancelled',
      jobId: 'job-tags',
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
      imports: [AudioTags],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(AudioTags);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts in read mode and sends only the read option', async () => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.audio.tags');
    expect(request.options).toEqual({ mode: 'read' });
    expect(component.primaryLabel()).toBe('Read tags from 1 file');
  });

  it('switches to write mode and sends the batch fields', async () => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectMode('write');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.onFieldInput('title', inputEvent('Chapter One'));
    component.onFieldInput('artist', inputEvent('An Author'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['mode']).toBe('write');
    expect(request.options['fields']).toEqual({
      title: 'Chapter One',
      artist: 'An Author',
    });
    expect(component.primaryLabel()).toBe('Write tags to 1 file');
  });

  it('blocks a write with no values', async () => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectMode('write');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.canRun()).toBe(false);
    detectChanges(fixture);
    expect((fixture.nativeElement as HTMLElement).textContent).toContain(
      'Fill at least one field',
    );
  });

  it('imports per-file JSON and sends it as perFile', async () => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectMode('write');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.importText.set(
      '{"voice.mp3": {"title": "Imported", "track": "3"}}',
    );
    component.applyImport();
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.usingImport()).toBe(true);
    expect(component.importedCount()).toBe(1);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['perFile']).toEqual({
      'voice.mp3': { title: 'Imported', track: '3' },
    });
    expect('fields' in request.options).toBe(false);
  });

  it('reports invalid import JSON and clears the plan', async () => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectMode('write');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.importText.set('{not json');
    component.applyImport();
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.importError()).not.toBe('');
    expect(component.usingImport()).toBe(false);
    expect(component.plan()).toBeNull();
  });

  it('renders the read tags table and the cover-art state', async () => {
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('job-tags', [
        {
          inputPath: '/tmp/voice.mp3',
          outputPath: '/tmp/voice_tags.json',
          outputs: ['/tmp/voice_tags.json'],
          outputCount: 1,
          success: true,
          message: 'Tags read.',
          details: {
            container: 'mp3',
            coverArt: true,
            title: 'Chapter One',
            artist: 'An Author',
            album: 'A Collection',
            track: '3',
            date: '2024-05-01',
          },
        },
      ]),
    );

    component.onPathsSelected(['/tmp/voice.mp3']);
    await vi.advanceTimersByTimeAsync(0);
    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.readRows().length).toBe(1);
    const table = fixture.nativeElement.querySelector(
      '.tag-table',
    ) as HTMLElement;
    expect(table.textContent).toContain('Chapter One');
    expect(table.textContent).toContain('An Author');
    expect(table.textContent).toContain('Present');
  });

  it('renders the skipped state for unchanged files', async () => {
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('job-tags', [
        {
          inputPath: '/tmp/voice.mp3',
          outputPath: '',
          outputCount: 0,
          success: true,
          message: 'Tags already match. The file was left untouched.',
          details: { changed: false, skipped: true },
        },
      ]),
    );

    component.onPathsSelected(['/tmp/voice.mp3']);
    await vi.advanceTimersByTimeAsync(0);
    component.selectMode('write');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    component.onFieldInput('title', inputEvent('Unchanged'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.skippedRows().length).toBe(1);
    const panel = fixture.nativeElement.querySelector(
      '.tag-skipped',
    ) as HTMLElement;
    expect(panel.textContent).toContain('voice.mp3');
    expect(panel.textContent).toContain('unchanged');
  });

  it('exports the current batch values as JSON', async () => {
    component.onPathsSelected(['/tmp/voice.mp3']);
    await vi.advanceTimersByTimeAsync(0);
    component.selectMode('write');
    component.onFieldInput('title', inputEvent('Exported'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    component.exportCurrent();

    expect(JSON.parse(component.importText())).toEqual({
      'voice.mp3': { title: 'Exported' },
    });
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'etiquetas de audio',
    );
    expect(
      element.querySelector('.tag-mode[data-mode="read"]')?.textContent,
    ).toContain('Leer');
  });
});
