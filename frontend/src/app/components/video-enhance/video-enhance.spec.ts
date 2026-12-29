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

import { VideoEnhance } from './video-enhance';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('VideoEnhance', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<VideoEnhance>;
  let component: VideoEnhance;
  let wailsSpy: MockedObject<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/(\.[^./\\]+)$/, '_enhanced$1'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [
        'Video enhancement re-encodes every frame; stream copy is not possible.',
      ],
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
      durationSeconds: 75,
      kind: 'video',
      exists: true,
    };
  }

  function changeEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function toggleEvent(checked: boolean): Event {
    return { target: { checked } } as unknown as Event;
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
      jobId: 'job-enhance',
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
      jobId: 'job-enhance',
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
      imports: [VideoEnhance],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(VideoEnhance);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('defaults to phone-shaky and only sends the preset key', async () => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.video.enhance');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({ preset: 'phone-shaky' });
    expect(component.outputBadge()).toBe('Phone shaky');
    expect(component.primaryLabel()).toBe('Enhance 1 video');
    expect(component.fileItems()[0].meta).toBe('4 KB · 1:15');
  });

  it('adds multiple videos as a batch', async () => {
    component.onPathsSelected(['/tmp/a.mp4', '/tmp/b.webm']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.mode).toBe('batch');
    expect(component.plan()?.outputs.length).toBe(2);
    expect(component.primaryLabel()).toBe('Enhance 2 videos');
    expect(component.fileCountLabel()).toBe('2 videos');
  });

  it('renders the five presets and custom controls only for custom', async () => {
    const element = fixture.nativeElement as HTMLElement;
    const presets = Array.from(element.querySelectorAll('.enhance-preset')).map(
      (item) => item.getAttribute('data-preset'),
    );
    expect(presets).toEqual([
      'phone-shaky',
      'low-light',
      'old-tape',
      'banding',
      'custom',
    ]);
    expect(element.querySelector('#video-enhance-deband')).toBeNull();

    component.selectPreset('custom');
    detectChanges(fixture);
    expect(element.querySelector('#video-enhance-stabilize')).not.toBeNull();
    expect(element.querySelector('#video-enhance-shakiness')).not.toBeNull();
    expect(element.querySelector('#video-enhance-denoise')).not.toBeNull();
    expect(element.querySelector('#video-enhance-deflicker')).not.toBeNull();
    expect(element.querySelector('#video-enhance-deinterlace')).not.toBeNull();
  });

  it('sends validated custom effects and omits stabilization params when off', async () => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectPreset('custom');
    await vi.advanceTimersByTimeAsync(0);
    component.onShakinessInput(changeEvent('7'));
    component.onSmoothingInput(changeEvent('20'));
    component.onDenoiseChange(changeEvent('medium'));
    component.onDebandToggle(toggleEvent(true));
    component.onDeflickerToggle(toggleEvent(true));
    component.onDeinterlaceToggle(toggleEvent(true));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      preset: 'custom',
      stabilize: true,
      shakiness: 7,
      smoothing: 20,
      denoise: 'medium',
      deband: true,
      deflicker: true,
      deinterlace: true,
    });

    component.onStabilizeToggle(toggleEvent(false));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      preset: 'custom',
      stabilize: false,
      denoise: 'medium',
      deband: true,
      deflicker: true,
      deinterlace: true,
    });
    expect('shakiness' in request.options).toBe(false);
    expect('smoothing' in request.options).toBe(false);
  });

  it('blocks invalid stabilization params and an empty custom chain', async () => {
    component.onPathsSelected(['/tmp/clip.mp4']);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.plan()).not.toBeNull();

    component.selectPreset('custom');
    await vi.advanceTimersByTimeAsync(0);
    component.onShakinessInput(changeEvent('11'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.shakinessError()).toContain('1');
    expect(component.shakinessError()).toContain('10');
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();

    component.onShakinessInput(changeEvent('5'));
    component.onStabilizeToggle(toggleEvent(false));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.customError()).not.toBe('');
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();

    component.onDebandToggle(toggleEvent(true));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.customError()).toBe('');
    expect(component.canRun()).toBe(true);
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Mejorar',
    );
    expect(
      element.querySelector('.enhance-preset[data-preset="banding"]')
        ?.textContent,
    ).toContain('Bandas de color');
  });
});
