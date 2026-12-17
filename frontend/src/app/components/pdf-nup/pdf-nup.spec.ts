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

import { PdfNUp } from './pdf-nup';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('PdfNUp', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfNUp>;
  let component: PdfNUp;
  let wailsSpy: MockedObject<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_nup.pdf'),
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
      sizeBytes: 4096,
      pageCount,
      kind: 'pdf',
      exists: true,
    };
  }

  function perSheetButton(value: number): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-persheet="${value}"]`,
    ) as HTMLButtonElement;
  }

  function orientationButton(value: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-orientation="${value}"]`,
    ) as HTMLButtonElement;
  }

  function bindingButton(value: string): HTMLButtonElement | null {
    return fixture.nativeElement.querySelector(`[data-binding="${value}"]`);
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
      jobId: 'job-nup',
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
      jobId: 'job-nup',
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
      imports: [PdfNUp],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfNUp);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the 2-up A4 portrait defaults', () => {
    expect(perSheetButton(2).getAttribute('aria-pressed')).toBe('true');
    expect(orientationButton('portrait').getAttribute('aria-pressed')).toBe(
      'true',
    );
    expect(component.outputBadge()).toBe('2-up · A4 · Portrait');
    expect(component.outputPagesLabel()).toBe('Add PDFs to see the page count');
    expect(component.canRun()).toBe(false);
    expect(bindingButton('long')).toBeNull();
  });

  it('updates the output page readout from the inspected page counts', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.outputPagesLabel()).toBe('3 pages');

    component.selectPerSheet(4);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.outputPagesLabel()).toBe('2 pages');

    component.onBookletToggle({
      target: { checked: true },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.outputPagesLabel()).toBe('2 pages');

    component.selectPerSheet(2);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.outputPagesLabel()).toBe('4 pages');
  });

  it('disables 9 and 16 in booklet mode and falls back to 2-up', async () => {
    component.selectPerSheet(9);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.perSheet()).toBe(9);
    expect(perSheetButton(9).disabled).toBe(false);

    component.onBookletToggle({
      target: { checked: true },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.perSheet()).toBe(2);
    expect(perSheetButton(9).disabled).toBe(true);
    expect(perSheetButton(16).disabled).toBe(true);
    expect(perSheetButton(8).disabled).toBe(false);
    expect(bindingButton('long')).not.toBeNull();
    expect(bindingButton('long')?.getAttribute('aria-pressed')).toBe('true');
  });

  it('sends exactly the manifest option keys', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectPaper('Letter');
    component.selectOrientation('landscape');
    component.onBorderToggle({ target: { checked: true } } as unknown as Event);
    component.onBookletToggle({
      target: { checked: true },
    } as unknown as Event);
    component.selectBinding('short');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.nup');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      perSheet: 2,
      paper: 'Letter',
      orientation: 'landscape',
      border: true,
      booklet: true,
      binding: 'short',
    });
  });

  it('accepts the paper select through the DOM', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    const select = fixture.nativeElement.querySelector(
      '#pdf-nup-paper',
    ) as HTMLSelectElement;
    select.value = 'A3';
    select.dispatchEvent(new Event('change'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.paper()).toBe('A3');
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain('Más páginas');
    expect(fixture.nativeElement.textContent).toContain('Páginas por hoja');
  });
});
