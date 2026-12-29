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

import { VideoRemux } from './video-remux';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  PlanJobResponse,
  VideoStreamInfo,
  VideoStreamInfoResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

function streamInfo(
  overrides: Partial<VideoStreamInfo> & Pick<VideoStreamInfo, 'index' | 'codecType' | 'codecName'>,
): VideoStreamInfo {
  return {
    profile: '',
    language: '',
    title: '',
    default: false,
    forced: false,
    attachedPic: false,
    channels: 0,
    width: 0,
    height: 0,
    bitRate: 0,
    durationSeconds: 60,
    ...overrides,
  };
}

function probeResponse(
  overrides: Partial<VideoStreamInfoResponse> = {},
): VideoStreamInfoResponse {
  return {
    success: true,
    message: 'Video streams loaded.',
    path: '/tmp/clip.mkv',
    formatName: 'matroska,webm',
    durationSeconds: 60,
    bitRate: 900000,
    title: 'Fixture',
    streams: [
      streamInfo({
        index: 0,
        codecType: 'video',
        codecName: 'h264',
        profile: 'High',
        width: 1920,
        height: 1080,
        default: true,
      }),
      streamInfo({
        index: 1,
        codecType: 'audio',
        codecName: 'aac',
        profile: 'LC',
        language: 'eng',
        title: 'English',
        channels: 2,
        default: true,
      }),
      streamInfo({
        index: 2,
        codecType: 'subtitle',
        codecName: 'subrip',
        language: 'spa',
        title: 'Spanish',
        forced: true,
      }),
    ],
    chapters: [{ index: 0, startSeconds: 0, endSeconds: 30, title: 'Intro' }],
    ...overrides,
  };
}

describe('VideoRemux', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<VideoRemux>;
  let component: VideoRemux;
  let wailsSpy: MockedObject<Wails>;

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp',
      extension: name.split('.').pop() ?? '',
      sizeBytes: 4096,
      durationSeconds: 60,
      kind: 'video',
      exists: true,
    };
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const container = String(request.options['container'] ?? 'same');
    const extension =
      container === 'mkv' ? 'mkv' : container === 'mp4' ? 'mp4' : 'mkv';
    const inputPath = request.inputPaths[0] ?? '/tmp/clip.mkv';
    const stem = (inputPath.split(/[\\/]/).pop() ?? inputPath).replace(
      /\.[^.]+$/,
      '',
    );
    return {
      success: true,
      message: 'Ready to remux 1 video.',
      outputs: [
        {
          inputPath,
          outputPath: `/tmp/${stem}_remux.${extension}`,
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

  function changeEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function toggleEvent(checked: boolean): Event {
    return { target: { checked } } as unknown as Event;
  }

  async function flushProbe(): Promise<void> {
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(0);
  }

  async function flushPlan(): Promise<void> {
    await vi.advanceTimersByTimeAsync(200);
    await flushProbe();
  }

  function lastRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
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
      openFileDialog: vi.fn().mockName('Wails.openFileDialog'),
      openMultipleFilesDialog: vi
        .fn()
        .mockName('Wails.openMultipleFilesDialog'),
      openDirectoryDialog: vi.fn().mockName('Wails.openDirectoryDialog'),
      probeVideoStreams: vi.fn().mockName('Wails.probeVideoStreams'),
      isRuntimeAvailable: vi.fn().mockName('Wails.isRuntimeAvailable'),
      listTools: vi.fn().mockName('Wails.listTools'),
      validateJob: vi.fn().mockName('Wails.validateJob'),
      getThumbnail: vi.fn().mockName('Wails.getThumbnail'),
    } as unknown as MockedObject<Wails>;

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
    wailsSpy.probeVideoStreams.mockResolvedValue(probeResponse());
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-remux',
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
      jobId: 'job-remux',
    });
    wailsSpy.openPath.mockResolvedValue({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openFileDialog.mockResolvedValue('');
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
      imports: [VideoRemux],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(VideoRemux);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('probes the selected video and serializes tracks and subtitles', async () => {
    expect(component.container()).toBe('same');
    expect(component.outputBadge()).toBe('Same container');
    expect(component.primaryLabel()).toBe('Remux video');

    component.onPathsSelected(['/tmp/clip.mkv']);
    await flushProbe();

    expect(wailsSpy.probeVideoStreams).toHaveBeenCalledWith('/tmp/clip.mkv');
    expect(component.probeState()).toBe('ready');
    expect(component.tracks().length).toBe(3);
    expect(component.primaryLabel()).toBe('Remux 1 video');
    expect(component.fileCountLabel()).toBe('1 video');
    expect(component.fileItems()[0].meta).toBe('4 KB · 1:00');

    const request = lastRequest();
    expect(request.toolId).toBe('tool.video.remux');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/clip.mkv']);
    expect(request.options['container']).toBe('same');
    const tracks = JSON.parse(String(request.options['tracks'])) as Array<
      Record<string, unknown>
    >;
    expect(tracks).toEqual([
      { index: 0, keep: true },
      { index: 1, keep: true },
      { index: 2, keep: true },
    ]);
    expect(request.options['addSubtitles']).toBe('[]');
    expect(component.plan()?.outputs[0].outputPath).toBe(
      '/tmp/clip_remux.mkv',
    );
    expect(query('#video-remux-container')).not.toBeNull();
  });

  it('renders grouped tracks and sends keep/drop and tag overrides', async () => {
    component.onPathsSelected(['/tmp/clip.mkv']);
    await flushProbe();
    detectChanges(fixture);

    const groups = Array.from(
      fixture.nativeElement.querySelectorAll(
        '.remux-stream-group',
      ) as NodeListOf<Element>,
    ).map((element) => element.getAttribute('data-group'));
    expect(groups).toEqual(['video', 'audio', 'subtitle']);
    expect(query('.remux-track-row[data-stream-index="1"]')).not.toBeNull();

    component.onTrackKeepChange(1, toggleEvent(false));
    component.onTrackLanguageInput(2, changeEvent('eng'));
    component.onTrackTitleInput(2, changeEvent('Spanish edited'));
    await flushPlan();

    const tracks = JSON.parse(
      String(lastRequest().options['tracks']),
    ) as Array<Record<string, unknown>>;
    expect(tracks[0]).toEqual({ index: 0, keep: true });
    expect(tracks[1]).toEqual({ index: 1, keep: false });
    expect(tracks[2]).toEqual({
      index: 2,
      keep: true,
      language: 'eng',
      title: 'Spanish edited',
    });

    component.onTrackLanguageInput(1, changeEvent(''));
    component.onTrackLanguageInput(2, changeEvent(''));
    component.onTrackTitleInput(2, changeEvent(''));
    component.onTrackKeepChange(2, toggleEvent(false));
    await flushPlan();
    const clearedTrack = (
      JSON.parse(String(lastRequest().options['tracks'])) as Array<
        Record<string, unknown>
      >
    )[2];
    expect(clearedTrack).toEqual({
      index: 2,
      keep: false,
      language: '',
      title: '',
    });
    const clearedAudio = (
      JSON.parse(String(lastRequest().options['tracks'])) as Array<
        Record<string, unknown>
      >
    )[1];
    expect(clearedAudio['language']).toBe('');

    component.onTrackKeepChange(0, toggleEvent(false));
    await flushPlan();
    expect(component.videoError()).toContain('Keep at least one video track');
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
  });

  it('reports the source has no video stream when the probe has none', async () => {
    wailsSpy.probeVideoStreams.mockResolvedValue(
      probeResponse({
        streams: [
          streamInfo({
            index: 0,
            codecType: 'audio',
            codecName: 'aac',
          }),
        ],
      }),
    );
    component.onPathsSelected(['/tmp/clip.mkv']);
    await flushProbe();

    expect(component.videoError()).toBe(
      'The selected file has no video stream.',
    );
    expect(component.canRun()).toBe(false);
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  });

  it('adds, browses, edits and removes external subtitles', async () => {
    component.onPathsSelected(['/tmp/clip.mkv']);
    await flushProbe();
    detectChanges(fixture);

    component.addSubtitleRow();
    detectChanges(fixture);
    expect(query('#video-remux-subtitle-path-1')).not.toBeNull();

    wailsSpy.openFileDialog.mockResolvedValueOnce('/tmp/extra.srt');
    await component.browseSubtitle(1);
    component.onSubtitleInput(1, 'language', changeEvent('fra'));
    component.onSubtitleInput(1, 'title', changeEvent('French'));
    await flushPlan();

    const subtitles = JSON.parse(
      String(lastRequest().options['addSubtitles']),
    ) as Array<Record<string, unknown>>;
    expect(subtitles).toEqual([
      { path: '/tmp/extra.srt', language: 'fra', title: 'French' },
    ]);

    component.removeSubtitleRow(1);
    await flushPlan();
    expect(lastRequest().options['addSubtitles']).toBe('[]');

    for (let index = 0; index < 20; index += 1) {
      component.addSubtitleRow();
    }
    expect(component.subtitleRows().length).toBe(16);
    expect(component.subtitleLimitReached()).toBe(true);
  });

  it('changes container and forces attachments off outside MKV', async () => {
    const withAttachment = probeResponse({
      streams: [
        ...probeResponse().streams,
        streamInfo({
          index: 3,
          codecType: 'attachment',
          codecName: 'ttf',
        }),
      ],
    });
    wailsSpy.probeVideoStreams.mockResolvedValue(withAttachment);
    component.onPathsSelected(['/tmp/clip.mkv']);
    await flushProbe();
    detectChanges(fixture);

    const attachmentBox = (): HTMLInputElement =>
      query<HTMLInputElement>(
        '.remux-track-row[data-stream-index="3"] input[type="checkbox"]',
      )!;
    expect(attachmentBox().disabled).toBe(false);

    component.onContainerChange(changeEvent('mp4'));
    await flushPlan();
    detectChanges(fixture);

    expect(component.container()).toBe('mp4');
    expect(component.outputBadge()).toBe('MP4');
    expect(attachmentBox().disabled).toBe(true);
    const tracks = JSON.parse(
      String(lastRequest().options['tracks']),
    ) as Array<Record<string, unknown>>;
    expect(tracks[3]).toEqual({ index: 3, keep: false });

    component.onTrackKeepChange(3, toggleEvent(true));
    await flushPlan();
    const stillOff = (
      JSON.parse(String(lastRequest().options['tracks'])) as Array<
        Record<string, unknown>
      >
    )[3];
    expect(stillOff).toEqual({ index: 3, keep: false });

    component.onContainerChange(changeEvent('mkv'));
    await flushPlan();
    expect(component.outputBadge()).toBe('MKV');
    expect(lastRequest().options['container']).toBe('mkv');
  });

  it('caches probe results per path', async () => {
    component.onPathsSelected(['/tmp/clip.mkv']);
    await flushProbe();
    expect(wailsSpy.probeVideoStreams).toHaveBeenCalledTimes(1);

    component.clear();
    detectChanges(fixture);
    expect(component.probeState()).toBe('idle');
    expect(component.tracks()).toEqual([]);

    component.onPathsSelected(['/tmp/clip.mkv']);
    await flushProbe();
    expect(wailsSpy.probeVideoStreams).toHaveBeenCalledTimes(1);
    expect(component.probeState()).toBe('ready');
    expect(component.tracks().length).toBe(3);
  });

  it('shows probe errors and retries', async () => {
    wailsSpy.probeVideoStreams.mockResolvedValueOnce({
      success: false,
      message: 'ffprobe could not read the video',
      path: '/tmp/clip.mkv',
      formatName: '',
      durationSeconds: 0,
      bitRate: 0,
      title: '',
      streams: [],
      chapters: [],
    });
    component.onPathsSelected(['/tmp/clip.mkv']);
    await flushProbe();
    detectChanges(fixture);

    expect(component.probeState()).toBe('error');
    expect(component.probeError()).toContain('ffprobe could not read');
    expect(component.canRun()).toBe(false);
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(query('.error-banner')?.textContent).toContain(
      'ffprobe could not read',
    );

    wailsSpy.probeVideoStreams.mockResolvedValueOnce(probeResponse());
    await component.retryProbe();
    await flushProbe();
    expect(wailsSpy.probeVideoStreams).toHaveBeenCalledTimes(2);
    expect(component.probeState()).toBe('ready');
    expect(wailsSpy.planJob).toHaveBeenCalled();
  });

  it('rejects unsupported selections with a notice', async () => {
    component.onPathsSelected(['/tmp/photo.png']);
    await flushProbe();

    expect(component.selectedPaths()).toEqual([]);
    expect(component.notice()?.text).toContain('PNG');
  });

  it('renders result summary and warnings from terminal items', () => {
    const result = {
      jobId: 'job-remux',
      success: true,
      message: 'done',
      toolId: 'tool.video.remux',
      status: 'success',
      progress: { current: 100, total: 100, stage: 'done', message: 'done' },
      items: [
        {
          inputPath: '/tmp/clip.mkv',
          outputPath: '/tmp/clip_remux.mp4',
          outputs: ['/tmp/clip_remux.mp4'],
          outputCount: 1,
          success: true,
          message:
            'Remuxed without re-encoding: 1 video, 1 audio, 1 subtitle track(s).',
          details: {
            warnings: [
              'ASS/SSA subtitle formatting is stripped when converting to mov_text for MP4.',
            ],
          },
        },
      ],
      startedAt: 1,
      endedAt: 2,
    } as unknown as JobResult;
    component.jobResult.set(result);
    detectChanges(fixture);

    expect(component.resultSummary()?.tone).toBe('warning');
    expect(component.resultSummary()?.warnings).toEqual([
      'ASS/SSA subtitle formatting is stripped when converting to mov_text for MP4.',
    ]);
    const warnings = fixture.nativeElement.querySelector(
      '.remux-warnings',
    ) as HTMLElement | null;
    expect(warnings?.textContent).toContain('stripped');
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Remux',
    );
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'de video',
    );
    const containerSelect = element.querySelector(
      '#video-remux-container',
    ) as HTMLSelectElement;
    expect(containerSelect.options[0].textContent).toContain(
      'Igual al de origen',
    );
  });
});
