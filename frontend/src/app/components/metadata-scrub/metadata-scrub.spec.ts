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

import { MetadataScrub } from './metadata-scrub';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  JobResult,
  MetadataCategory,
  MetadataInspectResponse,
  MetadataInspectResult,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('MetadataScrub', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  let fixture: ComponentFixture<MetadataScrub>;
  let component: MetadataScrub;
  let wailsSpy: MockedObject<Wails>;
  let jobStateSubject: Subject<JobResult>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(/\.[^./\\]+$/, '_clean$&'),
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
      extension: path.split('.').pop() ?? '',
      sizeBytes: 4096,
      kind: 'image',
      exists: true,
    };
  }

  function inspection(
    path: string,
    overrides: Partial<MetadataInspectResult> = {},
  ): MetadataInspectResult {
    return {
      path,
      name: path.split('/').pop() ?? path,
      format: 'image-jpeg',
      supported: true,
      scrubSupported: true,
      clean: false,
      categories: [
        {
          id: 'image.exif',
          count: 2,
          items: [
            { key: 'make', value: 'FixtureCam' },
            { key: 'model', value: 'Model Sentinel' },
          ],
        },
      ],
      warnings: [],
      ...overrides,
    };
  }

  function inspectResponse(
    paths: string[],
    overrides: (path: string) => Partial<MetadataInspectResult> = () => ({}),
  ): MetadataInspectResponse {
    return {
      success: true,
      message: 'metadata inspected',
      results: paths.map((path) => inspection(path, overrides(path))),
    };
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
    wailsSpy = {
      planJob: vi.fn().mockName('Wails.planJob'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
      inspectMetadata: vi.fn().mockName('Wails.inspectMetadata'),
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
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map((path) => fileInfo(path)),
      }),
    );
    wailsSpy.inspectMetadata.mockImplementation((paths: string[]) =>
      Promise.resolve(inspectResponse(paths)),
    );
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-metadata',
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
      jobId: 'job-metadata',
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
      imports: [MetadataScrub],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(MetadataScrub);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts with privacy-max defaults and every keep option disabled', () => {
    expect(component.activeOptionCount()).toBe(0);
    expect(component.outputBadge()).toBe('Privacy max');
    const checkboxes = fixture.nativeElement.querySelectorAll(
      '[data-metadata-option]',
    ) as NodeListOf<HTMLInputElement>;
    expect(checkboxes.length).toBe(15);
    for (const checkbox of Array.from(checkboxes)) {
      expect(checkbox.checked).toBe(false);
    }
  });

  it('queues files, inspects them and renders bounded category findings', async () => {
    const manyItems = Array.from({ length: 12 }, (_, index) => ({
      key: `field-${index}`,
      value: `value-${index}`,
    }));
    const categories: MetadataCategory[] = [
      {
        id: 'image.exif',
        count: 12,
        items: manyItems,
      },
      {
        id: 'image.gps',
        count: 1,
        items: [{ key: 'latitude', value: '37.774900' }],
        risk: true,
      },
    ];
    wailsSpy.inspectMetadata.mockResolvedValueOnce({
      success: true,
      message: 'ok',
      results: [
        inspection('/tmp/in/photo.jpg', {
          categories,
          warnings: ['EXIF differs from XMP'],
        }),
      ],
    });

    component.onPathsSelected(['/tmp/in/photo.jpg']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.inspectMetadata).toHaveBeenCalledWith([
      '/tmp/in/photo.jpg',
    ]);
    const card = fixture.nativeElement.querySelector(
      '[data-inspector-path="/tmp/in/photo.jpg"]',
    ) as HTMLElement;
    expect(card).not.toBeNull();
    expect(card.textContent).toContain('EXIF');
    expect(card.textContent).toContain('GPS');
    expect(card.textContent).toContain('Risk');
    expect(card.querySelectorAll('[data-category="image.exif"] li').length).toBe(
      8,
    );
    expect(
      card.querySelector('[data-category="image.exif"] [data-category-more]')
        ?.textContent ?? '',
    ).toContain('+4 more');
    expect(
      card.querySelector('[data-category="image.exif"] [data-category-count]')
        ?.textContent ?? '',
    ).toContain('12');
    expect(card.textContent).toContain('EXIF differs from XMP');
  });

  it('shows loading, error, unsupported and clean inspector states', async () => {
    let resolveInspection:
      | ((value: MetadataInspectResponse) => void)
      | undefined;
    const pending = new Promise<MetadataInspectResponse>((resolve) => {
      resolveInspection = resolve;
    });
    wailsSpy.inspectMetadata.mockReturnValueOnce(pending);

    component.onPathsSelected(['/tmp/in/secret.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(
      fixture.nativeElement.querySelector('[data-inspector-loading]'),
    ).not.toBeNull();
    expect(
      fixture.nativeElement.querySelector(
        '[data-inspector-path="/tmp/in/secret.pdf"] [data-inspector-state="loading"]',
      ),
    ).not.toBeNull();

    resolveInspection?.({
      success: true,
      message: 'ok',
      results: [
        inspection('/tmp/in/secret.pdf', {
          format: 'pdf',
          scrubSupported: false,
          clean: false,
          categories: [
            {
              id: 'pdf.encryption',
              count: 1,
              items: [{ key: 'status', value: 'encrypted' }],
              risk: true,
              retained: true,
            },
          ],
          error: {
            code: 'METADATA_ENCRYPTED',
            message: 'the PDF is encrypted',
          },
        }),
      ],
    });
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const card = fixture.nativeElement.querySelector(
      '[data-inspector-path="/tmp/in/secret.pdf"]',
    ) as HTMLElement;
    expect(
      card.querySelector('[data-inspector-error]')?.textContent ?? '',
    ).toContain('METADATA_ENCRYPTED');
    expect(
      card.querySelector('[data-inspector-error-code]')?.textContent ?? '',
    ).toContain('METADATA_ENCRYPTED');
    expect(
      card.querySelector('[data-inspector-unsupported]')?.textContent ?? '',
    ).toContain('Scrub unavailable');
    expect(card.querySelector('[data-category="pdf.encryption"]')).not.toBeNull();

    wailsSpy.inspectMetadata.mockResolvedValueOnce(
      inspectResponse(['/tmp/in/clean.png'], () => ({
        format: 'image-png',
        clean: true,
        categories: [],
      })),
    );
    component.removeFile('/tmp/in/secret.pdf');
    component.onPathsSelected(['/tmp/in/clean.png']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(
      fixture.nativeElement.querySelector(
        '[data-inspector-path="/tmp/in/clean.png"] [data-inspector-clean]',
      )?.textContent ?? '',
    ).toContain('No metadata found');
  });

  it('sends the selected options to the planner and updates the badge', async () => {
    component.onPathsSelected(['/tmp/in/photo.jpg']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const checkbox = fixture.nativeElement.querySelector(
      '[data-metadata-option="keepEXIF"]',
    ) as HTMLInputElement;
    checkbox.checked = true;
    checkbox.dispatchEvent(new Event('change'));
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    expect(component.isOptionEnabled('keepEXIF')).toBe(true);
    expect(component.activeOptionCount()).toBe(1);
    expect(component.outputBadge()).toBe('1 keep option(s)');

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.metadata.scrub');
    expect(request.options).toMatchObject({
      keepEXIF: true,
      keepXMP: false,
      stripICC: false,
      keepAnnotations: false,
      keepCoreProperties: false,
    });
    expect(request.mode).toBe('single');
  });

  it('plans clean copies and runs the scrub job with its options', async () => {
    component.onPathsSelected(['/tmp/in/photo.jpg', '/tmp/in/doc.docx']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const planRequest = vi.mocked(wailsSpy.planJob).mock
      .lastCall![0] as JobRequest;
    expect(planRequest.mode).toBe('batch');
    expect(planRequest.inputPaths).toEqual([
      '/tmp/in/photo.jpg',
      '/tmp/in/doc.docx',
    ]);

    await component.run();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.runJob).toHaveBeenCalledTimes(1);
    const runRequest = vi.mocked(wailsSpy.runJob).mock.lastCall![0] as JobRequest;
    expect(runRequest.toolId).toBe('tool.metadata.scrub');
    expect(runRequest.inputPaths).toEqual([
      '/tmp/in/photo.jpg',
      '/tmp/in/doc.docx',
    ]);
    expect(runRequest.options).toMatchObject({
      keepEXIF: false,
      keepXMP: false,
      keepComments: false,
      keepRevisions: false,
    });
  });

  it('rejects unsupported extensions and shows the localized notice', async () => {
    component.onPathsSelected(['/tmp/in/notes.txt', '/tmp/in/photo.jpg']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.selectedPaths()).toEqual(['/tmp/in/photo.jpg']);
    expect(component.notice()?.text).toContain("wasn't added");
    expect(component.notice()?.text).toContain('notes.txt');
  });

  it('adopts terminal results from a job state event', async () => {
    const request: JobRequest = {
      toolId: 'tool.metadata.scrub',
      mode: 'single',
      inputPaths: ['/tmp/in/photo.jpg'],
      outputDir: '',
      options: {},
    };
    component.onRunAgainStarted({
      jobId: 'job-metadata-raw',
      request,
      plan: planResponse(request),
    });
    jobStateSubject.next({
      jobId: 'job-metadata-raw',
      success: true,
      message: 'done',
      toolId: 'tool.metadata.scrub',
      status: 'success',
      progress: { current: 1, total: 1, stage: 'success', message: 'done' },
      items: [
        {
          inputPath: '/tmp/in/photo.jpg',
          outputPath: '/tmp/in/photo_clean.jpg',
          outputs: ['/tmp/in/photo_clean.jpg'],
          outputCount: 1,
          success: true,
          message: 'Removed 3 metadata finding(s)',
          details: {
            format: 'image-jpeg',
            removedCount: 3,
            clean: false,
          },
        },
      ],
      startedAt: 1,
      endedAt: 2,
    });
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.terminalJob()?.status).toBe('success');
    expect(fixture.nativeElement.textContent).toContain('photo_clean.jpg');
  });

  it('renders the page copy and category labels in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    wailsSpy.inspectMetadata.mockResolvedValueOnce({
      success: true,
      message: 'ok',
      results: [
        inspection('/tmp/in/photo.jpg', {
          categories: [
            {
              id: 'image.gps',
              count: 1,
              items: [{ key: 'latitude', value: '37.774900' }],
              risk: true,
            },
          ],
        }),
      ],
    });
    component.onPathsSelected(['/tmp/in/photo.jpg']);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain(
      'Inspeccionar y limpiar',
    );
    expect(fixture.nativeElement.textContent).toContain('Privacidad máxima');
    expect(fixture.nativeElement.textContent).toContain('GPS');
    expect(fixture.nativeElement.textContent).toContain('Riesgo');
  });
});
