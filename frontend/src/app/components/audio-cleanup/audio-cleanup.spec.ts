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

import { AudioCleanup } from './audio-cleanup';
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

describe('AudioCleanup', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<AudioCleanup>;
  let component: AudioCleanup;
  let wailsSpy: MockedObject<Wails>;
  let jobProgressSubject: Subject<JobProgressEvent>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/(\.[^./\\]+)$/, '_cleaned$1'),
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
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp',
      extension: name.split('.').pop() ?? '',
      sizeBytes: 4096,
      durationSeconds: 120,
      kind: 'audio',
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
      imports: [AudioCleanup],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(AudioCleanup);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('defaults to the voice preset and only sends the preset key', async () => {
    component.onPathsSelected(['/tmp/voice.wav']);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.audio.cleanup');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({ preset: 'voice' });
    expect(component.outputBadge()).toBe('Voice');
    expect(component.primaryLabel()).toBe('Clean 1 audio file');
  });

  it('renders the four presets and custom controls only for custom', async () => {
    const element = fixture.nativeElement as HTMLElement;
    const presets = Array.from(
      element.querySelectorAll('.cleanup-preset'),
    ).map((item) => item.getAttribute('data-preset'));
    expect(presets).toEqual(['light', 'voice', 'podcast', 'custom']);
    expect(element.querySelector('#audio-cleanup-declick')).toBeNull();

    component.selectPreset('custom');
    detectChanges(fixture);
    expect(element.querySelector('#audio-cleanup-strength')).not.toBeNull();
    expect(element.querySelector('#audio-cleanup-hum')).not.toBeNull();
  });

  it('sends validated custom filters and skips strength when denoise is off', async () => {
    component.onPathsSelected(['/tmp/voice.wav']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectPreset('custom');
    component.onStrengthInput(changeEvent('70'));
    component.onHumChange(changeEvent('50'));
    component.onNoiseGateToggle(toggleEvent(true));
    component.onDeclickToggle(toggleEvent(true));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    let request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      preset: 'custom',
      denoise: true,
      denoiseStrength: 70,
      humFrequency: '50',
      noiseGate: true,
      declick: true,
    });

    component.onDenoiseToggle(toggleEvent(false));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({
      preset: 'custom',
      denoise: false,
      humFrequency: '50',
      noiseGate: true,
      declick: true,
    });
    expect('denoiseStrength' in request.options).toBe(false);
  });

  it('blocks an invalid strength and an empty custom chain', async () => {
    component.onPathsSelected(['/tmp/voice.wav']);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.plan()).not.toBeNull();

    component.selectPreset('custom');
    component.onDenoiseToggle(toggleEvent(false));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.customError()).not.toBe('');
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();

    component.onDenoiseToggle(toggleEvent(true));
    component.onStrengthInput(changeEvent('101'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.strengthError()).toContain('1');
    expect(component.strengthError()).toContain('100');
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Limpiar',
    );
    expect(
      element.querySelector('.cleanup-preset[data-preset="voice"]')
        ?.textContent,
    ).toContain('Voz');
  });
});
