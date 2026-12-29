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
import { EMPTY, Subject } from 'rxjs';

import { PdfRedact } from './pdf-redact';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  PlanJobResponse,
  RedactPreviewFile,
  RedactPreviewResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('PdfRedact', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<PdfRedact>;
  let component: PdfRedact;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_redacted$&'),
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
    return {
      path,
      name: path.split('/').pop() ?? path,
      directory: '/tmp/in',
      extension: 'pdf',
      sizeBytes: 4096,
      pageCount: 2,
      kind: 'pdf',
      exists: true,
    };
  }

  function previewFile(
    path: string,
    overrides: Partial<RedactPreviewFile> = {},
  ): RedactPreviewFile {
    return {
      path,
      name: path.split('/').pop() ?? path,
      pageCount: 2,
      targetCount: 1,
      matchCount: 1,
      truncated: false,
      matches: [
        {
          page: 1,
          target: 0,
          startGlyph: 0,
          endGlyph: 6,
          text: 'SECRET',
          x1: 10,
          y1: 20,
          x2: 60,
          y2: 32,
        },
      ],
      pages: [1],
      warnings: [],
      error: null,
      ...overrides,
    };
  }

  function previewResponse(
    paths: string[],
    overrides: (path: string) => Partial<RedactPreviewFile> = () => ({}),
  ): RedactPreviewResponse {
    return {
      success: true,
      message: 'redaction previewed',
      results: paths.map((path) => previewFile(path, overrides(path))),
      error: null,
    };
  }

  function checkedEvent(checked: boolean): Event {
    return { target: { checked } } as unknown as Event;
  }

  function valueEvent(value: string): Event {
    return { target: { value } } as unknown as Event;
  }

  function primaryButton(): HTMLButtonElement {
    return fixture.nativeElement.querySelector(
      '[data-redact-run]',
    ) as HTMLButtonElement;
  }

  async function settle(): Promise<void> {
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(400);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
  }

  async function addTermsFile(terms = 'SECRET'): Promise<void> {
    component.onPathsSelected(['/tmp/in/secret.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    component.onTermsInput(valueEvent(terms));
    await settle();
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
    wailsSpy = {
      planJob: vi.fn().mockName('Wails.planJob'),
      previewRedaction: vi.fn().mockName('Wails.previewRedaction'),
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
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
    } as unknown as MockedObject<Wails>;

    jobStateSubject = new Subject<JobResult>();
    (
      wailsSpy as unknown as {
        jobState$: unknown;
      }
    ).jobState$ = jobStateSubject.asObservable();
    (
      wailsSpy as unknown as {
        jobProgress$: unknown;
      }
    ).jobProgress$ = EMPTY;

    wailsSpy.planJob.mockImplementation((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.previewRedaction.mockImplementation((paths: string[]) =>
      Promise.resolve(previewResponse(paths)),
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
      jobId: 'job-redact',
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
      jobId: 'job-redact',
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
      imports: [PdfRedact],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfRedact);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders the redaction form and empty preview state', () => {
    expect(fixture.nativeElement.querySelector('h1.page-title')).not.toBeNull();
    expect(
      fixture.nativeElement.querySelector('[data-preview-empty]'),
    ).not.toBeNull();
    expect(primaryButton().disabled).toBe(true);
  });

  it('previews matches after files and targets are entered', async () => {
    component.onPathsSelected(['/tmp/in/secret.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    component.onTermsInput(valueEvent('SECRET\n  ACCOUNT  \n\n'));
    await settle();

    expect(wailsSpy.previewRedaction).toHaveBeenCalledTimes(1);
    const [paths, options] = vi.mocked(wailsSpy.previewRedaction).mock
      .lastCall!;
    expect(paths).toEqual(['/tmp/in/secret.pdf']);
    expect(options).toMatchObject({
      terms: 'SECRET\n  ACCOUNT  \n\n',
      useRegex: false,
      regions: '',
      pages: '',
      stripHiddenLayers: false,
      removeUnsupportedImages: false,
      removeUnsupportedInlineImages: false,
    });

    const card = fixture.nativeElement.querySelector(
      '[data-preview-path="/tmp/in/secret.pdf"]',
    ) as HTMLElement;
    expect(card).not.toBeNull();
    expect(card.textContent).toContain('1 match');
    expect(card.querySelectorAll('[data-preview-match]').length).toBe(1);
    expect(card.textContent).toContain('SECRET');
    expect(card.textContent).toContain('Page 1 · target 1');
    expect(primaryButton().disabled).toBe(false);
  });

  it('bounds the preview list and shows truncation and warnings', async () => {
    const matches = Array.from({ length: 25 }, (_, index) => ({
      page: 1,
      target: 0,
      startGlyph: index * 7,
      endGlyph: index * 7 + 6,
      text: 'SECRET',
      x1: 0,
      y1: 0,
      x2: 10,
      y2: 10,
    }));
    wailsSpy.previewRedaction.mockResolvedValueOnce({
      success: true,
      message: 'ok',
      results: [
        previewFile('/tmp/in/secret.pdf', {
          matchCount: 250,
          truncated: true,
          matches,
          warnings: ['Preview lists glyphs intersecting region targets only.'],
        }),
      ],
      error: null,
    });
    await addTermsFile();

    const card = fixture.nativeElement.querySelector(
      '[data-preview-path="/tmp/in/secret.pdf"]',
    ) as HTMLElement;
    expect(card.querySelectorAll('[data-preview-match]').length).toBe(20);
    expect(card.querySelector('[data-preview-more]')?.textContent ?? '').toContain(
      '5 more',
    );
    expect(
      card.querySelector('[data-preview-truncated]')?.textContent ?? '',
    ).toContain('first 25 of 250');
    expect(card.textContent).toContain('Preview lists glyphs');
  });

  it('flags preview errors and no-match files and disables running', async () => {
    wailsSpy.previewRedaction.mockResolvedValueOnce({
      success: true,
      message: 'ok',
      results: [
        previewFile('/tmp/in/encrypted.pdf', {
          matchCount: 0,
          matches: [],
          pages: [],
          error: {
            code: 'PDF_REDACT_ENCRYPTED',
            message: 'the PDF is encrypted',
          },
        }),
        previewFile('/tmp/in/nomatch.pdf', {
          matchCount: 0,
          matches: [],
          pages: [],
        }),
      ],
      error: null,
    });
    component.onPathsSelected([
      '/tmp/in/encrypted.pdf',
      '/tmp/in/nomatch.pdf',
    ]);
    await vi.advanceTimersByTimeAsync(0);
    component.onTermsInput(valueEvent('SECRET'));
    await settle();

    const encrypted = fixture.nativeElement.querySelector(
      '[data-preview-path="/tmp/in/encrypted.pdf"]',
    ) as HTMLElement;
    expect(encrypted.querySelector('[data-preview-file-error]')).not.toBeNull();
    expect(encrypted.textContent).toContain('PDF_REDACT_ENCRYPTED');
    const nomatch = fixture.nativeElement.querySelector(
      '[data-preview-path="/tmp/in/nomatch.pdf"]',
    ) as HTMLElement;
    expect(nomatch.querySelector('[data-preview-no-match]')).not.toBeNull();
    expect(component.helperText()).toContain('No selected PDF has a text match');
    expect(primaryButton().disabled).toBe(true);

    wailsSpy.previewRedaction.mockResolvedValueOnce({
      success: false,
      message: 'options.terms line 1 is not a valid regular expression',
      results: [],
      error: {
        code: 'PDF_REDACT_INVALID_TARGET',
        message: 'options.terms line 1 is not a valid regular expression',
      },
    });
    component.onUseRegexChange(checkedEvent(true));
    await settle();
    expect(fixture.nativeElement.querySelector('[data-preview-error]')).not.toBeNull();
    expect(
      fixture.nativeElement.querySelector('[data-preview-error]')?.textContent ??
        '',
    ).toContain('PDF_REDACT_INVALID_TARGET');
    expect(primaryButton().disabled).toBe(true);
  });

  it('asks for irreversible confirmation before running and cancels safely', async () => {
    await addTermsFile();
    const trigger = primaryButton();
    trigger.focus();
    trigger.click();
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);

    const element = fixture.nativeElement as HTMLElement;
    const dialog = element.querySelector(
      '[data-redact-confirm]',
    ) as HTMLElement;
    expect(dialog).not.toBeNull();
    expect(dialog.getAttribute('aria-modal')).toBe('true');
    expect(dialog.textContent).toContain('permanently');
    expect(dialog.textContent).toContain('cannot be undone');
    expect(dialog.textContent).toContain('metadata, annotations');
    expect(component.confirmOpen()).toBe(true);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();

    const cancel = dialog.querySelector(
      '[data-redact-confirm-cancel]',
    ) as HTMLButtonElement;
    expect(document.activeElement).toBe(cancel);

    cancel.click();
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
    expect(component.confirmOpen()).toBe(false);
    expect(element.querySelector('[data-redact-confirm]')).toBeNull();
    expect(document.activeElement).toBe(trigger);
  });

  it('cancels the confirmation on Escape', async () => {
    await addTermsFile();
    primaryButton().click();
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    const dialog = fixture.nativeElement.querySelector(
      '[data-redact-confirm]',
    ) as HTMLElement;
    const escape = new KeyboardEvent('keydown', {
      key: 'Escape',
      bubbles: true,
      cancelable: true,
    });
    dialog.dispatchEvent(escape);
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    expect(escape.defaultPrevented).toBe(true);
    expect(component.confirmOpen()).toBe(false);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('runs once with the options after confirmation', async () => {
    await addTermsFile('SECRET');
    component.onRegionsInput(valueEvent('1,10,20,30,40'));
    component.onPagesInput(valueEvent('1-2'));
    component.onUseRegexChange(checkedEvent(true));
    component.onStripHiddenLayersChange(checkedEvent(true));
    component.onRemoveUnsupportedImagesChange(checkedEvent(true));
    component.onRemoveUnsupportedInlineImagesChange(checkedEvent(true));
    await settle();

    expect(component.canRun()).toBe(true);
    primaryButton().click();
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    const accept = fixture.nativeElement.querySelector(
      '[data-redact-confirm-accept]',
    ) as HTMLButtonElement;
    expect(accept).not.toBeNull();
    accept.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.redact');
    expect(request.mode).toBe('single');
    expect(request.options).toEqual({
      terms: 'SECRET',
      useRegex: true,
      regions: '1,10,20,30,40',
      pages: '1-2',
      stripHiddenLayers: true,
      removeUnsupportedImages: true,
      removeUnsupportedInlineImages: true,
    });
    expect(localStorage.getItem('ff-tool-options:tool.pdf.redact')).toBeNull();
    expect(localStorage.getItem('ff-last-request:tool.pdf.redact')).toBeNull();
    expect(JSON.stringify(localStorage)).not.toContain('SECRET');
    expect(component.confirmOpen()).toBe(false);
    component.reset();
  });

  it('sends advanced option changes to the preview and planner', async () => {
    await addTermsFile();
    component.onStripHiddenLayersChange(checkedEvent(true));
    component.onRemoveUnsupportedImagesChange(checkedEvent(true));
    component.onRemoveUnsupportedInlineImagesChange(checkedEvent(true));
    await settle();

    const previewOptions = vi.mocked(wailsSpy.previewRedaction).mock
      .lastCall![1];
    expect(previewOptions).toMatchObject({
      stripHiddenLayers: true,
      removeUnsupportedImages: true,
      removeUnsupportedInlineImages: true,
    });
    const planRequest = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(planRequest.options).toMatchObject({
      stripHiddenLayers: true,
      removeUnsupportedImages: true,
      removeUnsupportedInlineImages: true,
    });
  });

  it('adopts terminal job details into the redaction report panel', async () => {
    const request: JobRequest = {
      toolId: 'tool.pdf.redact',
      mode: 'single',
      inputPaths: ['/tmp/in/secret.pdf'],
      outputDir: '',
      options: { terms: 'SECRET' },
    };
    component.onRunAgainStarted({
      jobId: 'job-redact-raw',
      request,
      plan: planResponse(request),
    });
    jobStateSubject.next({
      jobId: 'job-redact-raw',
      success: true,
      message: 'done',
      toolId: 'tool.pdf.redact',
      status: 'success',
      progress: { current: 1, total: 1, stage: 'success', message: 'done' },
      items: [
        {
          inputPath: '/tmp/in/secret.pdf',
          outputPath: '/tmp/in/secret_redacted.pdf',
          outputs: ['/tmp/in/secret_redacted.pdf'],
          outputCount: 1,
          success: true,
          message: 'PDF redacted',
          details: {
            outputPath: '/tmp/in/secret_redacted.pdf',
            pages: 2,
            targets: 1,
            matched: 1,
            glyphsRemoved: 6,
            textOpsRewritten: 1,
            pathsNeutralized: 0,
            imagesRemoved: 0,
            imagesBlanked: 0,
            formsRedacted: 0,
            removedAnnotations: 2,
            removedAttachments: 1,
            removedFormFields: 3,
            removedJavaScript: 1,
            removedThumbnails: 1,
            verified: true,
            verification: { passed: true },
            secondaryTextCheck: 'passed',
            warnings: ['outlines-dropped: outline tree dropped'],
          },
        },
      ],
      startedAt: 1,
      endedAt: 2,
    });
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.terminalJob()?.status).toBe('success');
    const panel = fixture.nativeElement.querySelector(
      '[data-redact-results]',
    ) as HTMLElement;
    expect(panel).not.toBeNull();
    expect(panel.textContent).toContain('Verified');
    expect(panel.textContent).toContain('Glyphs removed: 6');
    expect(panel.textContent).toContain('2 annotations');
    expect(panel.textContent).toContain('Secondary text check: Passed');
    expect(panel.textContent).toContain('outline tree dropped');
    expect(panel.textContent).toContain('/tmp/in/secret_redacted.pdf');
    await vi.advanceTimersByTimeAsync(400);
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    await addTermsFile('SECRETO');

    expect(fixture.nativeElement.textContent).toContain('Censurar PDF');
    expect(fixture.nativeElement.textContent).toContain(
      'Objetivos de censura',
    );
    expect(fixture.nativeElement.textContent).toContain('Vista previa');
  });
});
