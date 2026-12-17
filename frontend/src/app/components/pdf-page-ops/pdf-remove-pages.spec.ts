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

import { PdfRemovePages } from './pdf-remove-pages';
import { I18nService } from '../../services/i18n.service';
import { PreferencesService } from '../../services/preferences.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('PdfRemovePages', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfRemovePages>;
  let component: PdfRemovePages;
  let wailsSpy: MockedObject<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_pages_removed.pdf'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string, pageCount = 5): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: 'pdf',
      sizeBytes: 8192,
      pageCount,
      kind: 'pdf',
      exists: true,
    };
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
      jobId: 'job-remove',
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
      jobId: 'job-remove',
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
      imports: [PdfRemovePages],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfRemovePages);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the defaults with an empty required selection', async () => {
    detectChanges(fixture);
    const element = fixture.nativeElement as HTMLElement;

    expect(element.textContent).toContain('Pages to delete');
    expect(
      (element.querySelector('#pdf-remove-pages') as HTMLInputElement).value,
    ).toBe('');
    expect(component.primaryLabel()).toBe('Remove pages');
    expect(component.outputBadge()).toBe('No pages picked');

    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(component.primaryLabel()).toBe('Remove pages from 1 PDF');
    expect(element.querySelector('.action-helper')?.textContent).toContain(
      'Enter the pages you want to delete.',
    );
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  });

  it('sends exactly the manifest option keys', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onPagesInput(changeEvent('1-2'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.remove_pages');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({ pageSelection: '1-2' });
    expect(component.outputBadge()).toBe('Delete 1-2');
    expect(component.canRun()).toBe(true);
  });

  it('blocks a selection that covers every page with the backend reason', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onPagesInput(changeEvent('1-5'));
    await vi.advanceTimersByTimeAsync(0);

    detectChanges(fixture);
    const element = fixture.nativeElement as HTMLElement;
    expect(component.plan()).toBeNull();
    expect(component.canRun()).toBe(false);
    expect(element.querySelector('.field-error')?.textContent).toContain(
      'Refusing to remove every page: the selection covers all 5 pages. Keep at least one page.',
    );

    const submitted = vi
      .mocked(wailsSpy.planJob)
      .mock.calls.map((args) => args[0] as JobRequest)
      .filter((request) => request.options['pageSelection'] === '1-5');
    expect(submitted).toEqual([]);
  });

  it('blocks an out-of-bounds selection before the plan call', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onPagesInput(changeEvent('1-6'));
    await vi.advanceTimersByTimeAsync(0);

    detectChanges(fixture);
    expect(component.plan()).toBeNull();
    expect(
      (fixture.nativeElement as HTMLElement).querySelector('.field-error')
        ?.textContent,
    ).toContain('exceeds the 5-page document');
  });

  it('explains a reversed range instead of planning it', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onPagesInput(changeEvent('3-1'));
    await vi.advanceTimersByTimeAsync(0);

    detectChanges(fixture);
    expect(component.plan()).toBeNull();
    expect(
      (fixture.nativeElement as HTMLElement).querySelector('.field-error')
        ?.textContent,
    ).toContain('ascending order');
  });

  it('remembers the accepted selection and restores it on init', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onPagesInput(changeEvent('2-3'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    const stored = TestBed.inject(PreferencesService).readToolOptions(
      'tool.pdf.remove_pages',
      1,
      ['pageSelection'],
    );
    expect(stored).toEqual({ pageSelection: '2-3' });

    const restoredFixture = TestBed.createComponent(PdfRemovePages);
    detectChanges(restoredFixture);

    expect(restoredFixture.componentInstance.pageSelection()).toBe('2-3');
    restoredFixture.destroy();
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Eliminar',
    );
    expect(element.textContent).toContain('Páginas a eliminar');
  });
});
