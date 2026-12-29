import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import { Subject, takeUntil } from 'rxjs';

import {
  LucideFolderSearch as FolderSearch,
  LucideDynamicIcon,
  LucidePlus as Plus,
  LucideRotateCw as RotateCw,
  LucideScanSearch as ScanSearch,
  LucideSearch as SearchIcon,
  LucideShieldCheck as ShieldCheck,
  LucideTrash2 as Trash2,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';
import { I18nService } from '../../services/i18n.service';
import {
  JobProgress,
  SearchError,
  SearchHit,
  SearchIndexState,
  SearchIndexSummary,
  SearchIndexTotals,
  SearchProgressEvent,
  SearchRequest,
  SearchRoot,
  Wails,
} from '../../services/wails';
import { formatBytes, formatRelativeTime } from '../../utils/format';
import { isTerminalJobStatus } from '../../utils/job-status';
import type { TranslationKey } from '../../i18n';

/** FTS5 highlight markers agreed with internal/search. */
export const SEARCH_SNIPPET_START = '\u0001';
export const SEARCH_SNIPPET_END = '\u0002';
export const SEARCH_PAGE_SIZE = 50;
export const SEARCH_QUERY_DEBOUNCE_MS = 350;

export interface SnippetPart {
  text: string;
  highlighted: boolean;
}

interface ActionMessage {
  tone: 'success' | 'warning' | 'danger';
  text: string;
}

interface IndexOption {
  id: string;
  labelKey: TranslationKey;
}

export const SEARCH_KIND_OPTIONS: readonly IndexOption[] = [
  { id: 'text', labelKey: 'content-search.search.kind.text' },
  { id: 'html', labelKey: 'content-search.search.kind.html' },
  { id: 'epub', labelKey: 'content-search.search.kind.epub' },
  { id: 'docx', labelKey: 'content-search.search.kind.docx' },
  { id: 'pdf', labelKey: 'content-search.search.kind.pdf' },
  { id: 'subtitle', labelKey: 'content-search.search.kind.subtitle' },
];

export const SEARCH_EXTENSION_OPTIONS: readonly string[] = [
  'txt',
  'md',
  'log',
  'csv',
  'tex',
  'html',
  'htm',
  'epub',
  'docx',
  'pdf',
  'srt',
  'vtt',
  'ass',
];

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

const EMPTY_PROGRESS: JobProgress = {
  current: 0,
  total: 0,
  stage: 'walking',
  message: '',
};

/**
 * Local content search page.
 *
 * It is a Library page, not a conversion tool: it manages indexed folders,
 * starts/cancels the local SQLite FTS5 indexer, and searches the index with
 * bounded snippets rendered safely as text spans.
 */
@Component({
  selector: 'app-content-search',
  standalone: true,
  imports: [LucideDynamicIcon],
  templateUrl: './content-search.html',
  styleUrl: './content-search.css',
})
export class ContentSearch implements OnInit, OnDestroy {
  private readonly wailsService = inject(Wails);
  private readonly i18n = inject(I18nService);

  readonly shieldIcon = ShieldCheck;
  readonly plusIcon = Plus;
  readonly removeIcon = X;
  readonly searchIcon = SearchIcon;
  readonly scanIcon = ScanSearch;
  readonly alertIcon = TriangleAlert;
  readonly clearIcon = Trash2;
  readonly reindexIcon = RotateCw;
  readonly revealIcon = FolderSearch;

  readonly kindOptions = SEARCH_KIND_OPTIONS;
  readonly extensionOptions = SEARCH_EXTENSION_OPTIONS;
  readonly formatBytes = formatBytes;

  // Search form.
  readonly query = signal('');
  readonly selectedKinds = signal<ReadonlySet<string>>(new Set());
  readonly selectedExtensions = signal<ReadonlySet<string>>(new Set());
  readonly rootFilter = signal('');
  readonly folderFilter = signal('');
  readonly minSizeKiB = signal('');
  readonly maxSizeKiB = signal('');
  readonly searching = signal(false);
  readonly loadingMore = signal(false);
  readonly searched = signal(false);
  readonly searchError = signal('');
  readonly hits = signal<SearchHit[]>([]);
  readonly total = signal(0);
  readonly totalCapped = signal(false);
  readonly nextOffset = signal(0);

  // Index state and folders.
  readonly roots = signal<SearchRoot[]>([]);
  readonly rootsLoading = signal(true);
  readonly rootsBusy = signal(false);
  readonly status = signal<SearchIndexState | null>(null);
  readonly summary = signal<SearchIndexSummary>({ ...EMPTY_SUMMARY });
  readonly warnings = signal<string[]>([]);
  readonly running = signal(false);
  readonly starting = signal(false);
  readonly cancelling = signal(false);
  readonly clearing = signal(false);
  readonly clearConfirmOpen = signal(false);
  readonly errorBanner = signal('');
  readonly actionMessage = signal<ActionMessage | null>(null);
  readonly activeRunId = signal('');

  private readonly destroy$ = new Subject<void>();
  private searchTimer: ReturnType<typeof setTimeout> | null = null;

  readonly hasActiveFilters = computed(
    () =>
      this.selectedKinds().size > 0 ||
      this.selectedExtensions().size > 0 ||
      this.rootFilter().trim() !== '' ||
      this.folderFilter().trim() !== '' ||
      this.minSizeKiB().trim() !== '' ||
      this.maxSizeKiB().trim() !== '',
  );

  readonly indexing = computed(
    () =>
      this.running() ||
      (() => {
        const state = this.status();
        return !!state && !!state.runId && !isTerminalJobStatus(state.status);
      })(),
  );

  readonly canStartIndex = computed(
    () => this.roots().length > 0 && !this.indexing() && !this.starting(),
  );

  readonly canClearIndex = computed(
    () =>
      !this.indexing() &&
      !this.clearing() &&
      (this.roots().length > 0 ||
        this.summary().files > 0 ||
        this.summary().indexedFiles > 0),
  );

  readonly canInterpretSearch = computed(() => this.query().trim().length > 0);

  readonly resultsSummary = computed(() => {
    if (!this.searched()) {
      return '';
    }
    if (this.totalCapped()) {
      return this.i18n.t('content-search.search.resultsSummaryCapped', {
        shown: this.hits().length,
        total: this.total(),
      });
    }
    return this.i18n.t('content-search.search.resultsSummary', {
      shown: this.hits().length,
      total: this.total(),
    });
  });

  readonly hasMore = computed(
    () =>
      this.searched() &&
      this.hits().length > 0 &&
      this.hits().length < this.total() &&
      !this.searching() &&
      !this.loadingMore(),
  );

  readonly currentProgress = computed<JobProgress>(() => {
    const state = this.status();
    return state?.progress ?? EMPTY_PROGRESS;
  });

  readonly progressPercent = computed<number | null>(() => {
    const state = this.status();
    if (!state) {
      return null;
    }
    if (isTerminalJobStatus(state.status)) {
      return state.status === 'success' || state.status === 'partial_success'
        ? 100
        : null;
    }
    const progress = state.progress;
    if (progress.total <= 0) {
      return null;
    }
    if (progress.stage !== 'extracting' && progress.stage !== 'finalizing') {
      return null;
    }

    return Math.min(
      100,
      Math.max(0, Math.round((progress.current / progress.total) * 100)),
    );
  });

  readonly stageLabel = computed(() => {
    const state = this.status();
    const progress = this.currentProgress();
    switch (progress.stage) {
      case 'walking':
        return this.i18n.t('content-search.index.stage.walking');
      case 'extracting':
        return this.i18n.t('content-search.index.stage.extracting');
      case 'finalizing':
        return this.i18n.t('content-search.index.stage.finalizing');
      case 'done':
        return this.i18n.t('content-search.index.stage.done');
      default:
        return (
          (state?.status === 'queued' &&
            this.i18n.t('content-search.index.status.queued')) ||
          this.i18n.t('content-search.index.progressIdle')
        );
    }
  });

  readonly progressDetail = computed(() => {
    const state = this.status();
    const progress = this.currentProgress();
    switch (progress.stage) {
      case 'extracting':
        return progress.total > 0
          ? this.i18n.t('content-search.index.progressExtracting', {
              current: progress.current,
              total: progress.total,
            })
          : '';
      case 'finalizing':
        return progress.current > 0
          ? this.i18n.t('content-search.index.progressSaved', {
              count: progress.current,
            })
          : this.i18n.t('content-search.index.progressSaved', { count: 0 });
      case 'walking': {
        const count = state?.totals.filesScanned || progress.current || 0;
        return count > 0
          ? this.i18n.t('content-search.index.progressWalking', { count })
          : '';
      }
      default:
        return state?.message?.trim() || '';
    }
  });

  constructor() {
    this.wailsService.searchProgress$
      ?.pipe(takeUntil(this.destroy$))
      .subscribe((event) => {
        this.applyProgressEvent(event);
      });

    this.wailsService.searchState$
      ?.pipe(takeUntil(this.destroy$))
      .subscribe((state) => {
        this.applyState(state, false);
      });
  }

  async ngOnInit(): Promise<void> {
    await Promise.all([this.loadStatus(), this.loadRoots()]);
  }

  ngOnDestroy(): void {
    if (this.searchTimer !== null) {
      clearTimeout(this.searchTimer);
      this.searchTimer = null;
    }
    this.destroy$.next();
    this.destroy$.complete();
  }

  // ---- Data loading -------------------------------------------------------

  async loadStatus(): Promise<void> {
    const response = await this.wailsService.getSearchStatus();
    if (!response.success) {
      this.errorBanner.set(
        this.errorText(response.error, response.message, 'content-search.search.error'),
      );
      return;
    }
    this.summary.set(response.summary ?? { ...EMPTY_SUMMARY });
    this.warnings.set(response.warnings ?? []);
    this.running.set(response.running);
    if (response.state) {
      this.applyState(response.state, true);
    } else if (!response.running) {
      this.status.set(null);
      this.activeRunId.set('');
    }
  }

  async loadRoots(): Promise<void> {
    this.rootsLoading.set(true);
    const response = await this.wailsService.listSearchRoots();
    this.rootsLoading.set(false);
    if (!response.success) {
      this.errorBanner.set(
        this.errorText(response.error, response.message, 'content-search.roots.addError'),
      );
      return;
    }
    this.roots.set(response.roots ?? []);
  }

  // ---- Search form --------------------------------------------------------

  onQueryInput(event: Event): void {
    this.query.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.scheduleSearch();
  }

  onSubmit(event: Event): void {
    event.preventDefault();
    this.cancelScheduledSearch();
    void this.runSearch(true);
  }

  onKindToggle(kind: string): void {
    this.selectedKinds.update((current) => toggleInSet(current, kind));
  }

  isKindSelected(kind: string): boolean {
    return this.selectedKinds().has(kind);
  }

  onExtensionToggle(ext: string): void {
    this.selectedExtensions.update((current) => toggleInSet(current, ext));
  }

  isExtensionSelected(ext: string): boolean {
    return this.selectedExtensions().has(ext);
  }

  onRootFilterChange(event: Event): void {
    this.rootFilter.set((event.target as HTMLSelectElement | null)?.value ?? '');
  }

  onFolderFilterInput(event: Event): void {
    this.folderFilter.set((event.target as HTMLInputElement | null)?.value ?? '');
  }

  onMinSizeInput(event: Event): void {
    this.minSizeKiB.set((event.target as HTMLInputElement | null)?.value ?? '');
  }

  onMaxSizeInput(event: Event): void {
    this.maxSizeKiB.set((event.target as HTMLInputElement | null)?.value ?? '');
  }

  clearQuery(): void {
    this.cancelScheduledSearch();
    this.query.set('');
    this.hits.set([]);
    this.total.set(0);
    this.totalCapped.set(false);
    this.nextOffset.set(0);
    this.searched.set(false);
    this.searchError.set('');
  }

  resetFilters(): void {
    this.selectedKinds.set(new Set());
    this.selectedExtensions.set(new Set());
    this.rootFilter.set('');
    this.folderFilter.set('');
    this.minSizeKiB.set('');
    this.maxSizeKiB.set('');
    if (this.query().trim().length > 0) {
      void this.runSearch(true);
    }
  }

  loadMore(): void {
    if (!this.hasMore()) {
      return;
    }
    void this.runSearch(false);
  }

  private scheduleSearch(): void {
    this.cancelScheduledSearch();
    const query = this.query().trim();
    if (!query) {
      this.searchError.set('');
      return;
    }
    this.searchTimer = setTimeout(() => {
      this.searchTimer = null;
      void this.runSearch(true);
    }, SEARCH_QUERY_DEBOUNCE_MS);
  }

  private cancelScheduledSearch(): void {
    if (this.searchTimer !== null) {
      clearTimeout(this.searchTimer);
      this.searchTimer = null;
    }
  }

  private buildRequest(query: string, offset: number, limit: number): SearchRequest | null {
    const minBytes = this.parseSizeKiB(this.minSizeKiB());
    if (minBytes === 'invalid') {
      this.searchError.set(this.i18n.t('content-search.search.invalidSize'));
      return null;
    }
    const maxBytes = this.parseSizeKiB(this.maxSizeKiB());
    if (maxBytes === 'invalid') {
      this.searchError.set(this.i18n.t('content-search.search.invalidSize'));
      return null;
    }
    if (minBytes !== undefined && maxBytes !== undefined && minBytes > maxBytes) {
      this.searchError.set(this.i18n.t('content-search.search.invalidSize'));
      return null;
    }

    const kinds = this.kindOptions
      .map((option) => option.id)
      .filter((id) => this.selectedKinds().has(id));
    const extensions = this.extensionOptions.filter((ext) =>
      this.selectedExtensions().has(ext),
    );
    const rootIdValue = Number(this.rootFilter());
    const rootId =
      this.rootFilter().trim() !== '' && Number.isFinite(rootIdValue)
        ? rootIdValue
        : undefined;
    const folder = this.folderFilter().trim();

    return {
      query,
      kinds: kinds.length > 0 ? kinds : undefined,
      extensions: extensions.length > 0 ? extensions : undefined,
      rootId: rootId !== undefined ? rootId : undefined,
      folder: folder !== '' ? folder : undefined,
      minSizeBytes: minBytes,
      maxSizeBytes: maxBytes,
      limit,
      offset,
    };
  }

  private parseSizeKiB(raw: string): number | undefined | 'invalid' {
    const trimmed = raw.trim();
    if (trimmed === '') {
      return undefined;
    }
    const value = Number(trimmed);
    if (!Number.isFinite(value) || value < 0) {
      return 'invalid';
    }
    return Math.round(value * 1024);
  }

  async runSearch(reset: boolean): Promise<void> {
    const query = this.query().trim();
    if (!query) {
      this.searchError.set(this.i18n.t('content-search.search.emptyQuery'));
      return;
    }
    if (reset ? this.searching() : this.loadingMore()) {
      return;
    }
    const offset = reset ? 0 : this.nextOffset();
    const request = this.buildRequest(query, offset, SEARCH_PAGE_SIZE);
    if (!request) {
      return;
    }
    this.searchError.set('');
    if (reset) {
      this.searching.set(true);
    } else {
      this.loadingMore.set(true);
    }
    const response = await this.wailsService.searchDocuments(request);
    if (reset) {
      this.searching.set(false);
    } else {
      this.loadingMore.set(false);
    }
    if (!response.success) {
      this.searchError.set(
        this.errorText(response.error, response.message, 'content-search.search.error'),
      );
      return;
    }
    const newHits = response.hits ?? [];
    if (reset) {
      this.hits.set(newHits);
    } else {
      this.hits.update((current) => [...current, ...newHits]);
    }
    this.total.set(response.total);
    this.totalCapped.set(response.totalCapped);
    this.nextOffset.set(response.offset + newHits.length);
    this.searched.set(true);
  }

  // ---- Results ------------------------------------------------------------

  /**
   * Splits an FTS snippet into plain and highlighted text spans. The returned
   * data is rendered through Angular interpolation only; no HTML is injected.
   */
  snippetParts(snippet: string): SnippetPart[] {
    const parts: SnippetPart[] = [];
    if (!snippet) {
      return parts;
    }
    let buffer = '';
    let highlighted = false;
    const push = () => {
      if (buffer.length > 0) {
        parts.push({ text: buffer, highlighted });
        buffer = '';
      }
    };
    for (const char of snippet) {
      if (char === SEARCH_SNIPPET_START) {
        if (!highlighted) {
          push();
          highlighted = true;
        }
        continue;
      }
      if (char === SEARCH_SNIPPET_END) {
        if (highlighted) {
          push();
          highlighted = false;
        }
        continue;
      }
      buffer += char;
    }
    push();
    return parts;
  }

  kindLabel(kind: string): string {
    return this.i18n.tOr(`content-search.search.kind.${kind}`, kind);
  }

  statusLabel(status: string): string {
    return this.i18n.tOr(`content-search.index.status.${status}`, status);
  }

  statusBadgeClass(status: string): string {
    switch (status) {
      case 'success':
      case 'partial_success':
        return 'badge-success';
      case 'failed':
        return 'badge-danger';
      case 'cancelled':
      case 'interrupted':
        return 'badge-warning';
      case 'running':
      case 'queued':
        return 'badge-info';
      default:
        return 'badge-neutral';
    }
  }

  relativeTime(timestamp?: number): string {
    if (!timestamp) {
      return '';
    }
    return formatRelativeTime(timestamp, this.i18n.locale(), (key, params) =>
      this.i18n.t(key, params),
    );
  }

  async openResult(hit: SearchHit): Promise<void> {
    const response = await this.wailsService.openPath(hit.path);
    if (!response.success) {
      this.searchError.set(
        response.message || this.i18n.t('content-search.search.openFailed'),
      );
    }
  }

  async revealResult(hit: SearchHit): Promise<void> {
    const response = await this.wailsService.revealInFolder(hit.path);
    if (!response.success) {
      this.searchError.set(
        response.message || this.i18n.t('content-search.search.revealFailed'),
      );
    }
  }

  // ---- Folders and indexing ----------------------------------------------

  async addRoot(): Promise<void> {
    if (this.rootsBusy() || this.indexing()) {
      return;
    }
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }
    this.rootsBusy.set(true);
    this.errorBanner.set('');
    this.actionMessage.set(null);
    const response = await this.wailsService.addSearchRoot(directory);
    this.rootsBusy.set(false);
    if (!response.success) {
      this.errorBanner.set(
        this.errorText(response.error, response.message, 'content-search.roots.addError'),
      );
      return;
    }
    if (response.root) {
      const root = response.root;
      this.roots.update((current) =>
        current.some((entry) => entry.id === root.id)
          ? current
          : [...current, root],
      );
    }
    this.actionMessage.set({
      tone: 'success',
      text: this.i18n.t('content-search.roots.added'),
    });
    void this.refreshStatusOnly();
  }

  async removeRoot(root: SearchRoot): Promise<void> {
    if (this.rootsBusy() || this.indexing()) {
      return;
    }
    this.rootsBusy.set(true);
    this.errorBanner.set('');
    this.actionMessage.set(null);
    const response = await this.wailsService.removeSearchRoot(root.id);
    this.rootsBusy.set(false);
    if (!response.success) {
      this.errorBanner.set(
        this.errorText(response.error, response.message, 'content-search.roots.removeError'),
      );
      return;
    }
    this.roots.update((current) => current.filter((entry) => entry.id !== root.id));
    if (this.rootFilter() === String(root.id)) {
      this.rootFilter.set('');
    }
    this.actionMessage.set({
      tone: 'success',
      text: this.i18n.t('content-search.roots.removed'),
    });
    void this.refreshStatusOnly();
  }

  async startIndex(forceFull: boolean): Promise<void> {
    if (!this.canStartIndex()) {
      if (this.roots().length === 0) {
        this.errorBanner.set(this.i18n.t('content-search.index.noRoots'));
      }
      return;
    }
    this.starting.set(true);
    this.errorBanner.set('');
    this.actionMessage.set(null);
    const response = await this.wailsService.startSearchIndex(forceFull);
    this.starting.set(false);
    if (!response.success) {
      this.errorBanner.set(
        this.errorText(response.error, response.message, 'content-search.index.startError'),
      );
      return;
    }
    if (response.runId) {
      this.activeRunId.set(response.runId);
    }
    this.running.set(true);
    this.actionMessage.set({
      tone: 'success',
      text: this.i18n.t('content-search.index.started'),
    });
    const current = this.status();
    if (!current || current.runId !== response.runId) {
      const now = Date.now();
      this.status.set({
        runId: response.runId ?? '',
        status: 'queued',
        success: false,
        message: '',
        progress: { ...EMPTY_PROGRESS, message: 'Queued' },
        totals: { ...EMPTY_TOTALS, roots: this.roots().length },
        startedAt: now,
        warnings: [],
      });
    }
  }

  async cancelIndex(): Promise<void> {
    if (!this.indexing() || this.cancelling()) {
      return;
    }
    this.cancelling.set(true);
    const response = await this.wailsService.cancelSearchIndex();
    if (!response.success) {
      this.cancelling.set(false);
      this.errorBanner.set(
        this.errorText(response.error, response.message, 'content-search.index.cancelError'),
      );
      return;
    }
    this.actionMessage.set({
      tone: 'warning',
      text: this.i18n.t('content-search.index.requested'),
    });
  }

  openClearConfirm(): void {
    if (!this.canClearIndex()) {
      return;
    }
    this.clearConfirmOpen.set(true);
  }

  cancelClearConfirm(): void {
    if (this.clearing()) {
      return;
    }
    this.clearConfirmOpen.set(false);
  }

  async confirmClear(): Promise<void> {
    if (this.clearing() || this.indexing()) {
      return;
    }
    this.clearing.set(true);
    this.errorBanner.set('');
    const response = await this.wailsService.clearSearchIndex();
    this.clearing.set(false);
    this.clearConfirmOpen.set(false);
    if (!response.success) {
      this.errorBanner.set(
        this.errorText(response.error, response.message, 'content-search.index.clearError'),
      );
      return;
    }
    this.roots.set([]);
    this.rootFilter.set('');
    this.hits.set([]);
    this.total.set(0);
    this.totalCapped.set(false);
    this.nextOffset.set(0);
    this.searched.set(false);
    this.searchError.set('');
    this.status.set(null);
    this.activeRunId.set('');
    this.running.set(false);
    this.summary.set({ ...EMPTY_SUMMARY });
    this.warnings.set([]);
    this.actionMessage.set({
      tone: 'success',
      text: this.i18n.t('content-search.index.cleared'),
    });
  }

  private async refreshStatusOnly(): Promise<void> {
    const response = await this.wailsService.getSearchStatus();
    if (!response.success) {
      return;
    }
    this.summary.set(response.summary ?? { ...EMPTY_SUMMARY });
    this.warnings.set(response.warnings ?? []);
  }

  // ---- Events -------------------------------------------------------------

  private applyProgressEvent(event: SearchProgressEvent): void {
    const active = this.activeRunId();
    if (active && event.runId && event.runId !== active) {
      return;
    }
    if (event.runId) {
      this.activeRunId.set(event.runId);
    }
    this.running.set(!isTerminalJobStatus(event.status));
    const current = this.status();
    if (current && current.runId === event.runId) {
      this.status.set({
        ...current,
        status: event.status,
        progress: event.progress,
        totals: event.totals,
      });
      return;
    }
    this.status.set({
      runId: event.runId ?? '',
      status: event.status,
      success: false,
      message: '',
      progress: event.progress,
      totals: event.totals,
      startedAt: Date.now(),
      warnings: [],
    });
  }

  private applyState(state: SearchIndexState, fromStatus: boolean): void {
    const active = this.activeRunId();
    if (!fromStatus && active && state.runId && state.runId !== active) {
      return;
    }
    if (!fromStatus && state.runId) {
      this.activeRunId.set(state.runId);
    } else if (fromStatus && state.runId && !active) {
      this.activeRunId.set(state.runId);
    }
    this.status.set(state);
    this.running.set(!isTerminalJobStatus(state.status));
    if (isTerminalJobStatus(state.status)) {
      this.running.set(false);
      this.cancelling.set(false);
      if (!fromStatus) {
        void this.refreshStatusOnly();
      }
    }
  }

  private errorText(
    error: SearchError | null | undefined,
    fallbackMessage: string,
    translationKey: TranslationKey,
  ): string {
    return error?.message || fallbackMessage || this.i18n.t(translationKey);
  }
}

function toggleInSet(source: ReadonlySet<string>, value: string): ReadonlySet<string> {
  const next = new Set(source);
  if (next.has(value)) {
    next.delete(value);
  } else {
    next.add(value);
  }
  return next;
}
