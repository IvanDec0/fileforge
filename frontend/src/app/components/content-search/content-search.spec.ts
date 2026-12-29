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
  ContentSearch,
  SEARCH_PAGE_SIZE,
  SEARCH_QUERY_DEBOUNCE_MS,
  SEARCH_SNIPPET_END,
  SEARCH_SNIPPET_START,
  type SnippetPart,
} from './content-search';
import {
  SearchHit,
  SearchIndexState,
  SearchIndexStatusResponse,
  SearchIndexSummary,
  SearchIndexTotals,
  SearchProgressEvent,
  SearchResponse,
  SearchRoot,
  Wails,
} from '../../services/wails';
import { detectChanges, whenStable } from '../../../testing/fixture';
import { PREFERENCES_STORAGE_KEY } from '../../services/preferences.service';

const EMPTY_SUMMARY: SearchIndexSummary = {
  roots: 0,
  files: 0,
  indexedFiles: 0,
  skippedFiles: 0,
  errorFiles: 0,
  totalTextBytes: 0,
};

const EMPTY_TOTALS: SearchIndexTotals = {
  roots: 0,
  filesScanned: 0,
  filesIndexed: 0,
  filesUnchanged: 0,
  filesSkipped: 0,
  filesRemoved: 0,
  filesErrors: 0,
  textBytes: 0,
};

function sampleRoot(overrides: Partial<SearchRoot> = {}): SearchRoot {
  return {
    id: 1,
    path: '/tmp/library',
    addedAt: Date.now() - 60_000,
    ...overrides,
  };
}

function sampleHit(overrides: Partial<SearchHit> = {}): SearchHit {
  return {
    id: 11,
    rootId: 1,
    path: '/tmp/library/report.pdf',
    name: 'report.pdf',
    kind: 'pdf',
    extension: 'pdf',
    sizeBytes: 2048,
    modifiedAt: Date.now() - 60_000,
    textBytes: 200,
    truncated: false,
    snippet: `quarterly ${SEARCH_SNIPPET_START}needle${SEARCH_SNIPPET_END} report`,
    rank: -1.5,
    ...overrides,
  };
}

function sampleState(
  overrides: Partial<SearchIndexState> = {},
): SearchIndexState {
  return {
    runId: 'run-1',
    status: 'success',
    success: true,
    message: 'Indexed 2 of 2 files.',
    progress: { current: 2, total: 2, stage: 'done', message: 'done' },
    totals: { ...EMPTY_TOTALS, roots: 1, filesScanned: 2, filesIndexed: 2 },
    startedAt: Date.now() - 30_000,
    endedAt: Date.now() - 20_000,
    warnings: [],
    ...overrides,
  };
}

function sampleStatus(
  overrides: Partial<SearchIndexStatusResponse> = {},
): SearchIndexStatusResponse {
  return {
    success: true,
    message: 'index status',
    running: false,
    summary: { ...EMPTY_SUMMARY },
    warnings: [],
    ...overrides,
  };
}

function sampleSearchResponse(
  overrides: Partial<SearchResponse> = {},
): SearchResponse {
  return {
    success: true,
    message: 'matches',
    hits: [],
    total: 0,
    totalCapped: false,
    limit: SEARCH_PAGE_SIZE,
    offset: 0,
    ...overrides,
  };
}

describe('ContentSearch', () => {
  let fixture: ComponentFixture<ContentSearch>;
  let component: ContentSearch;
  let wailsSpy: MockedObject<Wails>;
  let progressSubject: Subject<SearchProgressEvent>;
  let stateSubject: Subject<SearchIndexState>;

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function queryAll<T extends Element>(selector: string): T[] {
    return Array.from(
      fixture.nativeElement.querySelectorAll(selector),
    ) as T[];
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

  function setSelect(selector: string, value: string): void {
    const select = query<HTMLSelectElement>(selector);
    if (!select) {
      throw new Error(`Missing select: ${selector}`);
    }
    select.value = value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
    detectChanges(fixture);
  }

  async function open(
    roots: SearchRoot[] = [],
    status: SearchIndexStatusResponse = sampleStatus(),
  ): Promise<void> {
    wailsSpy.listSearchRoots.mockResolvedValue({
      success: true,
      message: 'roots listed',
      roots,
    });
    wailsSpy.getSearchStatus.mockResolvedValue(status);

    fixture = TestBed.createComponent(ContentSearch);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);
  }

  async function submitQuery(value: string): Promise<void> {
    setInput('#search-query', value);
    const form = query<HTMLFormElement>('.content-search-form');
    if (!form) {
      throw new Error('Missing search form');
    }
    form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    await whenStable(fixture);
    detectChanges(fixture);
  }

  function chip(selector: string, label: string): HTMLButtonElement {
    const found = queryAll<HTMLButtonElement>(selector).find(
      (entry) => entry.textContent?.trim() === label,
    );
    if (!found) {
      throw new Error(`Missing chip: ${selector} ${label}`);
    }
    return found;
  }

  beforeEach(async () => {
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
    progressSubject = new Subject<SearchProgressEvent>();
    stateSubject = new Subject<SearchIndexState>();

    wailsSpy = {
      getSearchStatus: vi.fn().mockName('Wails.getSearchStatus'),
      listSearchRoots: vi.fn().mockName('Wails.listSearchRoots'),
      addSearchRoot: vi.fn().mockName('Wails.addSearchRoot'),
      removeSearchRoot: vi.fn().mockName('Wails.removeSearchRoot'),
      startSearchIndex: vi.fn().mockName('Wails.startSearchIndex'),
      cancelSearchIndex: vi.fn().mockName('Wails.cancelSearchIndex'),
      searchDocuments: vi.fn().mockName('Wails.searchDocuments'),
      clearSearchIndex: vi.fn().mockName('Wails.clearSearchIndex'),
      openDirectoryDialog: vi.fn().mockName('Wails.openDirectoryDialog'),
      openPath: vi.fn().mockName('Wails.openPath'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
      searchProgress$: progressSubject.asObservable(),
      searchState$: stateSubject.asObservable(),
    } as unknown as MockedObject<Wails>;

    wailsSpy.getSearchStatus.mockResolvedValue(sampleStatus());
    wailsSpy.listSearchRoots.mockResolvedValue({
      success: true,
      message: 'roots listed',
      roots: [],
    });
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
    wailsSpy.addSearchRoot.mockResolvedValue({
      success: true,
      message: 'folder added',
      root: sampleRoot({ id: 2, path: '/tmp/new' }),
    });
    wailsSpy.removeSearchRoot.mockResolvedValue({
      success: true,
      message: 'folder removed',
    });
    wailsSpy.startSearchIndex.mockResolvedValue({
      success: true,
      message: 'indexing started',
      runId: 'run-1',
    });
    wailsSpy.cancelSearchIndex.mockResolvedValue({
      success: true,
      message: 'cancellation requested',
    });
    wailsSpy.searchDocuments.mockResolvedValue(sampleSearchResponse());
    wailsSpy.clearSearchIndex.mockResolvedValue({
      success: true,
      message: 'index cleared',
    });
    wailsSpy.openPath.mockResolvedValue({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'revealed',
    });

    await TestBed.configureTestingModule({
      imports: [ContentSearch],
      providers: [provideZonelessChangeDetection(), { provide: Wails, useValue: wailsSpy }],
    }).compileComponents();
  });

  afterEach(() => {
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
    vi.useRealTimers();
  });

  it('loads status and roots and renders the empty initial state', async () => {
    await open();
    expect(wailsSpy.getSearchStatus).toHaveBeenCalled();
    expect(wailsSpy.listSearchRoots).toHaveBeenCalled();
    expect(text('.content-search-roots-empty')).toContain('No folders yet');
    expect(text('.content-search-empty')).toContain('No indexed folders');
    expect(query('.content-search-index-start')?.hasAttribute('disabled')).toBe(
      true,
    );
    expect(query('.content-search-clear-open')?.hasAttribute('disabled')).toBe(
      true,
    );
  });

  it('shows store recovery warnings from status', async () => {
    await open([], sampleStatus({ warnings: ['The search index was corrupt and was rebuilt.'] }));
    expect(text('.content-search-warning')).toContain('corrupt');
  });

  it('adds and removes indexed folders through the dialog and root RPCs', async () => {
    const first = sampleRoot();
    await open([first]);
    expect(text('.content-search-root-path')).toBe('/tmp/library');

    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/new');
    click('.content-search-add-root');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.addSearchRoot).toHaveBeenCalledWith('/tmp/new');
    expect(queryAll('.content-search-root').length).toBe(2);
    expect(text('.content-search-roots-list')).toContain('/tmp/new');

    click('.content-search-remove-root');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.removeSearchRoot).toHaveBeenCalledWith(1);
    expect(queryAll('.content-search-root').length).toBe(1);
    expect(text('.content-search-roots-list')).not.toContain('/tmp/library');
  });

  it('shows root addition errors without duplicating roots', async () => {
    await open([]);
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/library');
    wailsSpy.addSearchRoot.mockResolvedValue({
      success: false,
      message: 'This folder is already indexed: /tmp/library',
      error: {
        code: 'SEARCH_ROOT_EXISTS',
        message: 'This folder is already indexed: /tmp/library',
      },
    });

    click('.content-search-add-root');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(text('.content-search-error-banner')).toContain('already indexed');
    expect(queryAll('.content-search-root').length).toBe(0);
  });

  it('starts indexing, renders progress events and finishes on state events', async () => {
    await open([sampleRoot()]);
    wailsSpy.startSearchIndex.mockResolvedValue({
      success: true,
      message: 'indexing started',
      runId: 'run-1',
    });

    click('.content-search-index-start');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.startSearchIndex).toHaveBeenCalledWith(false);
    expect(query('.content-search-cancel')).not.toBeNull();
    expect(query('.content-search-clear-open')?.hasAttribute('disabled')).toBe(
      true,
    );

    progressSubject.next({
      runId: 'run-1',
      status: 'running',
      progress: {
        current: 4,
        total: 10,
        stage: 'extracting',
        message: 'Extracting',
      },
      totals: {
        ...EMPTY_TOTALS,
        roots: 1,
        filesScanned: 10,
        filesIndexed: 2,
      },
    });
    detectChanges(fixture);

    expect(text('.content-search-progress-stage')).toContain('Extracting text');
    expect(text('.content-search-progress-stage')).toContain('40%');
    expect(text('.content-search-progress-detail')).toContain('4 / 10');
    expect(
      query('.content-search-progress-track')?.getAttribute('aria-valuenow'),
    ).toBe('40');

    wailsSpy.getSearchStatus.mockResolvedValue(
      sampleStatus({
        summary: { ...EMPTY_SUMMARY, roots: 1, indexedFiles: 10, files: 10 },
      }),
    );
    stateSubject.next(
      sampleState({
        status: 'success',
        success: true,
        totals: {
          ...EMPTY_TOTALS,
          roots: 1,
          filesScanned: 10,
          filesIndexed: 10,
        },
      }),
    );
    await whenStable(fixture);
    detectChanges(fixture);

    expect(query('.content-search-cancel')).toBeNull();
    expect(text('.content-search-index .badge')).toBe('Indexed');
    expect(query('.content-search-index-start')?.hasAttribute('disabled')).toBe(
      false,
    );
    expect(text('.content-search-index')).toContain('10');
  });

  it('re-index requests a forced run and cancel calls the cancel RPC', async () => {
    await open([sampleRoot()]);
    wailsSpy.startSearchIndex.mockResolvedValue({
      success: true,
      message: 'indexing started',
      runId: 'run-1',
    });

    click('.content-search-reindex');
    await whenStable(fixture);
    detectChanges(fixture);
    expect(wailsSpy.startSearchIndex).toHaveBeenCalledWith(true);

    click('.content-search-cancel');
    await whenStable(fixture);
    detectChanges(fixture);
    expect(wailsSpy.cancelSearchIndex).toHaveBeenCalledTimes(1);
    expect(query('.content-search-cancel')?.hasAttribute('disabled')).toBe(
      true,
    );

    stateSubject.next(
      sampleState({
        status: 'cancelled',
        success: false,
        message: 'indexing cancelled',
      }),
    );
    await whenStable(fixture);
    detectChanges(fixture);
    expect(text('.content-search-index .badge')).toBe('Cancelled');
    expect(query('.content-search-cancel')).toBeNull();
  });

  it('searches with filters, renders safe highlighted snippets and opens results', async () => {
    wailsSpy.searchDocuments.mockResolvedValue(
      sampleSearchResponse({
        hits: [
          sampleHit({
            snippet: `<script>alert(1)</script> ${SEARCH_SNIPPET_START}needle${SEARCH_SNIPPET_END} tail`,
            truncated: true,
          }),
        ],
        total: 1,
      }),
    );
    await open([sampleRoot(), sampleRoot({ id: 2, path: '/tmp/other' })]);

    chip('.content-search-kind', 'PDF').click();
    chip('.content-search-extension', 'txt').click();
    chip('.content-search-extension', 'pdf').click();
    setSelect('#search-root', '2');
    setInput('#search-folder', '/tmp/other/docs');
    setInput('#search-min-size', '2');
    setInput('#search-max-size', '10');
    expect(chip('.content-search-kind', 'PDF').getAttribute('aria-pressed')).toBe('true');
    expect(chip('.content-search-extension', 'pdf').getAttribute('aria-pressed')).toBe('true');
    detectChanges(fixture);

    await submitQuery('alpha "beta" -gamma');

    expect(wailsSpy.searchDocuments).toHaveBeenCalledTimes(1);
    const request = wailsSpy.searchDocuments.mock.calls[0][0];
    expect(request).toEqual({
      query: 'alpha "beta" -gamma',
      kinds: ['pdf'],
      extensions: ['txt', 'pdf'],
      rootId: 2,
      folder: '/tmp/other/docs',
      minSizeBytes: 2 * 1024,
      maxSizeBytes: 10 * 1024,
      limit: SEARCH_PAGE_SIZE,
      offset: 0,
    });

    expect(text('.content-search-results-summary')).toContain(
      'Showing 1 of 1 matches',
    );
    expect(text('.content-search-hit-name')).toBe('report.pdf');
    expect(text('.content-search-hit-path')).toBe('/tmp/library/report.pdf');
    expect(query('.content-search-truncated')).not.toBeNull();
    const marks = queryAll<HTMLElement>('.content-search-snippet mark');
    expect(marks.map((mark) => mark.textContent)).toEqual(['needle']);
    const snippet = query<HTMLElement>('.content-search-snippet');
    expect(snippet?.querySelector('script')).toBeNull();
    expect(snippet?.textContent).toContain('<script>alert(1)</script>');

    click('.content-search-open');
    click('.content-search-reveal');
    await whenStable(fixture);
    expect(wailsSpy.openPath).toHaveBeenCalledWith('/tmp/library/report.pdf');
    expect(wailsSpy.revealInFolder).toHaveBeenCalledWith(
      '/tmp/library/report.pdf',
    );
  });

  it('shows empty results, search errors and invalid size validation', async () => {
    await open([sampleRoot()]);
    wailsSpy.searchDocuments.mockResolvedValueOnce(
      sampleSearchResponse({ hits: [], total: 0 }),
    );

    await submitQuery('missing');
    expect(text('.content-search-empty')).toContain('No matches');

    wailsSpy.searchDocuments.mockResolvedValueOnce({
      success: false,
      message: 'The search could not run.',
      hits: [],
      total: 0,
      totalCapped: false,
      limit: SEARCH_PAGE_SIZE,
      offset: 0,
      error: { code: 'SEARCH_QUERY_INVALID', message: 'Bad query.' },
    });
    await submitQuery('bad');
    expect(text('.content-search-search-error')).toContain('Bad query.');

    wailsSpy.searchDocuments.mockClear();
    setInput('#search-min-size', '-5');
    await submitQuery('query');
    expect(wailsSpy.searchDocuments).not.toHaveBeenCalled();
    expect(text('.content-search-search-error')).toContain(
      'non-negative numbers in KB',
    );
  });

  it('loads more results and appends them', async () => {
    const first = sampleHit({ id: 1, path: '/tmp/a.txt', name: 'a.txt', kind: 'text' });
    const second = sampleHit({ id: 2, path: '/tmp/b.txt', name: 'b.txt', kind: 'text' });
    wailsSpy.searchDocuments
      .mockResolvedValueOnce(
        sampleSearchResponse({ hits: [first], total: 2, offset: 0 }),
      )
      .mockResolvedValueOnce(
        sampleSearchResponse({ hits: [second], total: 2, offset: 1 }),
      );
    await open([sampleRoot()]);

    await submitQuery('needle');
    expect(queryAll('.content-search-hit').length).toBe(1);
    expect(query('.content-search-load-more')).not.toBeNull();

    click('.content-search-load-more');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.searchDocuments).toHaveBeenCalledTimes(2);
    expect(wailsSpy.searchDocuments.mock.calls[1][0].offset).toBe(1);
    expect(queryAll('.content-search-hit').length).toBe(2);
    expect(query('.content-search-load-more')).toBeNull();
  });

  it('debounces typed queries and submits on form submit', async () => {
    vi.useFakeTimers();
    await open([sampleRoot()]);

    const input = query<HTMLInputElement>('#search-query');
    if (!input) {
      throw new Error('Missing query input');
    }
    input.value = 'debounced';
    input.dispatchEvent(new Event('input', { bubbles: true }));
    detectChanges(fixture);
    expect(wailsSpy.searchDocuments).not.toHaveBeenCalled();

    vi.advanceTimersByTime(SEARCH_QUERY_DEBOUNCE_MS);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(wailsSpy.searchDocuments).toHaveBeenCalledTimes(1);
    expect(wailsSpy.searchDocuments.mock.calls[0][0].query).toBe('debounced');
  });

  it('requires blocking confirmation before clearing the index', async () => {
    const root = sampleRoot();
    await open([root], sampleStatus({
      summary: { ...EMPTY_SUMMARY, roots: 1, files: 3, indexedFiles: 3 },
    }));

    click('.content-search-clear-open');
    detectChanges(fixture);
    expect(query('.content-search-clear-dialog')).not.toBeNull();
    expect(text('.content-search-clear-dialog')).toContain(
      'Source files are not touched',
    );

    click('.content-search-clear-cancel');
    detectChanges(fixture);
    expect(query('.content-search-clear-dialog')).toBeNull();
    expect(wailsSpy.clearSearchIndex).not.toHaveBeenCalled();

    click('.content-search-clear-open');
    detectChanges(fixture);
    click('.content-search-clear-confirm');
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.clearSearchIndex).toHaveBeenCalledTimes(1);
    expect(query('.content-search-clear-dialog')).toBeNull();
    expect(queryAll('.content-search-root').length).toBe(0);
    expect(text('.content-search-empty')).toContain('No indexed folders');
  });

  it('splits snippet markers safely even when unbalanced', () => {
    const parts: SnippetPart[] = component.snippetParts(
      `lead ${SEARCH_SNIPPET_START}open ${SEARCH_SNIPPET_END}mid ${SEARCH_SNIPPET_END}${SEARCH_SNIPPET_START}tail`,
    );
    expect(parts).toEqual([
      { text: 'lead ', highlighted: false },
      { text: 'open ', highlighted: true },
      { text: 'mid ', highlighted: false },
      { text: 'tail', highlighted: true },
    ]);
    expect(component.snippetParts('')).toEqual([]);
    const openOnly = component.snippetParts(`a ${SEARCH_SNIPPET_START}b`);
    expect(openOnly).toEqual([
      { text: 'a ', highlighted: false },
      { text: 'b', highlighted: true },
    ]);
  });
});
