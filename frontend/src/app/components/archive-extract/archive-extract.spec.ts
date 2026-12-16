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

import { ArchiveExtract } from './archive-extract';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('ArchiveExtract', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<ArchiveExtract>;
  let component: ArchiveExtract;
  let wailsSpy: MockedObject<Wails>;
  let planWarnings: string[];
  let engineAvailable: boolean;

  function planResponse(request: JobRequest): PlanJobResponse {
    const testMode = request.options['mode'] === 'test';

    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath: request.inputPaths[0],
          outputPath: testMode ? '' : '/tmp/out/bundle_extracted',
          outputKind: 'directory',
          outputCount: 7,
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: {
        ...request.options,
        entryCount: 7,
        fileCount: 5,
        totalBytes: 2048,
        encrypted: false,
      },
      warnings: planWarnings,
    };
  }

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split(/[\\/]/).pop() ?? path,
      directory: '/tmp/in',
      extension: 'zip',
      sizeBytes: 4096,
      kind: 'archive',
      exists: true,
    };
  }

  function latestPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  function modeButton(mode: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-mode="${mode}"]`,
    ) as HTMLButtonElement;
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();

    planWarnings = [];
    engineAvailable = true;

    wailsSpy = {
      planJob: vi.fn().mockName('Wails.planJob'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
      runJob: vi.fn().mockName('Wails.runJob'),
      getJobStatus: vi.fn().mockName('Wails.getJobStatus'),
      cancelJob: vi.fn().mockName('Wails.cancelJob'),
      verifyJob: vi.fn().mockName('Wails.verifyJob'),
      openPath: vi.fn().mockName('Wails.openPath'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
      openFileDialog: vi.fn().mockName('Wails.openFileDialog'),
      openMultipleFilesDialog: vi
        .fn()
        .mockName('Wails.openMultipleFilesDialog'),
      openDirectoryDialog: vi.fn().mockName('Wails.openDirectoryDialog'),
      isRuntimeAvailable: vi.fn().mockName('Wails.isRuntimeAvailable'),
      listTools: vi.fn().mockName('Wails.listTools'),
      validateJob: vi.fn().mockName('Wails.validateJob'),
      getThumbnail: vi.fn().mockName('Wails.getThumbnail'),
      getLocalCapabilities: vi.fn().mockName('Wails.getLocalCapabilities'),
    } as unknown as MockedObject<Wails>;

    wailsSpy.planJob.mockImplementation((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map((path) => fileInfo(path)),
      }),
    );
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-extract',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue({
      success: true,
      message: 'running',
      found: false,
    });
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancelled',
      jobId: 'job-extract',
    });
    wailsSpy.verifyJob.mockResolvedValue({
      success: true,
      message: 'ok',
      outputs: [],
    });
    wailsSpy.openPath.mockResolvedValue({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openFileDialog.mockResolvedValue('');
    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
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
    wailsSpy.getThumbnail.mockResolvedValue(null);
    wailsSpy.getLocalCapabilities.mockImplementation(() =>
      Promise.resolve({
        success: true,
        message: 'ok',
        checks: [
          {
            id: 'sevenzip',
            label: '7-Zip',
            available: engineAvailable,
            required: false,
            detail: '',
            suggestion: '',
          },
        ],
        ocrLanguages: [],
      } as never),
    );

    await TestBed.configureTestingModule({
      imports: [ArchiveExtract],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(ArchiveExtract);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('sends extract options and toggles to test mode', async () => {
    component.onPathsSelected(['/tmp/in/bundle.zip']);
    await vi.advanceTimersByTimeAsync(0);

    let request = latestPlanRequest();
    expect(request.toolId).toBe('tool.files.extract');
    expect(request.mode).toBe('single');
    expect(request.inputPaths).toEqual(['/tmp/in/bundle.zip']);
    expect(request.outputDir).toBe('');
    expect(request.options).toEqual({ mode: 'extract' });

    modeButton('test').click();
    await vi.advanceTimersByTimeAsync(0);

    request = latestPlanRequest();
    expect(request.options).toEqual({ mode: 'test' });
    expect(component.mode()).toBe('test');
  });

  it('keeps exactly one archive in the queue', async () => {
    component.onPathsSelected(['/tmp/in/one.zip', '/tmp/in/two.zip']);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.selectedPaths()).toEqual(['/tmp/in/two.zip']);
  });

  it('renders the entry count and size readout', async () => {
    component.onPathsSelected(['/tmp/in/bundle.zip']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const summary = (fixture.nativeElement as HTMLElement).querySelector(
      '.plan-summary',
    );
    expect(summary?.textContent).toContain('7 entries');
    expect(summary?.textContent).toContain('2 KB');
  });

  it('lists refused entries as plan warnings', async () => {
    planWarnings = [
      '2 symbolic link(s) were refused. Enable extractSymlinks to create them where the OS allows.',
      'a.txt appeared more than once and is extracted as a-2.txt.',
    ];
    component.onPathsSelected(['/tmp/in/bundle.zip']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    const warnings = element.querySelectorAll('.warning-list li');
    expect(warnings.length).toBe(2);
    expect(warnings[0].textContent).toContain('symbolic link');
  });

  it('sends the password only in the request options', async () => {
    component.onPathsSelected(['/tmp/in/secret.7z']);
    await vi.advanceTimersByTimeAsync(0);

    component.onPassword({
      target: { value: 'classified' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(0);

    expect(latestPlanRequest().options['password']).toBe('classified');
  });

  it('shows engine guidance when 7-Zip is missing', async () => {
    engineAvailable = false;
    fixture.destroy();
    fixture = TestBed.createComponent(ArchiveExtract);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.engineAvailable()).toBe(false);
    expect(
      (fixture.nativeElement as HTMLElement).querySelector(
        '[data-engine-hint]',
      ),
    ).not.toBeNull();
  });
});
