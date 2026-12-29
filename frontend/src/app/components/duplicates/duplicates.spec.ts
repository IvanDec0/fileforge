import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  type MockedObject,
  vi,
} from 'vitest';
import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Subject } from 'rxjs';

import {
  Duplicates,
  DUPLICATES_DEFAULT_MAX_FILES,
  DUPLICATES_DEFAULT_MIN_SIZE_KIB,
  type DuplicateScanMode,
} from './duplicates';
import { ClipboardService } from '../../services/clipboard.service';
import { PREFERENCES_STORAGE_KEY } from '../../services/preferences.service';
import {
  CleanupExecuteResponse,
  CleanupPlanResponse,
  DuplicateScanGroup,
  DuplicateScanProgressEvent,
  DuplicateScanState,
  DuplicateScanTotals,
  JobProgress,
  Wails,
} from '../../services/wails';
import { detectChanges, whenStable } from '../../../testing/fixture';

const EMPTY_TOTALS: DuplicateScanTotals = {
  filesScanned: 0,
  filesHashed: 0,
  filesProbed: 0,
  groups: 0,
  wastedBytes: 0,
  bytesScanned: 0,
  bytesHashed: 0,
  comparisons: 0,
};

const DONE_PROGRESS: JobProgress = {
  current: 0,
  total: 0,
  stage: 'done',
  message: '',
};

function sampleGroup(
  overrides: Partial<DuplicateScanGroup> = {},
): DuplicateScanGroup {
  return {
    hash: 'hash-a',
    sizeBytes: 1024,
    count: 2,
    wastedBytes: 1024,
    paths: ['/tmp/photos/a.bin', '/tmp/photos/b.bin'],
    ...overrides,
  };
}

function sampleScan(
  overrides: Partial<DuplicateScanState> = {},
): DuplicateScanState {
  return {
    scanId: 'scan_1',
    kind: 'duplicates',
    mode: 'exact',
    success: true,
    message: 'No duplicate files found',
    status: 'success',
    progress: DONE_PROGRESS,
    groups: [],
    similarGroups: [],
    bigFiles: [],
    folderRollup: [],
    brokenFiles: [],
    emptyFiles: [],
    emptyFolders: [],
    temporaryFiles: [],
    invalidSymlinks: [],
    badExtensions: [],
    totals: EMPTY_TOTALS,
    warnings: [],
    startedAt: Date.now() - 60000,
    endedAt: Date.now() - 30000,
    ...overrides,
  };
}

function sampleCleanupPlan(
  overrides: Partial<CleanupPlanResponse> = {},
): CleanupPlanResponse {
  return {
    success: true,
    message: 'Ready to move 1 item (1 KB) to the app Trash; undo is available from Trash and history.',
    scanId: 'scan_1',
    action: 'trash',
    items: [
      {
        path: '/tmp/photos/a.bin',
        kind: 'file',
        sizeBytes: 1024,
        modifiedAt: 1,
      },
    ],
    totalItems: 1,
    totalBytes: 1024,
    maxItems: 10000,
    warnings: [],
    ...overrides,
  };
}

function sampleCleanupResult(
  overrides: Partial<CleanupExecuteResponse> = {},
): CleanupExecuteResponse {
  return {
    success: true,
    message: 'Moved 1 item (1 KB) to the app Trash; restore from Trash and history.',
    scanId: 'scan_1',
    action: 'trash',
    trashed: [
      {
        path: '/tmp/photos/a.bin',
        kind: 'file',
        sizeBytes: 1024,
        modifiedAt: 1,
      },
    ],
    trashedCount: 1,
    trashedBytes: 1024,
    trashedDirs: 0,
    trashedSymlinks: 0,
    skipped: [],
    warnings: [],
    historyEntryId: 'cleanup_1',
    maxItems: 10000,
    ...overrides,
  };
}

const EMPTY_PLAN = {
  success: true,
  message: 'Ready',
  mode: 'exact',
  comparisons: 0,
  caps: {
    maxFiles: 20000,
    maxCandidates: 0,
    frameSamples: 0,
    maxDistance: 5,
    bigFilesLimit: 100,
    maxHashedBytes: 20 * 1024 * 1024 * 1024,
    maxProbeImageBytes: 256 * 1024 * 1024,
  },
  warnings: [],
};

describe('Duplicates', () => {
  let fixture: ComponentFixture<Duplicates>;
  let component: Duplicates;
  let wailsSpy: MockedObject<Wails>;
  let clipboardSpy: MockedObject<ClipboardService>;
  let progressSubject: Subject<DuplicateScanProgressEvent>;
  let stateSubject: Subject<DuplicateScanState>;

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function queryAll(selector: string): HTMLElement[] {
    return Array.from(
      fixture.nativeElement.querySelectorAll(selector),
    ) as HTMLElement[];
  }

  function text(selector: string): string {
    return (query(selector)?.textContent ?? '').replace(/\s+/g, ' ').trim();
  }

  function click(selector: string): void {
    const target = query<HTMLElement>(selector);
    if (!target) {
      throw new Error(`Missing element: ${selector}`);
    }
    target.click();
  }

  function setInput(selector: string, value: string): void {
    const input = query<HTMLInputElement>(selector);
    if (!input) {
      throw new Error(`Missing input: ${selector}`);
    }
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    detectChanges(fixture);
  }

  function setCheckbox(selector: string, checked: boolean): void {
    const input = query<HTMLInputElement>(selector);
    if (!input) {
      throw new Error(`Missing checkbox: ${selector}`);
    }
    input.checked = checked;
    input.dispatchEvent(new Event('change', { bubbles: true }));
    detectChanges(fixture);
  }

  async function open(scans: DuplicateScanState[] = []): Promise<void> {
    wailsSpy.listDuplicateScans.mockResolvedValue({
      success: true,
      message: 'scans listed',
      scans,
    });

    fixture = TestBed.createComponent(Duplicates);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);
  }

  async function addFolder(path: string): Promise<void> {
    wailsSpy.openDirectoryDialog.mockResolvedValue(path);
    click('.duplicates-add-folder');
    await whenStable(fixture);
    detectChanges(fixture);
  }

  beforeEach(async () => {
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);

    progressSubject = new Subject<DuplicateScanProgressEvent>();
    stateSubject = new Subject<DuplicateScanState>();

    wailsSpy = {
      listDuplicateScans: vi.fn().mockName('Wails.listDuplicateScans'),
      startDuplicateScan: vi.fn().mockName('Wails.startDuplicateScan'),
      previewDuplicateScan: vi.fn().mockName('Wails.previewDuplicateScan'),
      getDuplicateScan: vi.fn().mockName('Wails.getDuplicateScan'),
      cancelDuplicateScan: vi.fn().mockName('Wails.cancelDuplicateScan'),
      openDirectoryDialog: vi.fn().mockName('Wails.openDirectoryDialog'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
      getThumbnail: vi.fn().mockName('Wails.getThumbnail'),
      planCleanup: vi.fn().mockName('Wails.planCleanup'),
      executeCleanup: vi.fn().mockName('Wails.executeCleanup'),
      restoreJob: vi.fn().mockName('Wails.restoreJob'),
      getDiskUsageChildren: vi.fn().mockName('Wails.getDiskUsageChildren'),
    } as unknown as MockedObject<Wails>;

    wailsSpy.listDuplicateScans.mockResolvedValue({
      success: true,
      message: '',
      scans: [],
    });
    wailsSpy.getDuplicateScan.mockResolvedValue({
      success: false,
      message: 'scan not found',
      found: false,
    });
    wailsSpy.startDuplicateScan.mockResolvedValue({
      success: false,
      message: 'not started',
    });
    wailsSpy.previewDuplicateScan.mockResolvedValue({ ...EMPTY_PLAN });
    wailsSpy.getThumbnail.mockResolvedValue(null);
    wailsSpy.cancelDuplicateScan.mockResolvedValue({
      success: true,
      message: 'cancellation requested',
    });
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
    wailsSpy.revealInFolder.mockResolvedValue({ success: true, message: '' });
    wailsSpy.planCleanup.mockResolvedValue({
      success: false,
      code: 'unavailable',
      message: 'not mocked',
      action: 'trash',
      items: [],
      totalItems: 0,
      totalBytes: 0,
      maxItems: 10000,
      warnings: [],
    });
    wailsSpy.executeCleanup.mockResolvedValue({
      success: false,
      code: 'unavailable',
      message: 'not mocked',
      action: 'trash',
      trashed: [],
      trashedCount: 0,
      trashedBytes: 0,
      trashedDirs: 0,
      trashedSymlinks: 0,
      skipped: [],
      warnings: [],
      maxItems: 10000,
    });
    wailsSpy.restoreJob.mockResolvedValue({
      success: true,
      message: 'restored',
      moved: ['/tmp/photos/a.bin'],
      skipped: [],
    });
    wailsSpy.getDiskUsageChildren.mockResolvedValue({
      success: false,
      message: 'not mocked',
      code: 'unavailable',
      children: [],
    });

    clipboardSpy = {
      writeText: vi.fn().mockName('ClipboardService.writeText'),
    } as unknown as MockedObject<ClipboardService>;
    clipboardSpy.writeText.mockResolvedValue(true);

    (
      wailsSpy as unknown as {
        duplicateProgress$: unknown;
      }
    ).duplicateProgress$ = progressSubject.asObservable();
    (
      wailsSpy as unknown as {
        duplicateState$: unknown;
      }
    ).duplicateState$ = stateSubject.asObservable();

    await TestBed.configureTestingModule({
      imports: [Duplicates],
      providers: [
        provideZonelessChangeDetection(),
        { provide: Wails, useValue: wailsSpy },
        { provide: ClipboardService, useValue: clipboardSpy },
      ],
    }).compileComponents();
  });

  afterEach(() => {
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
  });

  it('starts from the backend defaults', async () => {
    await open();

    expect(DUPLICATES_DEFAULT_MIN_SIZE_KIB * 1024).toBe(4096);
    expect(DUPLICATES_DEFAULT_MAX_FILES).toBe(20000);
    expect(component.folders()).toEqual([]);
    expect(component.recursive()).toBe(true);
    expect(component.minSizeKiB()).toBe('4');
    expect(component.extensionsText()).toBe('');
    expect(component.maxFilesText()).toBe('20000');
    expect(component.unlimitedFiles()).toBe(false);

    const recursive = query<HTMLInputElement>('#duplicates-recursive');
    const minSize = query<HTMLInputElement>('#duplicates-min-size');
    const maxFiles = query<HTMLInputElement>('#duplicates-max-files');
    expect(recursive?.checked).toBe(true);
    expect(minSize?.value).toBe('4');
    expect(maxFiles?.value).toBe('20000');
    expect(text('.duplicates-folders-empty')).toContain('No folders yet');
    expect(text('.duplicates-start')).toContain('Start scan');
  });

  it('adds and removes scan folders', async () => {
    await open();

    await addFolder('/tmp/photos');
    await addFolder('/tmp/archive');
    await addFolder('/tmp/photos');

    expect(component.folders()).toEqual(['/tmp/photos', '/tmp/archive']);
    expect(queryAll('.duplicates-folder').length).toBe(2);

    click('.duplicates-remove-folder');
    detectChanges(fixture);

    expect(component.folders()).toEqual(['/tmp/archive']);
    expect(queryAll('.duplicates-folder').length).toBe(1);
    expect(text('.duplicates-folder-path')).toBe('/tmp/archive');
  });

  it('sends the exact request built from the form', async () => {
    await open();
    await addFolder('/tmp/photos');

    setCheckbox('#duplicates-recursive', false);
    setInput('#duplicates-min-size', '8');
    setInput('#duplicates-extensions', 'JPG, .png, jpg');
    setInput('#duplicates-max-files', '100');

    wailsSpy.startDuplicateScan.mockResolvedValue({
      success: true,
      message: 'scan started',
      scanId: 'scan_9',
    });
    wailsSpy.getDuplicateScan.mockResolvedValue({
      success: true,
      message: 'scan found',
      found: true,
      scan: sampleScan({
        scanId: 'scan_9',
        status: 'running',
        success: false,
        progress: {
          current: 0,
          total: 0,
          stage: 'walking',
          message: 'Scanning folders',
        },
      }),
    });

    click('.duplicates-start');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.startDuplicateScan).toHaveBeenCalledWith({
      directories: ['/tmp/photos'],
      recursive: false,
      minSizeBytes: 8 * 1024,
      extensions: ['jpg', 'png'],
      maxFiles: 100,
    });
    expect(component.activeScanId()).toBe('scan_9');
  });

  it('sends the default size and cap when the form is untouched', async () => {
    await open();
    await addFolder('/tmp/photos');

    wailsSpy.startDuplicateScan.mockResolvedValue({
      success: true,
      message: 'scan started',
      scanId: 'scan_9',
    });

    click('.duplicates-start');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.startDuplicateScan).toHaveBeenCalledWith({
      directories: ['/tmp/photos'],
      recursive: true,
      minSizeBytes: 4096,
      extensions: [],
      maxFiles: 20000,
    });
  });

  it('sends no cap when the file cap is disabled', async () => {
    await open();
    await addFolder('/tmp/photos');
    setCheckbox('#duplicates-unlimited-files', true);

    wailsSpy.startDuplicateScan.mockResolvedValue({
      success: true,
      message: 'scan started',
      scanId: 'scan_9',
    });

    click('.duplicates-start');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.startDuplicateScan).toHaveBeenCalledWith(
      expect.objectContaining({ maxFiles: -1 }),
    );
  });

  it('refuses to start without a folder', async () => {
    await open();

    click('.duplicates-start');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.startDuplicateScan).not.toHaveBeenCalled();
    expect(text('.banner-danger')).toContain('Add at least one folder');
  });

  it('renders hashing progress from the progress event', async () => {
    await open([
      sampleScan({
        scanId: 'scan_1',
        status: 'running',
        success: false,
        progress: {
          current: 0,
          total: 0,
          stage: 'walking',
          message: 'Scanning folders',
        },
      }),
    ]);

    progressSubject.next({
      scanId: 'scan_1',
      kind: 'duplicates',
      status: 'running',
      progress: {
        current: 5,
        total: 10,
        stage: 'hashing',
        message: 'Hashed 5 of 10 files',
      },
    });
    detectChanges(fixture);

    expect(text('.duplicates-progress-percent')).toBe('50%');
    expect(text('.duplicates-progress-detail')).toBe('5 / 10 files hashed');
    expect(text('.duplicates-progress-stage')).toContain('Hashing candidates');
    expect(
      query('.duplicates-progress-track')?.getAttribute('aria-valuenow'),
    ).toBe('50');
  });

  it('ignores progress events from another scan', async () => {
    await open([
      sampleScan({
        scanId: 'scan_1',
        status: 'running',
        success: false,
        progress: { current: 0, total: 0, stage: 'walking', message: '' },
      }),
    ]);

    progressSubject.next({
      scanId: 'scan_other',
      status: 'running',
      progress: { current: 9, total: 10, stage: 'hashing', message: '' },
    });
    detectChanges(fixture);

    expect(query('.duplicates-progress-percent')).toBeNull();
    expect(text('.duplicates-progress-stage')).toContain('Walking folders');
  });

  it('cancels the active scan through the backend', async () => {
    await open([
      sampleScan({
        scanId: 'scan_1',
        status: 'running',
        success: false,
        progress: { current: 1, total: 4, stage: 'hashing', message: '' },
      }),
    ]);

    click('.duplicates-cancel');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.cancelDuplicateScan).toHaveBeenCalledWith('scan_1');
    expect(text('.banner-warning')).toContain('Cancellation requested');
  });

  it('shows totals, sorted groups and warnings for a finished scan', async () => {
    await open([
      sampleScan({
        scanId: 'scan_1',
        totals: {
          filesScanned: 10,
          filesHashed: 6,
          groups: 2,
          wastedBytes: 3 * 1024 * 1024,
          filesProbed: 0,
          bytesScanned: 0,
          bytesHashed: 0,
          comparisons: 0,
        },
        groups: [
          sampleGroup({
            hash: 'small',
            sizeBytes: 1024,
            count: 2,
            wastedBytes: 1024,
            paths: ['/tmp/a/small-1.bin', '/tmp/a/small-2.bin'],
          }),
          sampleGroup({
            hash: 'large',
            sizeBytes: 2 * 1024 * 1024,
            count: 2,
            wastedBytes: 2 * 1024 * 1024,
            paths: ['/tmp/a/large-1.bin', '/tmp/a/large-2.bin'],
          }),
        ],
        warnings: [
          {
            path: '/tmp/a/locked.bin',
            message: 'could not read file: permission denied',
          },
          {
            message:
              'stopped after the file cap of 20000 files; some files were not scanned',
          },
        ],
      }),
    ]);

    const stats = queryAll('.duplicates-stat dd').map((entry) =>
      entry.textContent?.trim(),
    );
    expect(stats).toEqual(['10', '6', '2', '3 MB']);

    const names = queryAll('.duplicates-group-name').map((entry) =>
      entry.textContent?.trim(),
    );
    expect(names).toEqual(['large-1.bin', 'small-1.bin']);

    expect(text('.duplicates-group-wasted')).toBe('Wasted: 2 MB');
    expect(queryAll('.duplicates-path').length).toBe(4);

    expect(query('.duplicates-warnings')).not.toBeNull();
    expect(queryAll('.duplicates-warning').length).toBe(2);
    expect(text('.duplicates-warnings')).toContain('/tmp/a/locked.bin');
    expect(text('.duplicates-warnings')).toContain('file cap of 20000');
    // Warnings are informational, never the scan error banner.
    expect(query('.duplicates-warnings .banner-danger')).toBeNull();
  });

  it('shows the empty result when the scan finds no duplicates', async () => {
    await open([sampleScan({ scanId: 'scan_1', groups: [] })]);

    expect(query('.duplicates-results')).not.toBeNull();
    expect(query('.duplicates-empty')).not.toBeNull();
    expect(text('.duplicates-empty')).toContain('No duplicates found');
    expect(queryAll('.duplicates-group').length).toBe(0);
    expect(query('.duplicates-failed')).toBeNull();
  });

  it('shows an error state and no result when the scan fails', async () => {
    await open([
      sampleScan({
        scanId: 'scan_1',
        success: false,
        status: 'failed',
        message: 'duplicates: folder "/nope": no such file or directory',
        groups: [],
      }),
    ]);

    expect(query('.duplicates-failed')).not.toBeNull();
    expect(query('.duplicates-failed')?.getAttribute('role')).toBe('alert');
    expect(text('.duplicates-failed')).toContain('The scan failed');
    expect(text('.duplicates-failed')).toContain('/nope');
    expect(query('.duplicates-results')).toBeNull();
    expect(query('.duplicates-empty')).toBeNull();
  });

  it('reveals and copies a duplicate path, and offers nothing else', async () => {
    await open([
      sampleScan({
        scanId: 'scan_1',
        totals: {
          filesScanned: 2,
          filesHashed: 2,
          groups: 1,
          wastedBytes: 1024,
          filesProbed: 0,
          bytesScanned: 0,
          bytesHashed: 0,
          comparisons: 0,
        },
        groups: [sampleGroup()],
      }),
    ]);

    click('.duplicates-reveal');
    await whenStable(fixture);

    expect(wailsSpy.revealInFolder).toHaveBeenCalledWith('/tmp/photos/a.bin');

    click('.duplicates-copy');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(clipboardSpy.writeText).toHaveBeenCalledWith('/tmp/photos/a.bin');
    expect(text('.banner-success')).toContain('Path copied');

    const results = query('.duplicates-results') as HTMLElement;
    const pathActions = Array.from(
      results.querySelectorAll('button.duplicates-reveal, button.duplicates-copy'),
    ) as HTMLButtonElement[];

    expect(pathActions.length).toBe(4);
    for (const action of pathActions) {
      expect(action.getAttribute('aria-label') ?? '').toMatch(
        /^(Reveal|Copy path) /,
      );
    }

    // Cleanup is explicit: selecting nothing leaves the cleanup action
    // disabled and no plan/execute call ever runs implicitly.
    const cleanupOpen = query<HTMLButtonElement>('.duplicates-cleanup-open');
    expect(cleanupOpen).not.toBeNull();
    expect(cleanupOpen?.disabled).toBe(true);
    expect(wailsSpy.planCleanup).not.toHaveBeenCalled();
    expect(wailsSpy.executeCleanup).not.toHaveBeenCalled();

    const markup = `${results.textContent ?? ''} ${pathActions
      .map((action) => action.getAttribute('aria-label') ?? '')
      .join(' ')}`;
    expect(markup).not.toMatch(/delete permanently|run cleanup automatically/i);
  });

  it('shows an error and claims no success when the clipboard is unavailable', async () => {
    clipboardSpy.writeText.mockResolvedValue(false);

    await open([
      sampleScan({
        scanId: 'scan_1',
        totals: {
          filesScanned: 2,
          filesHashed: 2,
          groups: 1,
          wastedBytes: 1024,
          filesProbed: 0,
          bytesScanned: 0,
          bytesHashed: 0,
          comparisons: 0,
        },
        groups: [sampleGroup()],
      }),
    ]);

    click('.duplicates-copy');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(clipboardSpy.writeText).toHaveBeenCalledWith('/tmp/photos/a.bin');
    expect(text('.banner-danger')).toContain('The path could not be copied');
    expect(query('.banner-success')).toBeNull();
  });

  it('collapses long path lists behind a show-all control', async () => {
    const paths = [
      '/tmp/photos/1.bin',
      '/tmp/photos/2.bin',
      '/tmp/photos/3.bin',
      '/tmp/photos/4.bin',
      '/tmp/photos/5.bin',
    ];

    await open([
      sampleScan({
        scanId: 'scan_1',
        totals: {
          filesScanned: 5,
          filesHashed: 5,
          groups: 1,
          wastedBytes: 4096,
          filesProbed: 0,
          bytesScanned: 0,
          bytesHashed: 0,
          comparisons: 0,
        },
        groups: [
          sampleGroup({ sizeBytes: 1024, count: 5, wastedBytes: 4096, paths }),
        ],
      }),
    ]);

    expect(queryAll('.duplicates-path').length).toBe(3);
    expect(text('.duplicates-toggle-paths')).toBe('Show all 5 paths');

    click('.duplicates-toggle-paths');
    detectChanges(fixture);

    expect(queryAll('.duplicates-path').length).toBe(5);
    expect(text('.duplicates-toggle-paths')).toBe('Show fewer');

    click('.duplicates-toggle-paths');
    detectChanges(fixture);

    expect(queryAll('.duplicates-path').length).toBe(3);
  });

  it('lists previous scans and shows the newest result on open', async () => {
    const now = Date.now();

    await open([
      sampleScan({
        scanId: 'scan_new',
        startedAt: now - 10000,
        totals: {
          filesScanned: 4,
          filesHashed: 2,
          groups: 1,
          wastedBytes: 2048,
          filesProbed: 0,
          bytesScanned: 0,
          bytesHashed: 0,
          comparisons: 0,
        },
        groups: [sampleGroup({ wastedBytes: 2048 })],
      }),
      sampleScan({
        scanId: 'scan_old',
        startedAt: now - 120000,
        totals: EMPTY_TOTALS,
        groups: [],
      }),
    ]);

    expect(wailsSpy.listDuplicateScans).toHaveBeenCalled();
    expect(queryAll('.duplicates-history-row').length).toBe(2);
    expect(component.activeScanId()).toBe('scan_new');
    expect(queryAll('.duplicates-group').length).toBe(1);

    const rows = queryAll('.duplicates-history-row');
    const olderRow = rows.find((row) =>
      (row.textContent ?? '').includes('No duplicates'),
    );
    olderRow?.click();
    detectChanges(fixture);

    expect(component.activeScanId()).toBe('scan_old');
    expect(query('.duplicates-empty')).not.toBeNull();
    expect(queryAll('.duplicates-group').length).toBe(0);
  });

  it('reports a history failure without inventing a result', async () => {
    wailsSpy.listDuplicateScans.mockResolvedValue({
      success: false,
      message: 'wails/runtime error: Cannot POST',
      scans: [],
    });

    fixture = TestBed.createComponent(Duplicates);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(text('.banner-danger')).toContain(
      'Previous scans could not be listed',
    );
    expect(query('.duplicates-results')).toBeNull();
    expect(query('.duplicates-history-list')).toBeNull();
  });

  it('switches to similarity mode with a threshold and shows the plan', async () => {
    await open();
    await addFolder('/tmp/photos');

    clickAll('.duplicates-mode')[1].click();
    detectChanges(fixture);

    expect(component.mode()).toBe('similarImages');
    expect(component.maxFilesText()).toBe('500000');
    expect(query('#duplicates-threshold')).not.toBeNull();

    const range = query<HTMLInputElement>('#duplicates-threshold');
    if (!range) {
      throw new Error('Missing threshold slider');
    }
    range.value = '12';
    range.dispatchEvent(new Event('input', { bubbles: true }));
    range.dispatchEvent(new Event('change', { bubbles: true }));
    detectChanges(fixture);

    expect(component.maxDistance()).toBe(12);
    expect(component.thresholdWarning()).toContain('high');

    wailsSpy.previewDuplicateScan.mockResolvedValue({
      ...EMPTY_PLAN,
      mode: 'similarImages',
      comparisons: 12497500,
      caps: {
        ...EMPTY_PLAN.caps,
        maxFiles: 500000,
        maxCandidates: 5000,
        maxDistance: 12,
      },
      warnings: ['Images are capped at 5000 per run.'],
    });
    wailsSpy.startDuplicateScan.mockResolvedValue({
      success: true,
      message: 'scan started',
      scanId: 'scan_sim',
    });

    click('.duplicates-start');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.startDuplicateScan).toHaveBeenCalledWith(
      expect.objectContaining({
        mode: 'similarImages',
        maxDistance: 12,
        maxFiles: 500000,
      }),
    );
    expect(text('.duplicates-plan')).toContain('Images are capped at 5000');
    expect(text('.duplicates-plan')).toContain('Candidate cap');
  });

  it('renders similar groups with the representative, distances and frames', async () => {
    wailsSpy.getThumbnail.mockResolvedValue('data:image/webp;base64,abc');

    await open([
      sampleScan({
        scanId: 'scan_sim',
        mode: 'similarVideos',
        totals: {
          filesScanned: 4,
          filesHashed: 2,
          filesProbed: 0,
          groups: 1,
          wastedBytes: 2048,
          bytesScanned: 8192,
          bytesHashed: 4096,
          comparisons: 1,
        },
        similarGroups: [
          {
            hash: 'abc123',
            representative: '/tmp/media/original.mp4',
            representativeSizeBytes: 4096,
            count: 2,
            wastedBytes: 2048,
            maxDistance: 3,
            members: [
              {
                path: '/tmp/media/original.mp4',
                sizeBytes: 4096,
                distance: 0,
              },
              {
                path: '/tmp/media/copy.mp4',
                sizeBytes: 2048,
                distance: 3,
                frameA: 1.5,
                frameB: 0.5,
              },
            ],
          },
        ],
      }),
    ]);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(queryAll('.duplicates-similar-group').length).toBe(1);
    expect(queryAll('.duplicates-similar-member').length).toBe(2);
    expect(text('.duplicates-similar-group')).toContain('3 bits');
    expect(text('.duplicates-similar-group')).toContain('Frames 1.5s / 0.5s');
    expect(query('.duplicates-similar-thumb')).not.toBeNull();

    const results = query('.duplicates-results') as HTMLElement;
    const actions = Array.from(
      results.querySelectorAll('button.duplicates-reveal, button.duplicates-copy'),
    ) as HTMLButtonElement[];
    expect(actions.length).toBe(4);
    for (const action of actions) {
      expect(action.getAttribute('aria-label') ?? '').toMatch(
        /^(Reveal|Copy path) /,
      );
    }
    expect(results.querySelectorAll('.duplicates-group-policy-select').length).toBe(1);
  });

  it('renders the big-file list and its folder rollup', async () => {
    await open([
      sampleScan({
        scanId: 'scan_big',
        mode: 'bigFiles',
        totals: {
          filesScanned: 8,
          filesHashed: 0,
          filesProbed: 0,
          groups: 0,
          wastedBytes: 0,
          bytesScanned: 10 * 1024 * 1024,
          bytesHashed: 0,
          comparisons: 0,
        },
        bigFiles: [
          {
            path: '/tmp/big/movie.mkv',
            directory: '/tmp/big',
            sizeBytes: 8 * 1024 * 1024,
          },
          {
            path: '/tmp/big/source.zip',
            directory: '/tmp/big',
            sizeBytes: 2 * 1024 * 1024,
          },
        ],
        folderRollup: [
          { directory: '/tmp/big', files: 2, sizeBytes: 10 * 1024 * 1024 },
        ],
      }),
    ]);

    expect(queryAll('.duplicates-big-row').length).toBe(2);
    expect(text('.duplicates-big-list')).toContain('/tmp/big/movie.mkv');
    expect(text('.duplicates-big-list')).toContain('8 MB');
    expect(queryAll('.duplicates-rollup-row').length).toBe(1);
    expect(text('.duplicates-rollup-list')).toContain('2 files · 10 MB');
    expect(component.resultMode()).toBe('bigFiles');
  });

  it('renders broken files with a typed reason and message', async () => {
    await open([
      sampleScan({
        scanId: 'scan_broken',
        mode: 'brokenFiles',
        totals: {
          filesScanned: 3,
          filesHashed: 0,
          filesProbed: 2,
          groups: 0,
          wastedBytes: 0,
          bytesScanned: 2048,
          bytesHashed: 0,
          comparisons: 0,
        },
        brokenFiles: [
          {
            path: '/tmp/broken/image.png',
            kind: 'image',
            sizeBytes: 1024,
            reason: 'image_decode_failed',
            message: 'unexpected EOF',
          },
          {
            path: '/tmp/broken/doc.pdf',
            kind: 'pdf',
            sizeBytes: 1024,
            reason: 'pdf_invalid',
            message: 'invalid PDF header',
          },
        ],
      }),
    ]);

    expect(queryAll('.duplicates-broken-row').length).toBe(2);
    expect(text('.duplicates-broken-list')).toContain('Image decode failed');
    expect(text('.duplicates-broken-list')).toContain('unexpected EOF');
    expect(text('.duplicates-broken-list')).toContain('Invalid PDF');
    expect(
      queryAll('.duplicates-stat dd').map((entry) => entry.textContent?.trim()),
    ).toContain('2');
  });

  it('restores the scanned mode from history', async () => {
    await open([
      sampleScan({
        scanId: 'scan_big',
        mode: 'bigFiles',
        bigFiles: [],
        folderRollup: [],
      }),
    ]);

    expect(component.mode()).toBe('bigFiles');
    expect(
      queryAll('.duplicates-mode').find((button) =>
        button.classList.contains('is-active'),
      )?.textContent,
    ).toContain('Big files');
  });

  const reportCases: {
    mode: DuplicateScanMode;
    totals: DuplicateScanTotals;
    scan: Partial<DuplicateScanState>;
    rowSelector: string;
    expected: string[];
  }[] = [
    {
      mode: 'emptyFiles',
      totals: { ...EMPTY_TOTALS, filesScanned: 1, matched: 1 },
      scan: {
        emptyFiles: [{ path: '/tmp/lib/empty.txt', directory: '/tmp/lib' }],
      },
      rowSelector: '.duplicates-empty-file-row',
      expected: ['/tmp/lib/empty.txt', '0 B'],
    },
    {
      mode: 'emptyFolders',
      totals: { ...EMPTY_TOTALS, foldersScanned: 2, matched: 1 },
      scan: {
        emptyFolders: [{ path: '/tmp/lib/old', depth: 2 }],
      },
      rowSelector: '.duplicates-empty-folder-row',
      expected: ['/tmp/lib/old', 'Depth 2'],
    },
    {
      mode: 'temporaryFiles',
      totals: { ...EMPTY_TOTALS, filesScanned: 1, bytesScanned: 10, matched: 1 },
      scan: {
        temporaryFiles: [
          {
            path: '/tmp/lib/stale.tmp',
            directory: '/tmp/lib',
            suffix: '.tmp',
            sizeBytes: 10,
          },
        ],
      },
      rowSelector: '.duplicates-temporary-file-row',
      expected: ['/tmp/lib/stale.tmp', 'Suffix: .tmp'],
    },
    {
      mode: 'invalidSymlinks',
      totals: { ...EMPTY_TOTALS, filesScanned: 1, matched: 1 },
      scan: {
        invalidSymlinks: [
          { path: '/tmp/lib/link', target: '/missing', reason: 'broken' },
        ],
      },
      rowSelector: '.duplicates-invalid-symlink-row',
      expected: ['/tmp/lib/link', 'Target: /missing', 'Missing target'],
    },
    {
      mode: 'badExtensions',
      totals: { ...EMPTY_TOTALS, filesScanned: 1, matched: 1 },
      scan: {
        badExtensions: [
          {
            path: '/tmp/lib/photo.jpg',
            currentExtension: 'jpg',
            actualFormat: 'png',
            suggestedExtension: 'png',
            sizeBytes: 5,
          },
        ],
      },
      rowSelector: '.duplicates-bad-extension-row',
      expected: [
        '/tmp/lib/photo.jpg',
        'Extension .jpg',
        'Detected png',
        'Suggested .png',
      ],
    },
  ];

  for (const reportCase of reportCases) {
    it(`renders ${reportCase.mode} results`, async () => {
      await open([
        sampleScan({
          scanId: `scan_${reportCase.mode}`,
          mode: reportCase.mode,
          totals: reportCase.totals,
          ...reportCase.scan,
        }),
      ]);

      expect(component.resultMode()).toBe(reportCase.mode);
      expect(queryAll(reportCase.rowSelector).length).toBe(1);
      const rendered = text(reportCase.rowSelector);
      for (const fragment of reportCase.expected) {
        expect(rendered).toContain(fragment);
      }
      expect(
        queryAll('.duplicates-stat dd').map((entry) =>
          entry.textContent?.trim(),
        ),
      ).toContain('1');
    });
  }

  it('shows the empty state for a new report mode', async () => {
    await open([
      sampleScan({
        scanId: 'scan_empty_folders',
        mode: 'emptyFolders',
        totals: { ...EMPTY_TOTALS, foldersScanned: 3, matched: 0 },
        emptyFolders: [],
      }),
    ]);

    expect(text('.duplicates-empty')).toContain('No empty folders found');
  });

  it('sends a new report mode request and shows its plan caps', async () => {
    await open();
    await addFolder('/tmp/library');

    clickAll('.duplicates-mode')
      .find((button) => (button.textContent ?? '').includes('Empty folders'))
      ?.click();
    detectChanges(fixture);

    expect(component.mode()).toBe('emptyFolders');
    expect(component.maxFilesText()).toBe('500000');

    wailsSpy.previewDuplicateScan.mockResolvedValue({
      ...EMPTY_PLAN,
      mode: 'emptyFolders',
      caps: {
        ...EMPTY_PLAN.caps,
        maxFiles: 500000,
        maxFolders: 500000,
      },
      warnings: ['The scanned root folder itself is never reported.'],
    });
    wailsSpy.startDuplicateScan.mockResolvedValue({
      success: true,
      message: 'scan started',
      scanId: 'scan_folders',
    });

    click('.duplicates-start');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.startDuplicateScan).toHaveBeenCalledWith(
      expect.objectContaining({
        directories: ['/tmp/library'],
        mode: 'emptyFolders',
      }),
    );
    expect(text('.duplicates-plan')).toContain('Folder cap');
    expect(text('.duplicates-plan')).toContain('500,000');
  });

  it('selects disk usage, keeps one folder, sends its request and shows plan caps', async () => {
    await open();
    await addFolder('/tmp/photos');
    await addFolder('/tmp/archive');
    expect(component.folders()).toEqual(['/tmp/photos', '/tmp/archive']);

    clickAll('.duplicates-mode')
      .find((button) => (button.textContent ?? '').includes('Disk usage'))
      ?.click();
    detectChanges(fixture);

    expect(component.mode()).toBe('diskUsage');
    expect(component.isDiskUsageMode()).toBe(true);
    expect(text('.duplicates-folder-help')).toContain('one folder at a time');
    expect(query('#duplicates-extensions')).toBeNull();
    expect(query('#duplicates-min-size')).toBeNull();

    // Adding a folder in disk-usage mode replaces the current selection.
    await addFolder('/tmp/library');
    expect(component.folders()).toEqual(['/tmp/library']);

    wailsSpy.previewDuplicateScan.mockResolvedValue({
      ...EMPTY_PLAN,
      mode: 'diskUsage',
      caps: {
        ...EMPTY_PLAN.caps,
        maxFiles: 500000,
        maxNodes: 200000,
        maxChildren: 100,
      },
      warnings: ['Sizes are apparent regular-file sizes.'],
    });
    wailsSpy.startDuplicateScan.mockResolvedValue({
      success: true,
      message: 'scan started',
      scanId: 'scan_disk',
    });
    wailsSpy.getDuplicateScan.mockResolvedValue({
      success: true,
      message: 'scan found',
      found: true,
      scan: sampleScan({
        scanId: 'scan_disk',
        mode: 'diskUsage',
        status: 'running',
        success: false,
        progress: { current: 0, total: 0, stage: 'walking', message: 'Measuring folders' },
      }),
    });

    click('.duplicates-start');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.startDuplicateScan).toHaveBeenCalledWith(
      expect.objectContaining({
        directories: ['/tmp/library'],
        mode: 'diskUsage',
        minSizeBytes: 0,
        extensions: [],
        maxFiles: 500000,
      }),
    );
    expect(text('.duplicates-plan')).toContain('Tree node cap');
    expect(text('.duplicates-plan')).toContain('200,000');
    expect(text('.duplicates-plan')).toContain('Children per folder');
  });

  it('rejects starting disk usage with more than one folder', async () => {
    await open();
    await addFolder('/tmp/photos');
    await addFolder('/tmp/archive');
    clickAll('.duplicates-mode')
      .find((button) => (button.textContent ?? '').includes('Disk usage'))
      ?.click();
    detectChanges(fixture);

    click('.duplicates-start');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.startDuplicateScan).not.toHaveBeenCalled();
    expect(text('.banner-danger')).toContain('one folder at a time');
  });

  it('renders the disk usage treemap, totals and history without cleanup', async () => {
    wailsSpy.getDiskUsageChildren.mockResolvedValue({
      success: true,
      message: 'children listed',
      path: '/tmp/library/photos',
      children: [
        {
          path: '/tmp/library/photos/one.png',
          name: 'one.png',
          kind: 'file',
          sizeBytes: 1024,
          fileCount: 1,
        },
      ],
      childCount: 1,
    });
    await open([
      sampleScan({
        scanId: 'scan_disk',
        mode: 'diskUsage',
        status: 'success',
        totals: {
          ...EMPTY_TOTALS,
          filesScanned: 2,
          bytesScanned: 2048,
          foldersScanned: 2,
        },
        diskUsage: {
          root: {
            path: '/tmp/library',
            name: 'library',
            kind: 'directory',
            sizeBytes: 2048,
            fileCount: 2,
            childCount: 2,
            children: [
              {
                path: '/tmp/library/photos',
                name: 'photos',
                kind: 'directory',
                sizeBytes: 1024,
                fileCount: 1,
                childCount: 1,
              },
              {
                path: '/tmp/library/readme.txt',
                name: 'readme.txt',
                kind: 'file',
                sizeBytes: 1024,
                fileCount: 1,
              },
            ],
          },
          totalBytes: 2048,
          totalFiles: 2,
          totalFolders: 2,
          maxNodes: 200000,
          maxChildren: 100,
        },
      }),
    ]);

    expect(component.resultMode()).toBe('diskUsage');
    expect(query('app-duplicates-treemap')).not.toBeNull();
    expect(queryAll('rect.treemap-rect')).toHaveLength(2);
    expect(text('app-duplicates-treemap')).toContain('/tmp/library');
    expect(text('app-duplicates-treemap')).toContain('Read-only');
    expect(query('.duplicates-cleanup')).toBeNull();
    expect(
      queryAll('.duplicates-stat dd').map((entry) => entry.textContent?.trim()),
    ).toEqual(['2', '2 KB', '2']);

    const historyRow = text('.duplicates-history-row');
    expect(historyRow).toContain('2 files · 2 KB');

    const photosRect = (queryAll('rect.treemap-rect') as unknown as SVGRectElement[]).find(
      (rect) => rect.getAttribute('aria-label')?.startsWith('photos:') ?? false,
    );
    photosRect?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await whenStable(fixture);
    detectChanges(fixture);
    expect(wailsSpy.getDiskUsageChildren).toHaveBeenCalledWith('scan_disk', '/tmp/library/photos');
    expect(text('app-duplicates-treemap')).toContain('/tmp/library/photos');
  });

  it('shows the byte sniff limit for the wrong-extension plan', async () => {
    await open();
    await addFolder('/tmp/library');

    clickAll('.duplicates-mode')
      .find((button) => (button.textContent ?? '').includes('Wrong extension'))
      ?.click();
    detectChanges(fixture);

    wailsSpy.previewDuplicateScan.mockResolvedValue({
      ...EMPTY_PLAN,
      mode: 'badExtensions',
      caps: {
        ...EMPTY_PLAN.caps,
        maxFiles: 500000,
        maxSniffBytes: 4096,
      },
      warnings: ['Reads up to 4096 leading bytes.'],
    });
    wailsSpy.startDuplicateScan.mockResolvedValue({
      success: true,
      message: 'scan started',
      scanId: 'scan_ext',
    });

    click('.duplicates-start');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(text('.duplicates-plan')).toContain('Byte sniff limit');
    expect(text('.duplicates-plan')).toContain('4 KB');
  });

  it('plans, confirms, executes and restores a cleanup', async () => {
    const scan = sampleScan({
      scanId: 'scan_1',
      totals: {
        ...EMPTY_TOTALS,
        filesScanned: 2,
        filesHashed: 2,
        groups: 1,
        wastedBytes: 1024,
      },
      groups: [sampleGroup()],
    });
    await open([scan]);

    const checkboxes = queryAll(
      '.duplicates-select-check',
    ) as HTMLInputElement[];
    expect(checkboxes.length).toBe(2);
    checkboxes[0].checked = true;
    checkboxes[0].dispatchEvent(new Event('change', { bubbles: true }));
    detectChanges(fixture);

    expect(component.selectedPaths().has('/tmp/photos/a.bin')).toBe(true);
    setInput('#duplicates-references', '/tmp/keep, /tmp/other');

    wailsSpy.planCleanup.mockResolvedValue(
      sampleCleanupPlan({
        warnings: [
          {
            path: '/tmp/photos/c.bin',
            code: 'reference_protected',
            message: 'skipped: protected by a reference path',
          },
        ],
      }),
    );
    click('.duplicates-cleanup-open');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.planCleanup).toHaveBeenCalledWith({
      scanId: 'scan_1',
      action: 'trash',
      selectedPaths: ['/tmp/photos/a.bin'],
      groupSelections: [],
      referencePaths: ['/tmp/keep', '/tmp/other'],
    });
    expect(query('.duplicates-cleanup-dialog')).not.toBeNull();
    expect(text('.duplicates-cleanup-dialog')).toContain(
      'Move selected items to the app Trash?',
    );
    expect(text('.duplicates-cleanup-dialog')).toContain(
      'undoable from Trash and history',
    );
    expect(text('.duplicates-cleanup-dialog-summary')).toContain('1 item');
    expect(text('.duplicates-cleanup-dialog-summary')).toContain('1 KB');
    expect(text('.duplicates-cleanup-dialog')).toContain(
      'Protected by a reference path',
    );
    expect(wailsSpy.executeCleanup).not.toHaveBeenCalled();

    click('.duplicates-cleanup-cancel');
    detectChanges(fixture);
    expect(query('.duplicates-cleanup-dialog')).toBeNull();
    expect(wailsSpy.executeCleanup).not.toHaveBeenCalled();

    wailsSpy.executeCleanup.mockResolvedValue(sampleCleanupResult());
    click('.duplicates-cleanup-open');
    await whenStable(fixture);
    detectChanges(fixture);
    click('.duplicates-cleanup-confirm');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.executeCleanup).toHaveBeenCalledWith(
      expect.objectContaining({
        scanId: 'scan_1',
        selectedPaths: ['/tmp/photos/a.bin'],
      }),
    );
    expect(query('.duplicates-cleanup-dialog')).toBeNull();
    expect(text('.duplicates-cleanup-result')).toContain('Moved 1 item');
    expect(text('.duplicates-cleanup-result')).toContain('1 KB');
    expect(component.cleanupResult()?.historyEntryId).toBe('cleanup_1');
    expect(component.selectedPaths().size).toBe(0);
    expect(queryAll('.duplicates-group').length).toBe(0);
    expect(text('.duplicates-empty')).toContain('No duplicates found');

    wailsSpy.getDuplicateScan.mockResolvedValue({
      success: true,
      message: 'scan found',
      found: true,
      scan,
    });
    click('.duplicates-cleanup-restore');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.restoreJob).toHaveBeenCalledWith('cleanup_1');
    expect(query('.duplicates-cleanup-result')).toBeNull();
    expect(text('.banner-success')).toContain('Restored 1 items');
    expect(wailsSpy.getDuplicateScan).toHaveBeenCalledWith('scan_1');
    expect(queryAll('.duplicates-group').length).toBe(1);
  });

  it('uses keep policies, explicit report selections and handles a stale scan', async () => {
    const scan = sampleScan({
      scanId: 'scan_policy',
      totals: {
        ...EMPTY_TOTALS,
        filesScanned: 2,
        filesHashed: 2,
        groups: 1,
        wastedBytes: 1024,
      },
      groups: [sampleGroup()],
    });
    await open([scan]);

    const select = query<HTMLSelectElement>('.duplicates-group-policy-select');
    expect(select).not.toBeNull();
    select!.value = 'keepOldest';
    select!.dispatchEvent(new Event('change', { bubbles: true }));
    detectChanges(fixture);

    expect(component.groupPolicies().get('hash-a')).toBe('keepOldest');
    expect(component.hasSelection()).toBe(true);

    wailsSpy.planCleanup.mockResolvedValue(
      sampleCleanupPlan({
        scanId: 'scan_policy',
        items: [{ path: '/tmp/photos/b.bin', kind: 'file', sizeBytes: 1024 }],
        totalItems: 1,
      }),
    );
    click('.duplicates-cleanup-open');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.planCleanup).toHaveBeenCalledWith(
      expect.objectContaining({
        scanId: 'scan_policy',
        selectedPaths: [],
        groupSelections: [{ groupKey: 'hash-a', policy: 'keepOldest' }],
      }),
    );
    expect(query('.duplicates-cleanup-dialog')).not.toBeNull();
    click('.duplicates-cleanup-cancel');
    detectChanges(fixture);

    wailsSpy.planCleanup.mockResolvedValue({
      success: false,
      code: 'stale_scan',
      message: 'scan gone',
      action: 'trash',
      items: [],
      totalItems: 0,
      totalBytes: 0,
      maxItems: 10000,
      warnings: [],
    });
    click('.duplicates-cleanup-open');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(query('.duplicates-cleanup-dialog')).toBeNull();
    expect(text('.banner-danger')).toContain('no longer available');
  });

  it('selects a flat report item and sends its explicit path', async () => {
    await open([
      sampleScan({
        scanId: 'scan_temp',
        mode: 'temporaryFiles',
        totals: { ...EMPTY_TOTALS, filesScanned: 1, bytesScanned: 10, matched: 1 },
        temporaryFiles: [
          {
            path: '/tmp/e/stale.tmp',
            directory: '/tmp/e',
            suffix: '.tmp',
            sizeBytes: 10,
          },
        ],
      }),
    ]);

    const checkbox = query<HTMLInputElement>(
      '.duplicates-temporary-file-row .duplicates-select-check',
    );
    expect(checkbox).not.toBeNull();
    checkbox!.checked = true;
    checkbox!.dispatchEvent(new Event('change', { bubbles: true }));
    detectChanges(fixture);

    expect(component.selectedPaths().has('/tmp/e/stale.tmp')).toBe(true);
    wailsSpy.planCleanup.mockResolvedValue(
      sampleCleanupPlan({
        scanId: 'scan_temp',
        items: [{ path: '/tmp/e/stale.tmp', kind: 'file', sizeBytes: 10 }],
        totalItems: 1,
        totalBytes: 10,
      }),
    );
    click('.duplicates-cleanup-open');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.planCleanup).toHaveBeenCalledWith(
      expect.objectContaining({
        scanId: 'scan_temp',
        selectedPaths: ['/tmp/e/stale.tmp'],
      }),
    );
  });

  it('reports an execute failure without claiming success', async () => {
    const scan = sampleScan({
      scanId: 'scan_fail',
      totals: {
        ...EMPTY_TOTALS,
        filesScanned: 2,
        filesHashed: 2,
        groups: 1,
        wastedBytes: 1024,
      },
      groups: [sampleGroup()],
    });
    await open([scan]);

    const checkbox = query<HTMLInputElement>('.duplicates-select-check');
    checkbox!.checked = true;
    checkbox!.dispatchEvent(new Event('change', { bubbles: true }));
    detectChanges(fixture);

    wailsSpy.planCleanup.mockResolvedValue(
      sampleCleanupPlan({ scanId: 'scan_fail' }),
    );
    wailsSpy.executeCleanup.mockResolvedValue({
      success: false,
      code: 'execute_failed',
      message: 'the cleanup could not start: boom',
      action: 'trash',
      trashed: [],
      trashedCount: 0,
      trashedBytes: 0,
      trashedDirs: 0,
      trashedSymlinks: 0,
      skipped: [],
      warnings: [],
      maxItems: 10000,
    });

    click('.duplicates-cleanup-open');
    await whenStable(fixture);
    detectChanges(fixture);
    click('.duplicates-cleanup-confirm');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(query('.duplicates-cleanup-dialog')).toBeNull();
    expect(query('.duplicates-cleanup-result')).toBeNull();
    expect(text('.banner-danger')).toContain('boom');
  });

  function clickAll(selector: string): HTMLElement[] {
    return queryAll(selector);
  }
});
