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

import { PdfReorder } from './pdf-reorder';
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

describe('PdfReorder', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfReorder>;
  let component: PdfReorder;
  let wailsSpy: MockedObject<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_reordered.pdf'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string, pageCount = 6): FileInfo {
    const name = path.split(/[\\/]/).pop() ?? path;
    return {
      path,
      name,
      directory: '/tmp/in',
      extension: 'pdf',
      sizeBytes: 6144,
      pageCount,
      kind: 'pdf',
      exists: true,
    };
  }

  function changeEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function errorLines(): string[] {
    return Array.from(
      (fixture.nativeElement as HTMLElement).querySelectorAll('.field-error'),
    ).map((element) => element.textContent?.trim() ?? '');
  }

  function submittedOrders(): unknown[] {
    return vi
      .mocked(wailsSpy.planJob)
      .mock.calls.map((args) => (args[0] as JobRequest).options['order']);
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
      jobId: 'job-reorder',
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
      jobId: 'job-reorder',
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
      imports: [PdfReorder],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfReorder);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the defaults and the reverse shortcut', async () => {
    const element = fixture.nativeElement as HTMLElement;

    expect(
      (element.querySelector('#pdf-reorder-order') as HTMLInputElement).value,
    ).toBe('');
    expect(element.textContent).toContain('Reverse');
    expect(component.primaryLabel()).toBe('Reorder pages');
    expect(component.outputBadge()).toBe('No order yet');

    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.canRun()).toBe(false);
    expect(component.plan()).toBeNull();
    expect(element.querySelector('.action-helper')?.textContent).toContain(
      'Enter the page order, or use Reverse.',
    );
    expect(wailsSpy.planJob).not.toHaveBeenCalled();
  });

  it('sends exactly the manifest option keys for a valid spec', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onOrderInput(changeEvent('3,1,2,4-6'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.reorder');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({ order: '3,1,2,4-6' });
    expect(component.outputBadge()).toBe('Custom order');
    expect(component.canRun()).toBe(true);
  });

  it('plans the reverse shortcut', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.useReverse();
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options).toEqual({ order: 'reverse' });
    expect(component.outputBadge()).toBe('Reverse order');
    expect(component.canRun()).toBe(true);
    expect(component.orderError()).toBe('');
  });

  it('names the missing pages and never sends the spec', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onOrderInput(changeEvent('1-5'));
    await vi.advanceTimersByTimeAsync(0);

    detectChanges(fixture);
    expect(component.plan()).toBeNull();
    expect(component.canRun()).toBe(false);
    expect(errorLines()).toContain(
      'The order must list every page exactly once. Missing pages: 6.',
    );
    expect(errorLines()).toContain('Missing pages: 6');
    expect(submittedOrders()).not.toContain('1-5');
  });

  it('names the repeated pages and never sends the spec', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onOrderInput(changeEvent('1,2,3,4,5,6,6'));
    await vi.advanceTimersByTimeAsync(0);

    detectChanges(fixture);
    expect(component.plan()).toBeNull();
    expect(component.canRun()).toBe(false);
    expect(errorLines()).toContain(
      'The order must list every page exactly once. Repeated pages: 6.',
    );
    expect(errorLines()).toContain('Repeated pages: 6');
    expect(submittedOrders()).not.toContain('1,2,3,4,5,6,6');
  });

  it('names an out-of-bounds page and never sends the spec', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onOrderInput(changeEvent('1,2,3,4,5,7'));
    await vi.advanceTimersByTimeAsync(0);

    detectChanges(fixture);
    expect(component.plan()).toBeNull();
    expect(component.canRun()).toBe(false);
    expect(errorLines()).toContain(
      'Page 7 does not exist. The PDF has 6 pages.',
    );
    expect(submittedOrders()).not.toContain('1,2,3,4,5,7');
  });

  it('remembers the accepted order and restores it on init', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.useReverse();
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    void component.run();
    await vi.advanceTimersByTimeAsync(0);

    const stored = TestBed.inject(PreferencesService).readToolOptions(
      'tool.pdf.reorder',
      1,
      ['order'],
    );
    expect(stored).toEqual({ order: 'reverse' });

    const restoredFixture = TestBed.createComponent(PdfReorder);
    detectChanges(restoredFixture);

    expect(restoredFixture.componentInstance.order()).toBe('reverse');
    restoredFixture.destroy();
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('.page-title')?.textContent).toContain(
      'Reordenar',
    );
    expect(element.textContent).toContain('Orden de páginas');
    expect(element.textContent).toContain('Invertir');
  });
});
