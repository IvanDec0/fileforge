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

import { DocToMarkdown, fidelityRowFromItem } from './doc-to-markdown';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  JobResultItem,
  JobStatusResponse,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('DocToMarkdown', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<DocToMarkdown>;
  let component: DocToMarkdown;
  let wailsSpy: MockedObject<Wails>;
  let tesseractAvailable: boolean;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: `/tmp/out/${inputPath
          .split('/')
          .pop()
          ?.replace(/\.[^.]+$/, '')}.md`,
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: { ...request.options },
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split('/').pop() ?? path,
      directory: '/tmp/in',
      extension: path.split('.').pop() ?? '',
      sizeBytes: 2048,
      kind: 'document',
      exists: true,
    };
  }

  function terminalStatus(
    jobId: string,
    items: JobResultItem[],
  ): JobStatusResponse {
    const result: JobResult = {
      jobId,
      success: true,
      message: 'done',
      toolId: 'tool.doc.to_markdown',
      status: 'success',
      progress: { current: 100, total: 100, stage: 'done', message: 'Done' },
      items,
      startedAt: 1,
      endedAt: 2,
    };

    return { success: true, message: 'done', found: true, result };
  }

  function latestPlanRequest(): JobRequest {
    return vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
  }

  function headingButton(style: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-heading="${style}"]`,
    ) as HTMLButtonElement;
  }

  function tableButton(style: string): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      `[data-table="${style}"]`,
    ) as HTMLButtonElement;
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
    tesseractAvailable = true;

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
        files: paths.map(fileInfo),
      }),
    );
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-markdown',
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
      jobId: 'job-markdown',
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
            id: 'tesseract',
            label: 'tesseract',
            available: tesseractAvailable,
            required: true,
            detail: '',
            suggestion: '',
          },
          {
            id: 'pdftotext',
            label: 'pdftotext',
            available: true,
            required: false,
            detail: '',
            suggestion: '',
          },
        ],
        ocrLanguages: [],
      } as never),
    );

    await TestBed.configureTestingModule({
      imports: [DocToMarkdown],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(DocToMarkdown);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('sends the manifest defaults and switches heading and table styles', async () => {
    component.onPathsSelected(['/tmp/in/report.docx']);
    await vi.advanceTimersByTimeAsync(0);

    let request = latestPlanRequest();
    expect(request.toolId).toBe('tool.doc.to_markdown');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      extractImages: true,
      headingStyle: 'atx',
      tableStyle: 'pipe',
      frontMatter: false,
      ocrScannedPdf: false,
      writeReport: false,
      maxPages: 2000,
    });

    headingButton('setext').click();
    await vi.advanceTimersByTimeAsync(0);
    request = latestPlanRequest();
    expect(request.options['headingStyle']).toBe('setext');

    tableButton('html').click();
    await vi.advanceTimersByTimeAsync(0);
    request = latestPlanRequest();
    expect(request.options['tableStyle']).toBe('html');
  });

  it('hints that unsupported files are rejected before a plan', async () => {
    component.onPathsSelected(['/tmp/in/notes.rtf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.selectedPaths()).toEqual([]);
    expect(component.canRun()).toBe(false);

    component.onPathsSelected(['/tmp/in/report.epub']);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.selectedPaths()).toEqual(['/tmp/in/report.epub']);
  });

  it('warns about OCR only while the toggle is on', async () => {
    component.onPathsSelected(['/tmp/in/scan.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    let element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-ocr-warning]')).toBeNull();

    const toggle = element.querySelector('#doc-md-ocr') as HTMLInputElement;
    toggle.checked = true;
    toggle.dispatchEvent(new Event('change'));
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-ocr-warning]')?.textContent).toContain(
      'OCR runs locally',
    );
    expect(latestPlanRequest().options['ocrScannedPdf']).toBe(true);
  });

  it('warns when OCR is enabled without tesseract installed', async () => {
    tesseractAvailable = false;
    fixture.destroy();
    fixture = TestBed.createComponent(DocToMarkdown);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.onOCRToggle({
      target: { checked: true },
    } as unknown as Event);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-ocr-missing]')?.textContent).toContain(
      'tesseract is not installed',
    );
  });

  it('clamps the PDF page limit to the supported range', async () => {
    component.onPathsSelected(['/tmp/in/report.pdf']);
    await vi.advanceTimersByTimeAsync(0);

    component.onMaxPagesChange({
      target: { value: '99999' },
    } as unknown as Event);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.maxPages()).toBe(2000);
    expect(latestPlanRequest().options['maxPages']).toBe(2000);

    component.onMaxPagesChange({ target: { value: '0' } } as unknown as Event);
    await vi.advanceTimersByTimeAsync(0);
    expect(component.maxPages()).toBe(1);
  });

  it('renders the fidelity report per input with counts and warnings', async () => {
    wailsSpy.getJobStatus.mockResolvedValue(
      terminalStatus('job-markdown', [
        {
          inputPath: '/tmp/in/report.docx',
          outputPath: '/tmp/out/report.md',
          outputs: ['/tmp/out/report.md'],
          outputCount: 1,
          success: true,
          message: 'Exported to Markdown',
          details: {
            sourceFormat: 'docx',
            counts: {
              headings: 3,
              tables: 1,
              images: 2,
              links: 4,
              lists: 2,
              codeBlocks: 0,
            },
            imagesWritten: 2,
            warnings: ['Lists and numbering are not preserved.'],
          },
        },
        {
          inputPath: '/tmp/in/broken.epub',
          outputPath: '/tmp/out/broken.md',
          success: false,
          message: 'the EPUB is not readable',
        },
      ]),
    );

    component.onPathsSelected(['/tmp/in/report.docx', '/tmp/in/broken.epub']);
    await vi.advanceTimersByTimeAsync(0);
    component.run();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(component.terminalJob()?.status).toBe('success');
    expect(element.querySelectorAll('[data-report-for]').length).toBe(2);

    const report = element.querySelector(
      '[data-report-for="report.docx"]',
    ) as HTMLElement;
    expect(report.textContent).toContain('docx');
    expect(report.textContent).toContain('Headings');
    expect(report.textContent).toContain('3');
    expect(report.textContent).toContain(
      'Lists and numbering are not preserved.',
    );

    const failed = element.querySelector(
      '[data-report-for="broken.epub"]',
    ) as HTMLElement;
    expect(failed.textContent).toContain('the EPUB is not readable');
  });

  it('reads counts and warnings defensively from item details', () => {
    const empty = fidelityRowFromItem(
      {
        inputPath: '/tmp/in/file.txt',
        outputPath: '/tmp/out/file.md',
        success: true,
        message: 'ok',
        details: null,
      },
      0,
    );
    expect(empty.counts).toEqual({
      headings: 0,
      tables: 0,
      images: 0,
      links: 0,
      lists: 0,
      codeBlocks: 0,
    });
    expect(empty.warnings).toEqual([]);

    const bad = fidelityRowFromItem(
      {
        inputPath: '/tmp/in/file.html',
        outputPath: '/tmp/out/file.md',
        success: true,
        message: 'ok',
        details: { counts: 'nope', warnings: [1, 'kept'] },
      },
      1,
    );
    expect(bad.counts.headings).toBe(0);
    expect(bad.warnings).toEqual(['kept']);
  });
});
