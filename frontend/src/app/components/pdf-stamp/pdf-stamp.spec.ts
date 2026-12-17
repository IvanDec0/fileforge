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

import { PdfStamp } from './pdf-stamp';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('PdfStamp', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfStamp>;
  let component: PdfStamp;
  let wailsSpy: MockedObject<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_stamped.pdf'),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string, pageCount = 3): FileInfo {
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

  function changeEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function modeButton(mode: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-mode="${mode}"]`,
    ) as HTMLButtonElement;
  }

  function anchorButton(anchor: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-anchor="${anchor}"]`,
    ) as HTMLButtonElement;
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
      openFileDialog: vi.fn().mockName('Wails.openFileDialog'),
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
      jobId: 'job-stamp',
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
      jobId: 'job-stamp',
    });
    wailsSpy.openPath.mockResolvedValue({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    wailsSpy.openFileDialog.mockResolvedValue('');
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
      imports: [PdfStamp],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfStamp);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the page-number defaults and the live example', () => {
    expect(modeButton('pageNumbers').getAttribute('aria-selected')).toBe(
      'true',
    );
    expect(component.primaryLabel()).toBe('Add PDFs to stamp');
    expect(component.liveExample()).toBe('1');
    expect(component.canRun()).toBe(false);
    expect(
      (
        fixture.nativeElement.querySelector(
          '#pdf-stamp-pages',
        ) as HTMLInputElement
      ).value,
    ).toBe('');
  });

  it('sends exactly the Bates option keys', async () => {
    component.onPathsSelected(['/tmp/in/case.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectMode('bates');
    component.onPrefixInput(changeEvent('ABC'));
    component.onPaddingInput(changeEvent('4'));
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.stamp');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      mode: 'bates',
      pageSelection: '',
      anchor: 'br',
      fontSize: 10,
      color: '#000000',
      opacity: 1,
      margin: 24,
      prefix: 'ABC',
      suffix: '',
      separator: '-',
      padding: 4,
      startNumber: 1,
    });
    expect(component.liveExample()).toBe('ABC-0001');
  });

  it('moves the anchor with the 3x3 picker', async () => {
    component.onPathsSelected(['/tmp/in/case.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    expect(
      (fixture.nativeElement as HTMLElement).querySelectorAll('[data-anchor]')
        .length,
    ).toBe(9);
    expect(anchorButton('bc').getAttribute('aria-pressed')).toBe('true');

    anchorButton('tl').click();
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(anchorButton('tl').getAttribute('aria-pressed')).toBe('true');
    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['anchor']).toBe('tl');
  });

  it('validates the page range against the inspected page count', async () => {
    component.onPathsSelected(['/tmp/in/case.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onPagesInput(changeEvent('5'));
    detectChanges(fixture);

    expect(component.pageError()).toContain('3');
    expect(component.canRun()).toBe(false);

    component.onPagesInput(changeEvent('1-2'));
    detectChanges(fixture);

    expect(component.pageError()).toBe('');
    expect(component.canRun()).toBe(true);
  });

  it('requires an image for the image stamp and rejects other formats', async () => {
    component.onPathsSelected(['/tmp/in/case.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectMode('imageStamp');
    detectChanges(fixture);

    expect(component.imageError()).toBe('Choose a PNG or JPEG image.');
    expect(component.canRun()).toBe(false);

    component.setImage('/tmp/signature.gif');
    expect(component.imageError()).toBe(
      'The stamp image must be a PNG or JPEG file.',
    );

    component.setImage('/tmp/signature.png');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.imageError()).toBe('');
    expect(component.canRun()).toBe(true);
    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['imagePath']).toBe('/tmp/signature.png');
    expect(request.options['scale']).toBe(0.25);
  });

  it('switches the watermark placement and explains repeated text', async () => {
    component.onPathsSelected(['/tmp/in/case.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.selectMode('watermark');
    detectChanges(fixture);

    expect(component.placement()).toBe('watermark');
    expect(component.liveExample()).toBe('CONFIDENTIAL');

    component.selectPlacement('stamp');
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.options['placement']).toBe('stamp');
    expect(request.options['repeat']).toBe(false);
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain('Bates y sellos');
    expect(fixture.nativeElement.textContent).toContain('Números de página');
  });
});
