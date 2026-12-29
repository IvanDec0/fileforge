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

import { FileSplit } from './file-split';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('FileSplit', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<FileSplit>;
  let component: FileSplit;
  let wailsSpy: MockedObject<Wails>;

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: 'bin',
      sizeBytes: 3 * 1024 * 1024,
      kind: 'other',
      exists: true,
    };
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: `${inputPath.replace(/\.[^./\\]+$/, '')}_parts`,
        outputKind: 'directory',
        outputCount: 4,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function latestPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  async function typePartSize(value: string): Promise<void> {
    const input = fixture.nativeElement.querySelector(
      '#file-split-part-size',
    ) as HTMLInputElement;
    input.value = value;
    input.dispatchEvent(new Event('input'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
  }

  async function selectUnit(value: 'KB' | 'MB'): Promise<void> {
    const select = fixture.nativeElement.querySelector(
      '#file-split-part-unit',
    ) as HTMLSelectElement;
    select.value = value;
    select.dispatchEvent(new Event('change'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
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
      jobId: 'job-split',
      status: 'queued',
    });
    const running: JobStatusResponse = {
      success: true,
      message: 'running',
      found: false,
    };
    wailsSpy.getJobStatus.mockResolvedValue(running);
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancelled',
      jobId: 'job-split',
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

    await TestBed.configureTestingModule({
      imports: [FileSplit],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(FileSplit);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  function element(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  it('renders the default part size and format copy', () => {
    expect(component.partSizeInput()).toBe('16');
    expect(component.partSizeUnit()).toBe('MB');
    expect(component.partSizeBytes()).toBe(16 * 1024 * 1024);
    expect(component.canRun()).toBe(false);
    expect(element().querySelector('#file-split-part-size')).not.toBeNull();
    expect(element().textContent).toContain('.parts.json manifest');
  });

  it('plans a single file with partSizeBytes and previews approximate parts', async () => {
    component.onPathsSelected(['/tmp/in/notes.bin']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const request = latestPlanRequest();
    expect(request.toolId).toBe('tool.files.split');
    expect(request.mode).toBe('single');
    expect(request.outputDir).toBe('');
    expect(request.options).toEqual({ partSizeBytes: 16 * 1024 * 1024 });
    expect(component.plan()?.outputs[0].outputPath).toBe('/tmp/in/notes_parts');
    expect(component.canRun()).toBe(true);
    expect(component.approximateParts()).toBe(1);

    await typePartSize('1');
    await selectUnit('MB');

    expect(latestPlanRequest().options).toEqual({ partSizeBytes: 1024 * 1024 });
    expect(component.approximateParts()).toBe(3);
    expect(element().textContent).toContain('About 3 parts');
  });

  it('converts KB and rejects part sizes outside the bounds', async () => {
    component.onPathsSelected(['/tmp/in/notes.bin']);
    await vi.advanceTimersByTimeAsync(0);

    await typePartSize('512');
    await selectUnit('KB');
    expect(latestPlanRequest().options).toEqual({ partSizeBytes: 512 * 1024 });
    expect(component.partSizeErrorKey()).toBe('');

    await typePartSize('0.5');
    expect(component.partSizeErrorKey()).toBe('fileSplit.partSize.tooSmall');
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(element().textContent).toContain('at least 1 KB');

    await typePartSize('9000');
    await selectUnit('MB');
    expect(component.partSizeErrorKey()).toBe('fileSplit.partSize.tooLarge');
    expect(component.plan()).toBeNull();

    await typePartSize('abc');
    expect(component.partSizeErrorKey()).toBe('fileSplit.partSize.invalid');
  });

  it('switches to batch mode for two files and submits the run', async () => {
    component.onPathsSelected(['/tmp/in/one.bin', '/tmp/in/two.bin']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(latestPlanRequest().mode).toBe('batch');

    await component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.files.split');
    expect(request.mode).toBe('batch');
    expect(request.options).toEqual({ partSizeBytes: 16 * 1024 * 1024 });
  });

  it('lets the user pick a destination folder and reset to the originals', async () => {
    component.onPathsSelected(['/tmp/in/notes.bin']);
    await vi.advanceTimersByTimeAsync(0);

    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/out');
    await component.chooseOutputFolder();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(latestPlanRequest().outputDir).toBe('/tmp/out');
    expect(component.destinationLabel()).toBe('/tmp/out');
    expect(component.isDefaultDestination()).toBe(false);

    component.useOriginalFolders();
    await vi.advanceTimersByTimeAsync(0);
    expect(latestPlanRequest().outputDir).toBe('');
    expect(component.isDefaultDestination()).toBe(true);
  });

  it('renders page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(element().querySelector('.page-title')?.textContent).toContain(
      'Dividir archivos en',
    );
    expect(element().textContent).toContain('Manifiesto verificado');
  });
});
