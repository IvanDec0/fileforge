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

import { FileJoin } from './file-join';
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

describe('FileJoin', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<FileJoin>;
  let component: FileJoin;
  let wailsSpy: MockedObject<Wails>;

  function fileInfo(path: string): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/parts',
      extension: 'part001',
      sizeBytes: 1024,
      kind: 'other',
      exists: true,
    };
  }

  function planResponse(request: JobRequest): PlanJobResponse {
    const inputPath = request.inputPaths[0] ?? '';
    return {
      success: true,
      message: 'ok',
      outputs: [
        {
          inputPath,
          outputPath: '/tmp/parts/data.bin',
          outputKind: 'file',
          outputCount: 1,
          exists: false,
          adjusted: false,
        },
      ],
      effectiveOptions: {
        partCount: 3,
        totalSizeBytes: 3000,
        manifest: 'data.parts.json',
        sha256: 'abc',
      },
      warnings: [],
    };
  }

  function latestPlanRequest(): JobRequest {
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
      jobId: 'job-join',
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
      jobId: 'job-join',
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
      imports: [FileJoin],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(FileJoin);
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

  it('renders the join copy and waits for one part file', () => {
    expect(component.canRun()).toBe(false);
    expect(element().textContent).toContain('.parts.json manifest');
    expect(element().textContent).toContain(
      'Add one .partNNN file to plan the join.',
    );
  });

  it('accepts one part file, plans the join and runs it', async () => {
    component.onPathsSelected(['/tmp/parts/data.part001']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    let request = latestPlanRequest();
    expect(request.toolId).toBe('tool.files.join');
    expect(request.mode).toBe('single');
    expect(request.outputDir).toBe('');
    expect(request.options).toEqual({});
    expect(component.plan()?.outputs[0].outputPath).toBe('/tmp/parts/data.bin');
    expect(component.canRun()).toBe(true);

    await component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.files.join');
    expect(request.inputPaths).toEqual(['/tmp/parts/data.part001']);
  });

  it('rejects non-part files and refuses multiple queued parts', async () => {
    component.onPathsSelected(['/tmp/parts/notes.txt']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.planJob).not.toHaveBeenCalled();
    expect(component.selectedPaths()).toEqual([]);
    expect(element().textContent).toContain('notes.txt skipped');

    component.onPathsSelected(['/tmp/parts/data.part001']);
    await vi.advanceTimersByTimeAsync(0);
    component.onPathsSelected(['/tmp/parts/data.part002']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.selectedPaths().length).toBe(2);
    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(element().textContent).toContain(
      'Select exactly one part file; its siblings are discovered automatically.',
    );
  });

  it('lets the user pick a destination folder and reset to the parts folder', async () => {
    component.onPathsSelected(['/tmp/parts/data.part001']);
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
      'Unir partes en',
    );
    expect(element().textContent).toContain('Partes contiguas');
  });
});
