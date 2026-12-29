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

import { VideoSubtitles } from './video-subtitles';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('VideoSubtitles', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<VideoSubtitles>;
  let component: VideoSubtitles;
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
      kind: 'file',
      exists: true,
    };
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const mode = String(request.options['mode'] ?? 'convert');
    const format = String(
      request.options['format'] ??
        (request.inputPaths[0]?.split('.').pop() ?? 'srt'),
    );
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => {
        const stem = (inputPath.split(/[\\/]/).pop() ?? inputPath).replace(
          /\.[^.]+$/,
          '',
        );
        const suffix =
          mode === 'retime' ? '_retimed' : mode === 'fix' ? '_fixed' : '';
        const extension =
          mode === 'convert'
            ? format
            : (inputPath.split('.').pop() ?? 'srt').replace('ssa', 'ass');
        return {
          inputPath,
          outputPath: `/tmp/${stem}${suffix}.${extension}`,
          outputKind: 'file',
          outputCount: 1,
          exists: false,
          adjusted: false,
        };
      }),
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

  async function flushPlan(): Promise<void> {
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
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
      jobId: 'job-subtitles',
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
      jobId: 'job-subtitles',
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
      imports: [VideoSubtitles],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(VideoSubtitles);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('defaults to convert VTT and sends only the convert options', async () => {
    expect(component.mode()).toBe('convert');
    expect(component.format()).toBe('vtt');
    expect(component.outputBadge()).toBe('To VTT');
    expect(component.primaryLabel()).toBe('Convert subtitles');

    component.onPathsSelected(['/tmp/clip.srt']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.video.subtitles');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({ mode: 'convert', format: 'vtt' });
    expect(component.primaryLabel()).toBe('Convert 1 file');
    expect(component.fileItems()[0].meta).toBe('4 KB');
    expect(component.plan()?.outputs[0].outputPath).toBe('/tmp/clip.vtt');
  });

  it('adds multiple subtitle files as a batch', async () => {
    component.onPathsSelected(['/tmp/a.srt', '/tmp/b.ass']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.mode).toBe('batch');
    expect(component.plan()?.outputs.length).toBe(2);
    expect(component.primaryLabel()).toBe('Convert 2 files');
    expect(component.fileCountLabel()).toBe('2 files');
  });

  it('changes the convert format and updates the plan', async () => {
    component.onPathsSelected(['/tmp/clip.srt']);
    await vi.advanceTimersByTimeAsync(0);

    component.onFormatChange(changeEvent('ass'));
    await flushPlan();

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({ mode: 'convert', format: 'ass' });
    expect(component.outputBadge()).toBe('To ASS');
  });

  it('renders mode controls and validates retime inputs', async () => {
    const element = fixture.nativeElement as HTMLElement;
    expect(query('#video-subtitles-format')).not.toBeNull();
    expect(query('#video-subtitles-offset')).toBeNull();

    component.selectMode('retime');
    detectChanges(fixture);
    expect(query('#video-subtitles-format')).toBeNull();
    expect(query('#video-subtitles-offset')).not.toBeNull();
    expect(query('#video-subtitles-scale')).not.toBeNull();

    component.onPathsSelected(['/tmp/clip.srt']);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.retimeEmptyError()).not.toBe('');
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();

    component.onOffsetInput(changeEvent('1.5'));
    await flushPlan();
    expect(component.retimeEmptyError()).toBe('');
    expect(component.canRun()).toBe(true);
    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      mode: 'retime',
      offsetSeconds: 1.5,
      scaleFactor: 1,
    });
    expect(component.primaryLabel()).toBe('Retime 1 file');
    expect(component.outputBadge()).toBe('Retime');

    component.onOffsetInput(changeEvent('4000'));
    await flushPlan();
    expect(component.offsetError()).toContain('3600');
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();

    component.onOffsetInput(changeEvent('0'));
    component.onScaleInput(changeEvent('0.01'));
    await flushPlan();
    expect(component.scaleError()).toContain('0.1');
    expect(component.canRun()).toBe(false);

    component.onScaleInput(changeEvent('2'));
    await flushPlan();
    const scaledRequest = vi.mocked(wailsSpy.planJob)
      .mock.lastCall![0] as JobRequest;
    expect(scaledRequest.options).toEqual({
      mode: 'retime',
      offsetSeconds: 0,
      scaleFactor: 2,
    });
    expect(element.querySelector('.subtitle-mode.is-active')?.getAttribute('data-mode')).toBe('retime');
  });

  it('validates fix toggles and sends both flags', async () => {
    component.selectMode('fix');
    detectChanges(fixture);
    expect(query('#video-subtitles-fix-overlaps')).not.toBeNull();
    expect(query('#video-subtitles-drop-empty')).not.toBeNull();

    component.onPathsSelected(['/tmp/clip.srt']);
    await vi.advanceTimersByTimeAsync(0);
    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      mode: 'fix',
      fixOverlaps: true,
      dropEmpty: true,
    });
    expect(component.primaryLabel()).toBe('Fix 1 file');

    component.onFixOverlapsToggle(toggleEvent(false));
    component.onDropEmptyToggle(toggleEvent(false));
    await flushPlan();
    expect(component.fixEmptyError()).not.toBe('');
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();

    component.onDropEmptyToggle(toggleEvent(true));
    await flushPlan();
    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      mode: 'fix',
      fixOverlaps: false,
      dropEmpty: true,
    });
    expect(component.canRun()).toBe(true);
  });

  it('rejects unsupported files and warns in the intake', async () => {
    component.onPathsSelected(['/tmp/photo.png']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual([]);
    expect(component.notice()?.text).toContain('PNG');
  });

  it('renders result summary and warnings from terminal items', () => {
    const result = {
      jobId: 'job-subtitles',
      success: true,
      message: 'done',
      toolId: 'tool.video.subtitles',
      status: 'success',
      progress: { current: 100, total: 100, stage: 'done', message: 'done' },
      items: [
        {
          inputPath: '/tmp/clip.srt',
          outputPath: '/tmp/clip.vtt',
          outputs: ['/tmp/clip.vtt'],
          outputCount: 1,
          success: true,
          message: 'Converted 1 cue(s) to VTT. SRT styling tags were kept as plain text.',
          details: {
            warnings: ['SRT styling tags were kept as plain text in WebVTT output'],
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
      'SRT styling tags were kept as plain text in WebVTT output',
    ]);
    const warnings = fixture.nativeElement.querySelector(
      '.subtitle-warnings',
    ) as HTMLElement | null;
    expect(warnings?.textContent).toContain('styling tags');
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Herramientas',
    );
    component.selectMode('retime');
    detectChanges(fixture);
    expect(
      element.querySelector('.subtitle-mode[data-mode="retime"]')?.textContent,
    ).toContain('Ajustar');
  });
});
