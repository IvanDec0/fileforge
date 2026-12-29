import {
  Component,
  HostListener,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal
} from '@angular/core';
import {
  LucideCopy as Copy,
  LucideFolderSearch as FolderSearch,
  LucideDynamicIcon,
  LucidePlus as Plus,
  LucideScanSearch as ScanSearch,
  LucideShieldCheck as ShieldCheck,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';
import { Subject, takeUntil } from 'rxjs';

import {
  CleanupExecuteResponse,
  CleanupGroupSelection,
  CleanupItem,
  CleanupPlanResponse,
  CleanupRequest,
  DuplicateScanBadExtension,
  DuplicateScanBigFile,
  DuplicateScanBrokenFile,
  DuplicateScanEmptyFile,
  DuplicateScanEmptyFolder,
  DuplicateScanFolderRollup,
  DuplicateScanGroup,
  DuplicateScanInvalidSymlink,
  DuplicateScanPlanResponse,
  DuplicateScanProgressEvent,
  DuplicateScanRequest,
  DuplicateScanSimilarGroup,
  DuplicateScanSimilarMember,
  DuplicateScanState,
  DuplicateScanTemporaryFile,
  JobProgress,
  Wails,
} from '../../services/wails';
import { I18nService } from '../../services/i18n.service';
import { ClipboardService } from '../../services/clipboard.service';
import { fileName, formatBytes, formatRelativeTime } from '../../utils/format';
import { isTerminalJobStatus } from '../../utils/job-status';
import type { TranslationKey } from '../../i18n';
import { DuplicatesTreemap } from './treemap';

export type DuplicateScanMode =
  | 'exact'
  | 'similarImages'
  | 'similarVideos'
  | 'bigFiles'
  | 'brokenFiles'
  | 'emptyFiles'
  | 'emptyFolders'
  | 'temporaryFiles'
  | 'invalidSymlinks'
  | 'badExtensions'
  | 'diskUsage';

export type CleanupKeepPolicy =
  | 'keepOldest'
  | 'keepNewest'
  | 'keepLargest'
  | 'keepSmallest'
  | 'keepShortestPath';

type ActionTone = 'success' | 'warning' | 'danger';

interface ActionMessage {
  tone: ActionTone;
  text: string;
}

interface ModeOption {
  id: DuplicateScanMode;
  labelKey: TranslationKey;
  hintKey: TranslationKey;
}

/** Paths visible per group before the "show all" control. */
const VISIBLE_PATHS = 3;

/** Interface defaults, mirrored from the duplicates service. */
export const DUPLICATES_DEFAULT_MIN_SIZE_KIB = 4;
export const DUPLICATES_DEFAULT_MAX_FILES = 20_000;
export const DUPLICATES_MODE_MAX_FILES = 500_000;
export const DUPLICATES_DEFAULT_MAX_DISTANCE = 5;
export const DUPLICATES_MAX_DISTANCE = 16;
export const DUPLICATES_DEFAULT_BIG_FILES = 100;

export const DUPLICATE_MODE_OPTIONS: readonly ModeOption[] = [
  { id: 'exact', labelKey: 'duplicates.mode.exact', hintKey: 'duplicates.mode.exactHint' },
  {
    id: 'similarImages',
    labelKey: 'duplicates.mode.similarImages',
    hintKey: 'duplicates.mode.similarImagesHint',
  },
  {
    id: 'similarVideos',
    labelKey: 'duplicates.mode.similarVideos',
    hintKey: 'duplicates.mode.similarVideosHint',
  },
  { id: 'bigFiles', labelKey: 'duplicates.mode.bigFiles', hintKey: 'duplicates.mode.bigFilesHint' },
  {
    id: 'brokenFiles',
    labelKey: 'duplicates.mode.brokenFiles',
    hintKey: 'duplicates.mode.brokenFilesHint',
  },
  {
    id: 'emptyFiles',
    labelKey: 'duplicates.mode.emptyFiles',
    hintKey: 'duplicates.mode.emptyFilesHint',
  },
  {
    id: 'emptyFolders',
    labelKey: 'duplicates.mode.emptyFolders',
    hintKey: 'duplicates.mode.emptyFoldersHint',
  },
  {
    id: 'temporaryFiles',
    labelKey: 'duplicates.mode.temporaryFiles',
    hintKey: 'duplicates.mode.temporaryFilesHint',
  },
  {
    id: 'invalidSymlinks',
    labelKey: 'duplicates.mode.invalidSymlinks',
    hintKey: 'duplicates.mode.invalidSymlinksHint',
  },
  {
    id: 'badExtensions',
    labelKey: 'duplicates.mode.badExtensions',
    hintKey: 'duplicates.mode.badExtensionsHint',
  },
  {
    id: 'diskUsage',
    labelKey: 'duplicates.mode.diskUsage',
    hintKey: 'duplicates.mode.diskUsageHint',
  },
] as const;

export const CLEANUP_KEEP_POLICY_OPTIONS: readonly {
  id: CleanupKeepPolicy;
  labelKey: TranslationKey;
}[] = [
  { id: 'keepOldest', labelKey: 'duplicates.cleanup.policy.keepOldest' },
  { id: 'keepNewest', labelKey: 'duplicates.cleanup.policy.keepNewest' },
  { id: 'keepLargest', labelKey: 'duplicates.cleanup.policy.keepLargest' },
  { id: 'keepSmallest', labelKey: 'duplicates.cleanup.policy.keepSmallest' },
  {
    id: 'keepShortestPath',
    labelKey: 'duplicates.cleanup.policy.keepShortestPath',
  },
] as const;

/**
 * Read-only library scan page.
 *
 * Inputs are folders, not files, so this page deliberately has no file drop,
 * job queue or plan card. It starts a scan, renders the events it emits, and
 * never offers a delete, move or cleanup action.
 */
@Component({
  selector: 'app-duplicates',
  standalone: true,
  imports: [LucideDynamicIcon, DuplicatesTreemap],
  templateUrl: './duplicates.html',
  styleUrl: './duplicates.css',
})
export class Duplicates implements OnInit, OnDestroy {
  private readonly wailsService = inject(Wails);
  private readonly clipboard = inject(ClipboardService);

  readonly i18n = inject(I18nService);

  readonly shieldIcon = ShieldCheck;
  readonly plusIcon = Plus;
  readonly removeIcon = X;
  readonly scanIcon = ScanSearch;
  readonly alertIcon = TriangleAlert;
  readonly copyIcon = Copy;
  readonly revealIcon = FolderSearch;

  /** Exposed to the template; the helper is pure. */
  readonly formatBytes = formatBytes;
  readonly fileName = fileName;

  readonly modeOptions = DUPLICATE_MODE_OPTIONS;
  readonly keepPolicyOptions = CLEANUP_KEEP_POLICY_OPTIONS;
  readonly maxDistanceLimit = DUPLICATES_MAX_DISTANCE;

  readonly folders = signal<string[]>([]);
  readonly mode = signal<DuplicateScanMode>('exact');
  readonly recursive = signal(true);
  readonly minSizeKiB = signal(String(DUPLICATES_DEFAULT_MIN_SIZE_KIB));
  readonly extensionsText = signal('');
  readonly maxFilesText = signal(String(DUPLICATES_DEFAULT_MAX_FILES));
  readonly unlimitedFiles = signal(false);
  readonly maxDistance = signal(DUPLICATES_DEFAULT_MAX_DISTANCE);
  readonly bigFilesLimitText = signal(String(DUPLICATES_DEFAULT_BIG_FILES));
  readonly formError = signal('');
  readonly formAttempted = signal(false);

  readonly plan = signal<DuplicateScanPlanResponse | null>(null);
  readonly planLoading = signal(false);

  readonly scans = signal<DuplicateScanState[]>([]);
  readonly historyLoading = signal(true);
  readonly historyError = signal('');

  readonly activeScanId = signal('');
  readonly activeScan = signal<DuplicateScanState | null>(null);
  readonly liveProgress = signal<JobProgress | null>(null);
  readonly starting = signal(false);
  readonly cancelling = signal(false);
  readonly actionMessage = signal<ActionMessage | null>(null);

  readonly expandedGroups = signal<ReadonlySet<string>>(new Set());
  readonly thumbnails = signal<ReadonlyMap<string, string | null>>(new Map());

  readonly selectedPaths = signal<ReadonlySet<string>>(new Set());
  readonly groupPolicies = signal<ReadonlyMap<string, CleanupKeepPolicy>>(new Map());
  readonly referencePathsText = signal('');
  readonly cleanupBusy = signal(false);
  readonly cleanupPlan = signal<CleanupPlanResponse | null>(null);
  readonly cleanupModalOpen = signal(false);
  readonly cleanupExecuting = signal(false);
  readonly cleanupResult = signal<CleanupExecuteResponse | null>(null);
  readonly cleanupRestoring = signal(false);

  /** A state event can arrive before the start RPC resolves; keep it aside. */
  private pendingState: DuplicateScanState | null = null;

  private readonly destroy$ = new Subject<void>();
  private planTimer: ReturnType<typeof setTimeout> | null = null;

  readonly scanning = computed(() => {
    const scan = this.activeScan();
    return !!scan && !!scan.scanId && !isTerminalJobStatus(scan.status);
  });

  readonly scanFailed = computed(
    () => this.activeScan()?.status === 'failed',
  );

  readonly scanCancelled = computed(
    () => this.activeScan()?.status === 'cancelled',
  );

  readonly showResults = computed(() => {
    const status = this.activeScan()?.status;
    return status === 'success' || status === 'partial_success';
  });

  readonly resultMode = computed<DuplicateScanMode>(
    () => normalizeMode(this.activeScan()?.mode) ?? this.mode(),
  );

  readonly isExactMode = computed(() => this.mode() === 'exact');
  readonly isSimilarMode = computed(
    () => this.mode() === 'similarImages' || this.mode() === 'similarVideos',
  );
  readonly isVideoSimilarity = computed(
    () => this.mode() === 'similarVideos',
  );
  readonly isBigFilesMode = computed(() => this.mode() === 'bigFiles');
  readonly isBrokenMode = computed(() => this.mode() === 'brokenFiles');
  readonly isEmptyFoldersMode = computed(() => this.mode() === 'emptyFolders');
  readonly isBadExtensionsMode = computed(() => this.mode() === 'badExtensions');
  readonly isDiskUsageMode = computed(() => this.mode() === 'diskUsage');

  readonly hasSelection = computed(
    () => this.selectedPaths().size > 0 || this.groupPolicies().size > 0,
  );
  readonly canOpenCleanup = computed(
    () =>
      this.showResults() &&
      this.hasSelection() &&
      !this.cleanupBusy() &&
      !this.scanning(),
  );

  /** Groups are re-sorted defensively: largest waste first, always. */
  readonly groups = computed<DuplicateScanGroup[]>(() =>
    [...(this.activeScan()?.groups ?? [])].sort(
      (left, right) =>
        right.wastedBytes - left.wastedBytes ||
        right.sizeBytes - left.sizeBytes ||
        left.hash.localeCompare(right.hash),
    ),
  );

  readonly similarGroups = computed<DuplicateScanSimilarGroup[]>(() => {
    const groups = this.activeScan()?.similarGroups ?? [];
    return [...groups].sort(
      (left, right) =>
        right.count - left.count ||
        left.representative.localeCompare(right.representative),
    );
  });

  readonly bigFiles = computed<DuplicateScanBigFile[]>(
    () => this.activeScan()?.bigFiles ?? [],
  );

  readonly folderRollup = computed<DuplicateScanFolderRollup[]>(
    () => this.activeScan()?.folderRollup ?? [],
  );

  readonly brokenFiles = computed<DuplicateScanBrokenFile[]>(
    () => this.activeScan()?.brokenFiles ?? [],
  );

  readonly emptyFiles = computed<DuplicateScanEmptyFile[]>(
    () => this.activeScan()?.emptyFiles ?? [],
  );

  readonly emptyFolders = computed<DuplicateScanEmptyFolder[]>(
    () => this.activeScan()?.emptyFolders ?? [],
  );

  readonly temporaryFiles = computed<DuplicateScanTemporaryFile[]>(
    () => this.activeScan()?.temporaryFiles ?? [],
  );

  readonly invalidSymlinks = computed<DuplicateScanInvalidSymlink[]>(
    () => this.activeScan()?.invalidSymlinks ?? [],
  );

  readonly badExtensions = computed<DuplicateScanBadExtension[]>(
    () => this.activeScan()?.badExtensions ?? [],
  );

  readonly diskUsage = computed(() => this.activeScan()?.diskUsage ?? null);

  readonly warnings = computed(() => this.activeScan()?.warnings ?? []);

  readonly totals = computed(() => this.activeScan()?.totals ?? null);

  readonly matchedCount = computed(() => this.totals()?.matched ?? 0);
  readonly foldersScanned = computed(() => this.totals()?.foldersScanned ?? 0);

  readonly cleanupPlanItems = computed<CleanupItem[]>(
    () => this.cleanupPlan()?.items ?? [],
  );
  readonly cleanupPlanWarnings = computed(
    () => this.cleanupPlan()?.warnings ?? [],
  );

  readonly cleanupPlanSummary = computed(() => {
    const plan = this.cleanupPlan();
    if (!plan) {
      return '';
    }

    return this.i18n.t('duplicates.cleanup.modal.summary', {
      items: this.cleanupItemsLabel(plan.totalItems),
      size: formatBytes(plan.totalBytes),
    });
  });

  readonly planWarnings = computed(() => this.plan()?.warnings ?? []);

  readonly comparisonLabel = computed(() => {
    const comparisons = this.plan()?.comparisons ?? 0;
    if (comparisons <= 0) {
      return '';
    }

    return comparisons.toLocaleString(this.i18n.locale());
  });

  readonly thresholdWarning = computed(() => {
    const distance = this.maxDistance();
    if (distance > DUPLICATES_DEFAULT_MAX_DISTANCE) {
      return this.i18n.t('duplicates.threshold.high');
    }
    if (distance === 0) {
      return this.i18n.t('duplicates.threshold.exactOnly');
    }

    return this.i18n.t('duplicates.threshold.live');
  });

  readonly currentProgress = computed<JobProgress | null>(
    () => this.liveProgress() ?? this.activeScan()?.progress ?? null,
  );

  readonly progressPercent = computed<number | null>(() => {
    const scan = this.activeScan();
    if (!scan) {
      return null;
    }
    if (isTerminalJobStatus(scan.status)) {
      return scan.status === 'success' || scan.status === 'partial_success'
        ? 100
        : null;
    }

    const progress = this.currentProgress();
    if (!progress || progress.total <= 0) {
      return null;
    }
    if (progress.stage !== 'hashing' && progress.stage !== 'comparing' && progress.stage !== 'probing') {
      return null;
    }

    return Math.min(
      100,
      Math.max(0, Math.round((progress.current / progress.total) * 100)),
    );
  });

  readonly stageLabel = computed(() => {
    const progress = this.currentProgress();
    const stage = (progress?.stage ?? '').trim();

    switch (stage) {
      case 'walking':
        return this.i18n.t('duplicates.scan.stage.walking');
      case 'hashing':
        return this.i18n.t('duplicates.scan.stage.hashing');
      case 'comparing':
        return this.i18n.t('duplicates.scan.stage.comparing');
      case 'probing':
        return this.i18n.t('duplicates.scan.stage.probing');
      case 'done':
        return this.i18n.t('duplicates.scan.stage.done');
      default:
        return progress?.message?.trim() || this.i18n.t('duplicates.scan.title');
    }
  });

  readonly progressDetail = computed(() => {
    const progress = this.currentProgress();
    if (!progress) {
      return '';
    }

    switch (progress.stage) {
      case 'hashing':
        return progress.total > 0
          ? this.i18n.t('duplicates.scan.hashed', {
              current: progress.current,
              total: progress.total,
            })
          : '';
      case 'comparing':
        return progress.total > 0
          ? this.i18n.t('duplicates.scan.compared', {
              current: progress.current,
              total: progress.total,
            })
          : '';
      case 'probing':
        return progress.total > 0
          ? this.i18n.t('duplicates.scan.probed', {
              current: progress.current,
              total: progress.total,
            })
          : '';
      case 'walking':
        return progress.current > 0
          ? this.i18n.t('duplicates.scan.walked', { count: progress.current })
          : '';
      default:
        return progress.message?.trim() ?? '';
    }
  });

  constructor() {
    this.wailsService.duplicateProgress$
      ?.pipe(takeUntil(this.destroy$))
      .subscribe((event) => {
        this.applyProgressEvent(event);
      });

    this.wailsService.duplicateState$
      ?.pipe(takeUntil(this.destroy$))
      .subscribe((state) => {
        this.applyStateEvent(state);
      });
  }

  async ngOnInit(): Promise<void> {
    await this.loadHistory(true);
  }

  ngOnDestroy(): void {
    if (this.planTimer !== null) {
      clearTimeout(this.planTimer);
    }
    this.destroy$.next();
    this.destroy$.complete();
  }

  // ---- Form ---------------------------------------------------------------

  async addFolder(): Promise<void> {
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }

    if (this.isDiskUsageMode()) {
      // A treemap has one root folder; picking another replaces the current.
      this.folders.set([directory]);
    } else {
      this.folders.update((folders) =>
        folders.includes(directory) ? folders : [...folders, directory],
      );
    }
    this.formError.set('');
    this.schedulePlan();
  }

  removeFolder(path: string): void {
    this.folders.update((folders) => folders.filter((folder) => folder !== path));
    this.formError.set('');
    this.schedulePlan();
  }

  selectMode(mode: DuplicateScanMode): void {
    if (this.mode() === mode || this.scanning()) {
      return;
    }

    this.mode.set(mode);
    this.applyModeDefaults(mode);
    this.formError.set('');
    this.schedulePlan();
  }

  onRecursiveToggle(event: Event): void {
    this.recursive.set(
      (event.target as HTMLInputElement | null)?.checked ?? false,
    );
    this.schedulePlan();
  }

  onMinSizeInput(event: Event): void {
    this.minSizeKiB.set((event.target as HTMLInputElement | null)?.value ?? '');
  }

  onExtensionsInput(event: Event): void {
    this.extensionsText.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  onMaxFilesInput(event: Event): void {
    this.maxFilesText.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  onUnlimitedToggle(event: Event): void {
    this.unlimitedFiles.set(
      (event.target as HTMLInputElement | null)?.checked ?? false,
    );
  }

  onMaxDistanceInput(event: Event): void {
    const value = Number((event.target as HTMLInputElement | null)?.value ?? '');
    if (Number.isFinite(value)) {
      this.maxDistance.set(value);
    }
  }

  onMaxDistanceChange(): void {
    this.schedulePlan();
  }

  onBigFilesLimitInput(event: Event): void {
    this.bigFilesLimitText.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  async startScan(): Promise<void> {
    if (this.starting() || this.scanning()) {
      return;
    }

    this.formAttempted.set(true);
    this.formError.set('');
    this.actionMessage.set(null);

    const request = this.buildRequest();
    if (!request) {
      return;
    }

    await this.refreshPlan(request);

    this.starting.set(true);
    const response = await this.wailsService.startDuplicateScan(request);
    this.starting.set(false);

    if (!response.success) {
      this.formError.set(
        this.friendlyMessage(
          response.message,
          this.i18n.t('duplicates.error.start'),
        ),
      );
      return;
    }

    const scanId = (response.scanId ?? '').trim();
    if (!scanId) {
      this.formError.set(this.i18n.t('duplicates.error.start'));
      return;
    }

    this.resetCleanupUi();
    this.activeScanId.set(scanId);
    const pending = this.pendingState;
    if (pending && pending.scanId === scanId) {
      this.applyState(pending, false);
    }

    const snapshot = await this.wailsService.getDuplicateScan(scanId);
    if (snapshot.success && snapshot.scan) {
      this.applyState(snapshot.scan, false);
    }

    void this.loadHistory(false);
  }

  async cancelScan(): Promise<void> {
    const scanId = this.activeScanId();
    if (!scanId || this.cancelling() || !this.scanning()) {
      return;
    }

    this.cancelling.set(true);
    const response = await this.wailsService.cancelDuplicateScan(scanId);
    this.cancelling.set(false);

    if (!response.success) {
      this.actionMessage.set({
        tone: 'danger',
        text: this.friendlyMessage(
          response.message,
          this.i18n.t('duplicates.error.cancel'),
        ),
      });
      return;
    }

    this.actionMessage.set({
      tone: 'warning',
      text: this.i18n.t('duplicates.scan.requested'),
    });
  }

  // ---- Plan ---------------------------------------------------------------

  private schedulePlan(): void {
    if (this.planTimer !== null) {
      clearTimeout(this.planTimer);
    }
    this.planTimer = setTimeout(() => {
      this.planTimer = null;
      const request = this.buildRequest(false);
      if (request) {
        void this.refreshPlan(request);
      } else {
        this.plan.set(null);
      }
    }, 180);
  }

  private async refreshPlan(request: DuplicateScanRequest): Promise<void> {
    if (this.folders().length === 0) {
      this.plan.set(null);
      return;
    }

    this.planLoading.set(true);
    const plan = await this.wailsService.previewDuplicateScan(request);
    this.planLoading.set(false);
    this.plan.set(plan);
  }

  // ---- Results ------------------------------------------------------------

  selectScan(scan: DuplicateScanState): void {
    if (!scan.scanId) {
      return;
    }

    this.actionMessage.set(null);
    this.applyState(scan, false);

    if (!isTerminalJobStatus(scan.status)) {
      void this.reloadScan(scan.scanId);
    }
  }

  groupTitle(group: DuplicateScanGroup): string {
    const first = group.paths[0] ?? '';
    return fileName(first) || group.hash.slice(0, 12);
  }

  groupCountLabel(group: DuplicateScanGroup): string {
    return group.count === 1
      ? this.i18n.t('duplicates.group.filesOne', { count: group.count })
      : this.i18n.t('duplicates.group.filesMany', { count: group.count });
  }

  groupSizeLabel(group: DuplicateScanGroup): string {
    return this.i18n.t('duplicates.group.size', {
      size: formatBytes(group.sizeBytes),
    });
  }

  groupWastedLabel(group: DuplicateScanGroup): string {
    return this.i18n.t('duplicates.group.wasted', {
      size: formatBytes(group.wastedBytes),
    });
  }

  isGroupExpanded(hash: string): boolean {
    return this.expandedGroups().has(hash);
  }

  visiblePaths(group: DuplicateScanGroup): string[] {
    return this.isGroupExpanded(group.hash)
      ? group.paths
      : group.paths.slice(0, VISIBLE_PATHS);
  }

  hasMorePaths(group: DuplicateScanGroup): boolean {
    return group.paths.length > VISIBLE_PATHS;
  }

  toggleGroup(hash: string): void {
    this.expandedGroups.update((current) => {
      const next = new Set(current);
      if (next.has(hash)) {
        next.delete(hash);
      } else {
        next.add(hash);
      }
      return next;
    });
  }

  similarTitle(group: DuplicateScanSimilarGroup): string {
    return fileName(group.representative) || group.hash.slice(0, 12);
  }

  similarCountLabel(group: DuplicateScanSimilarGroup): string {
    return group.count === 1
      ? this.i18n.t('duplicates.group.filesOne', { count: group.count })
      : this.i18n.t('duplicates.group.filesMany', { count: group.count });
  }

  similarWastedLabel(group: DuplicateScanSimilarGroup): string {
    return this.i18n.t('duplicates.group.wasted', {
      size: formatBytes(group.wastedBytes),
    });
  }

  memberDistanceLabel(member: DuplicateScanSimilarMember): string {
    return this.i18n.t('duplicates.similar.distance', {
      distance: member.distance,
    });
  }

  memberFrameLabel(member: DuplicateScanSimilarMember): string {
    if (member.frameA === undefined || member.frameB === undefined) {
      return '';
    }
    if (member.frameA === null || member.frameB === null) {
      return '';
    }

    return this.i18n.t('duplicates.similar.frames', {
      left: member.frameA.toFixed(1),
      right: member.frameB.toFixed(1),
    });
  }

  representativeThumbnail(path: string): string | null {
    return this.thumbnails().get(path) ?? null;
  }

  bigFileSize(file: DuplicateScanBigFile): string {
    return formatBytes(file.sizeBytes);
  }

  rollupLabel(rollup: DuplicateScanFolderRollup): string {
    return this.i18n.t('duplicates.big.rollupRow', {
      files: rollup.files,
      size: formatBytes(rollup.sizeBytes),
    });
  }

  brokenReasonLabel(reason: string): string {
    return this.i18n.tOr(
      `duplicates.broken.reason.${reason}`,
      reason,
    );
  }

  brokenKindLabel(kind: string): string {
    return this.i18n.tOr(`duplicates.broken.kind.${kind}`, kind);
  }

  async revealPath(path: string): Promise<void> {
    const response = await this.wailsService.revealInFolder(path);
    if (!response.success) {
      this.actionMessage.set({
        tone: 'danger',
        text: this.friendlyMessage(
          response.message,
          this.i18n.t('duplicates.group.revealFailed'),
        ),
      });
    }
  }

  async copyPath(path: string): Promise<void> {
    const copied = await this.clipboard.writeText(path);
    if (!copied) {
      this.actionMessage.set({
        tone: 'danger',
        text: this.i18n.t('duplicates.group.copyFailed'),
      });
      return;
    }

    this.actionMessage.set({
      tone: 'success',
      text: this.i18n.t('duplicates.group.copied'),
    });
  }

  // ---- Cleanup ------------------------------------------------------------

  isPathSelected(path: string): boolean {
    return this.selectedPaths().has(path);
  }

  onPathCheckbox(path: string, event: Event): void {
    const checked = (event.target as HTMLInputElement | null)?.checked ?? false;
    this.selectedPaths.update((current) => {
      const next = new Set(current);
      if (checked) {
        next.add(path);
      } else {
        next.delete(path);
      }
      return next;
    });
    // Toggling a path explicitly in a group with a keep policy switches that
    // group back to manual selection so the two rules cannot conflict.
    const groupKey = this.policyGroupForPath(path);
    if (groupKey) {
      this.groupPolicies.update((current) => {
        if (!current.has(groupKey)) {
          return current;
        }
        const next = new Map(current);
        next.delete(groupKey);
        return next;
      });
    }
  }

  groupPolicy(groupKey: string): CleanupKeepPolicy | '' {
    return this.groupPolicies().get(groupKey) ?? '';
  }

  onGroupPolicyChange(groupKey: string, event: Event): void {
    const value = ((event.target as HTMLSelectElement | null)?.value ??
      '') as CleanupKeepPolicy | '';
    if (!this.isKeepPolicy(value)) {
      this.groupPolicies.update((current) => {
        if (!current.has(groupKey)) {
          return current;
        }
        const next = new Map(current);
        next.delete(groupKey);
        return next;
      });
      return;
    }

    this.groupPolicies.update((current) => {
      const next = new Map(current);
      next.set(groupKey, value);
      return next;
    });
    // A keep policy owns the whole group, so drop explicit selections inside
    // it; the backend selects every member except the kept one.
    const groupPaths = this.groupPathsForKey(groupKey);
    if (groupPaths.size > 0) {
      this.selectedPaths.update((current) => {
        const next = new Set(current);
        for (const path of groupPaths) {
          next.delete(path);
        }
        return next;
      });
    }
  }

  policyLabel(policy: CleanupKeepPolicy): string {
    return this.i18n.tOr(`duplicates.cleanup.policy.${policy}`, policy);
  }

  onReferencePathsInput(event: Event): void {
    this.referencePathsText.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  clearSelection(): void {
    if (this.cleanupBusy() || this.cleanupExecuting()) {
      return;
    }
    this.selectedPaths.set(new Set());
    this.groupPolicies.set(new Map());
  }

  async openCleanupPreview(): Promise<void> {
    if (!this.canOpenCleanup()) {
      return;
    }
    const scanId = this.activeScanId();
    if (!scanId) {
      return;
    }

    this.actionMessage.set(null);
    const request = this.buildCleanupRequest(scanId);
    this.cleanupBusy.set(true);
    const plan = await this.wailsService.planCleanup(request);
    this.cleanupBusy.set(false);
    if (!plan.success) {
      this.cleanupModalOpen.set(false);
      this.cleanupPlan.set(null);
      this.actionMessage.set({
        tone: 'danger',
        text: this.cleanupErrorMessage(
          plan.code,
          plan.message,
          'duplicates.cleanup.error.plan',
        ),
      });
      return;
    }

    this.cleanupPlan.set(plan);
    this.cleanupModalOpen.set(true);
  }

  cancelCleanupPreview(): void {
    if (this.cleanupExecuting()) {
      return;
    }
    this.cleanupModalOpen.set(false);
  }

  async confirmCleanup(): Promise<void> {
    const plan = this.cleanupPlan();
    if (
      !plan ||
      plan.totalItems <= 0 ||
      this.cleanupExecuting() ||
      !this.cleanupModalOpen()
    ) {
      return;
    }
    const scanId = this.activeScanId();
    if (!scanId) {
      return;
    }

    const request = this.buildCleanupRequest(scanId);
    this.cleanupExecuting.set(true);
    const result = await this.wailsService.executeCleanup(request);
    this.cleanupExecuting.set(false);
    this.cleanupModalOpen.set(false);
    this.cleanupPlan.set(null);
    if (!result.success) {
      this.actionMessage.set({
        tone: 'danger',
        text: this.cleanupErrorMessage(
          result.code,
          result.message,
          'duplicates.cleanup.error.execute',
        ),
      });
      return;
    }

    this.selectedPaths.set(new Set());
    this.groupPolicies.set(new Map());
    this.cleanupResult.set(result);
    if (result.trashedCount > 0) {
      this.removeTrashedItems(result.trashed);
      this.actionMessage.set({
        tone: 'success',
        text: this.i18n.t('duplicates.cleanup.result.summary', {
          count: result.trashedCount,
          size: formatBytes(result.trashedBytes),
        }),
      });
      return;
    }

    this.actionMessage.set({
      tone: 'warning',
      text: this.cleanupItemsLabel(result.skipped.length),
    });
  }

  dismissCleanupResult(): void {
    this.cleanupResult.set(null);
  }

  async restoreCleanup(): Promise<void> {
    const result = this.cleanupResult();
    const entryId = (result?.historyEntryId ?? '').trim();
    if (!result || !entryId || this.cleanupRestoring()) {
      return;
    }

    this.cleanupRestoring.set(true);
    const restored = await this.wailsService.restoreJob(entryId);
    this.cleanupRestoring.set(false);
    if (!restored.success) {
      this.actionMessage.set({
        tone: 'danger',
        text: this.friendlyMessage(
          restored.message,
          this.i18n.t('duplicates.cleanup.result.restoreFailed'),
        ),
      });
      return;
    }

    const count = restored.moved.length;
    this.actionMessage.set({
      tone: 'success',
      text: this.i18n.t('duplicates.cleanup.result.restored', { count }),
    });
    this.cleanupResult.set(null);
    const scanId = this.activeScanId();
    if (scanId) {
      await this.reloadScan(scanId);
      void this.loadHistory(false);
    }
  }

  cleanupKindLabel(kind: string): string {
    if (kind === 'directory') {
      return this.i18n.t('duplicates.cleanup.kind.directory');
    }
    if (kind === 'symlink') {
      return this.i18n.t('duplicates.cleanup.kind.symlink');
    }

    return this.i18n.t('duplicates.cleanup.kind.file');
  }

  cleanupSkipLabel(code: string | undefined, fallback: string): string {
    if (!code) {
      return fallback;
    }

    return this.i18n.tOr(`duplicates.cleanup.skip.${code}`, fallback);
  }

  @HostListener('document:keydown', ['$event'])
  onDocumentKeydown(event: KeyboardEvent): void {
    if (!this.cleanupModalOpen()) {
      return;
    }
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      this.cancelCleanupPreview();
    }
  }

  private buildCleanupRequest(scanId: string): CleanupRequest {
    const groupSelections: CleanupGroupSelection[] = Array.from(
      this.groupPolicies(),
    ).map(([groupKey, policy]) => ({ groupKey, policy }));

    return {
      scanId,
      action: 'trash',
      selectedPaths: Array.from(this.selectedPaths()),
      groupSelections,
      referencePaths: this.parseReferencePaths(),
    };
  }

  private parseReferencePaths(): string[] {
    const parsed = this.referencePathsText()
      .split(/[\n,]+/)
      .map((entry) => entry.trim())
      .filter((entry) => entry.length > 0);

    return Array.from(new Set(parsed));
  }

  private cleanupErrorMessage(
    code: string | undefined,
    message: string,
    fallbackKey: TranslationKey,
  ): string {
    if (code === 'stale_scan') {
      return this.i18n.t('duplicates.cleanup.error.staleScan');
    }
    if (code === 'nothing_selected') {
      return this.i18n.t('duplicates.cleanup.error.nothingSelected');
    }

    return this.friendlyMessage(message, this.i18n.t(fallbackKey));
  }

  private cleanupItemsLabel(count: number): string {
    return count === 1
      ? this.i18n.t('duplicates.cleanup.itemsOne')
      : this.i18n.t('duplicates.cleanup.itemsMany', { count });
  }

  private isKeepPolicy(value: string): value is CleanupKeepPolicy {
    return (
      value === 'keepOldest' ||
      value === 'keepNewest' ||
      value === 'keepLargest' ||
      value === 'keepSmallest' ||
      value === 'keepShortestPath'
    );
  }

  private policyGroupForPath(path: string): string | null {
    for (const key of this.groupPolicies().keys()) {
      if (this.groupPathsForKey(key).has(path)) {
        return key;
      }
    }

    return null;
  }

  private groupPathsForKey(groupKey: string): Set<string> {
    const paths = new Set<string>();
    const scan = this.activeScan();
    if (!scan) {
      return paths;
    }
    for (const group of scan.groups ?? []) {
      if (group.hash === groupKey) {
        for (const path of group.paths) {
          paths.add(path);
        }
      }
    }
    for (const group of scan.similarGroups ?? []) {
      if (group.hash === groupKey || group.representative === groupKey) {
        for (const member of group.members ?? []) {
          paths.add(member.path);
        }
        if (group.representative) {
          paths.add(group.representative);
        }
      }
    }

    return paths;
  }

  private resetCleanupUi(): void {
    this.selectedPaths.set(new Set());
    this.groupPolicies.set(new Map());
    this.referencePathsText.set('');
    this.cleanupBusy.set(false);
    this.cleanupPlan.set(null);
    this.cleanupModalOpen.set(false);
    this.cleanupExecuting.set(false);
    this.cleanupResult.set(null);
    this.cleanupRestoring.set(false);
  }

  private removeTrashedItems(trashed: CleanupItem[]): void {
    const scan = this.activeScan();
    if (!scan || trashed.length === 0) {
      return;
    }
    const trashedSet = new Set(trashed.map((item) => item.path));
    const filtered = filterScanState(scan, trashedSet);
    this.activeScan.set(filtered);
    this.scans.update((scans) =>
      scans.map((entry) =>
        entry.scanId === filtered.scanId ? filtered : entry,
      ),
    );
  }

  // ---- History ------------------------------------------------------------

  isActiveScan(scan: DuplicateScanState): boolean {
    return scan.scanId === this.activeScanId();
  }

  historySummary(scan: DuplicateScanState): string {
    const mode = normalizeMode(scan.mode) ?? 'exact';
    switch (mode) {
      case 'similarImages':
      case 'similarVideos':
        if ((scan.similarGroups ?? []).length === 0) {
          return this.i18n.t('duplicates.history.noSimilar');
        }
        return this.i18n.t('duplicates.history.similarSummary', {
          groups: (scan.similarGroups ?? []).length,
          size: formatBytes(scan.totals.wastedBytes),
        });
      case 'bigFiles':
        return this.i18n.t('duplicates.history.bigSummary', {
          count: (scan.bigFiles ?? []).length,
        });
      case 'brokenFiles':
        return this.i18n.t('duplicates.history.brokenSummary', {
          count: (scan.brokenFiles ?? []).length,
        });
      case 'emptyFiles':
        return this.i18n.t('duplicates.history.emptyFilesSummary', {
          count: (scan.emptyFiles ?? []).length,
        });
      case 'emptyFolders':
        return this.i18n.t('duplicates.history.emptyFoldersSummary', {
          count: (scan.emptyFolders ?? []).length,
        });
      case 'temporaryFiles':
        return this.i18n.t('duplicates.history.temporaryFilesSummary', {
          count: (scan.temporaryFiles ?? []).length,
        });
      case 'invalidSymlinks':
        return this.i18n.t('duplicates.history.invalidSymlinksSummary', {
          count: (scan.invalidSymlinks ?? []).length,
        });
      case 'badExtensions':
        return this.i18n.t('duplicates.history.badExtensionsSummary', {
          count: (scan.badExtensions ?? []).length,
        });
      case 'diskUsage':
        if (!scan.diskUsage || scan.diskUsage.totalFiles === 0) {
          return this.i18n.t('duplicates.history.diskUsageEmpty');
        }
        return this.i18n.t('duplicates.history.diskUsageSummary', {
          files: scan.diskUsage.totalFiles,
          size: formatBytes(scan.diskUsage.totalBytes),
        });
      default:
        if (scan.totals.groups === 0) {
          return this.i18n.t('duplicates.history.noGroups');
        }
        return this.i18n.t('duplicates.history.summary', {
          groups: scan.totals.groups,
          size: formatBytes(scan.totals.wastedBytes),
        });
    }
  }

  modeLabel(mode: string | undefined): string {
    const normalized = normalizeMode(mode) ?? 'exact';
    return this.i18n.tOr(
      `duplicates.mode.${normalized}`,
      normalized,
    );
  }

  scanStartedLabel(scan: DuplicateScanState | null): string {
    const time = scan ? this.relativeTime(scan.startedAt) : '';
    return time ? this.i18n.t('duplicates.history.started', { time }) : '';
  }

  relativeTime(timestamp: number | undefined): string {
    return formatRelativeTime(
      timestamp ?? 0,
      this.i18n.locale(),
      (key, params) => this.i18n.t(key, params),
    );
  }

  scanStatusLabel(status: string | undefined): string {
    switch (status) {
      case 'queued':
        return this.i18n.t('duplicates.status.queued');
      case 'running':
        return this.i18n.t('duplicates.status.running');
      case 'success':
        return this.i18n.t('duplicates.status.success');
      case 'partial_success':
        return this.i18n.t('duplicates.status.partial');
      case 'failed':
        return this.i18n.t('duplicates.status.failed');
      case 'cancelled':
        return this.i18n.t('duplicates.status.cancelled');
      case 'interrupted':
        return this.i18n.t('duplicates.status.interrupted');
      default:
        return status?.trim() || this.i18n.t('duplicates.status.running');
    }
  }

  scanBadgeClass(status: string | undefined): string {
    switch (status) {
      case 'success':
        return 'badge badge-success';
      case 'partial_success':
      case 'interrupted':
        return 'badge badge-warning';
      case 'failed':
        return 'badge badge-danger';
      case 'queued':
      case 'running':
        return 'badge badge-info';
      default:
        return 'badge badge-neutral';
    }
  }

  // ---- Internals ----------------------------------------------------------

  private applyModeDefaults(mode: DuplicateScanMode): void {
    const exact = mode === 'exact';
    if (this.minSizeKiB().trim() === String(DUPLICATES_DEFAULT_MIN_SIZE_KIB) || this.minSizeKiB().trim() === '0') {
      this.minSizeKiB.set(exact ? String(DUPLICATES_DEFAULT_MIN_SIZE_KIB) : '0');
    }
    if (
      this.maxFilesText().trim() === String(DUPLICATES_DEFAULT_MAX_FILES) ||
      this.maxFilesText().trim() === String(DUPLICATES_MODE_MAX_FILES)
    ) {
      this.maxFilesText.set(
        String(exact ? DUPLICATES_DEFAULT_MAX_FILES : DUPLICATES_MODE_MAX_FILES),
      );
    }
  }

  private buildRequest(requireFolders = true): DuplicateScanRequest | null {
    if (this.folders().length === 0) {
      if (requireFolders) {
        this.formError.set(this.i18n.t('duplicates.error.folders'));
      }
      return null;
    }

    const diskUsage = this.isDiskUsageMode();
    if (diskUsage && this.folders().length > 1) {
      if (requireFolders) {
        this.formError.set(this.i18n.t('duplicates.error.diskUsageOneFolder'));
      }
      return null;
    }

    const minRaw = this.minSizeKiB().trim();
    const defaultMinKiB = this.isExactMode() ? DUPLICATES_DEFAULT_MIN_SIZE_KIB : 0;
    let minKiB = diskUsage ? 0 : defaultMinKiB;
    if (!diskUsage && minRaw.length > 0) {
      if (!/^\d+$/.test(minRaw) || Number(minRaw) < 0) {
        if (requireFolders) {
          this.formError.set(this.i18n.t('duplicates.error.minSize'));
        }
        return null;
      }
      minKiB = Number(minRaw);
    }

    const defaultMaxFiles = this.isExactMode()
      ? DUPLICATES_DEFAULT_MAX_FILES
      : DUPLICATES_MODE_MAX_FILES;
    let maxFiles = defaultMaxFiles;
    if (!this.unlimitedFiles()) {
      const maxRaw = this.maxFilesText().trim();
      if (maxRaw.length > 0) {
        if (!/^\d+$/.test(maxRaw) || Number(maxRaw) <= 0) {
          if (requireFolders) {
            this.formError.set(this.i18n.t('duplicates.error.maxFiles'));
          }
          return null;
        }
        maxFiles = Number(maxRaw);
      }
    } else {
      // The backend reads a negative cap as "no cap".
      maxFiles = -1;
    }

    const request: DuplicateScanRequest = {
      directories: [...this.folders()],
      recursive: this.recursive(),
      minSizeBytes: diskUsage ? 0 : minKiB * 1024,
      extensions: diskUsage ? [] : this.parseExtensions(this.extensionsText()),
      maxFiles,
    };

    if (this.mode() !== 'exact') {
      request.mode = this.mode();
    }
    if (this.isSimilarMode()) {
      request.maxDistance = this.maxDistance();
    }
    if (this.isBigFilesMode()) {
      const limitRaw = this.bigFilesLimitText().trim();
      if (limitRaw.length > 0) {
        if (!/^\d+$/.test(limitRaw) || Number(limitRaw) <= 0) {
          if (requireFolders) {
            this.formError.set(this.i18n.t('duplicates.error.bigFilesLimit'));
          }
          return null;
        }
        request.bigFilesLimit = Number(limitRaw);
      }
    }

    return request;
  }

  private parseExtensions(value: string): string[] {
    const parsed = value
      .split(/[\s,]+/)
      .map((part) => part.trim().toLowerCase().replace(/^\.+/, ''))
      .filter((part) => part.length > 0);

    return Array.from(new Set(parsed));
  }

  private async loadHistory(selectLatest: boolean): Promise<void> {
    this.historyLoading.set(true);
    const response = await this.wailsService.listDuplicateScans();
    this.historyLoading.set(false);

    if (!response.success) {
      this.historyError.set(
        this.friendlyMessage(
          response.message,
          this.i18n.t('duplicates.error.history'),
        ),
      );
      return;
    }

    this.historyError.set('');
    this.scans.set(response.scans ?? []);

    if (!selectLatest) {
      return;
    }

    const latest = this.latestScan();
    if (!latest) {
      return;
    }

    this.applyState(latest, false);
    if (!isTerminalJobStatus(latest.status)) {
      void this.reloadScan(latest.scanId);
    }
  }

  private latestScan(): DuplicateScanState | null {
    return [...this.scans()].sort(
      (left, right) =>
        right.startedAt - left.startedAt ||
        right.scanId.localeCompare(left.scanId),
    )[0] ?? null;
  }

  private async reloadScan(scanId: string): Promise<void> {
    const response = await this.wailsService.getDuplicateScan(scanId);
    if (response.success && response.scan) {
      this.applyState(response.scan, false);
    }
  }

  private applyProgressEvent(event: DuplicateScanProgressEvent): void {
    if (!event || typeof event.scanId !== 'string') {
      return;
    }

    const activeId = this.activeScanId();
    if (!activeId || event.scanId !== activeId) {
      return;
    }

    this.liveProgress.set(event.progress);
    this.activeScan.update((scan) =>
      scan ? { ...scan, status: event.status, progress: event.progress } : scan,
    );
  }

  private applyStateEvent(state: DuplicateScanState): void {
    if (!state || typeof state.scanId !== 'string' || !state.scanId) {
      return;
    }

    const activeId = this.activeScanId();
    if (!activeId) {
      if (!isTerminalJobStatus(state.status)) {
        this.pendingState = state;
      }
      return;
    }
    if (state.scanId !== activeId) {
      return;
    }

    this.applyState(state, true);
  }

  private applyState(state: DuplicateScanState, notifyHistory: boolean): void {
    if (!state?.scanId) {
      return;
    }

    if (this.activeScanId() !== state.scanId) {
      this.resetCleanupUi();
    }
    this.activeScanId.set(state.scanId);
    this.activeScan.set(state);
    this.liveProgress.set(state.progress);
    this.pendingState = null;
    this.cancelling.set(false);

    const mode = normalizeMode(state.mode);
    if (mode && !this.scanning()) {
      this.mode.set(mode);
    }

    if (isTerminalJobStatus(state.status)) {
      this.loadThumbnails(state);
    }

    if (notifyHistory && isTerminalJobStatus(state.status)) {
      void this.loadHistory(false);
    }
  }

  private loadThumbnails(state: DuplicateScanState): void {
    const mode = normalizeMode(state.mode);
    if (mode !== 'similarImages' && mode !== 'similarVideos') {
      return;
    }

    const representatives = (state.similarGroups ?? [])
      .map((group) => group.representative)
      .filter((path) => path.length > 0);

    for (const path of representatives) {
      if (this.thumbnails().has(path)) {
        continue;
      }
      void this.wailsService.getThumbnail(path, 96).then((url) => {
        this.thumbnails.update((current) => {
          const next = new Map(current);
          next.set(path, url);
          return next;
        });
      });
    }
  }

  private friendlyMessage(message: string, fallback: string): string {
    const trimmed = message?.trim() ?? '';
    const technical = /wails\/runtime|Cannot POST|<!DOCTYPE/i.test(trimmed);

    return trimmed.length > 0 &&
      trimmed.length <= 200 &&
      !technical &&
      !/[<>]/.test(trimmed)
      ? trimmed
      : fallback;
  }
}

function normalizeMode(mode: string | undefined): DuplicateScanMode | null {
  switch (mode) {
    case 'exact':
    case 'similarImages':
    case 'similarVideos':
    case 'bigFiles':
    case 'brokenFiles':
    case 'emptyFiles':
    case 'emptyFolders':
    case 'temporaryFiles':
    case 'invalidSymlinks':
    case 'badExtensions':
    case 'diskUsage':
      return mode;
    default:
      return null;
  }
}

function filterScanState(
  scan: DuplicateScanState,
  trashedSet: ReadonlySet<string>,
): DuplicateScanState {
  const groups = (scan.groups ?? [])
    .map((group) => {
      const paths = (group.paths ?? []).filter((path) => !trashedSet.has(path));
      const count = paths.length;
      return {
        ...group,
        paths,
        count,
        wastedBytes: group.sizeBytes * Math.max(0, count - 1),
      };
    })
    .filter((group) => group.count >= 2);

  const similarGroups = (scan.similarGroups ?? [])
    .map((group) => {
      const members = (group.members ?? []).filter(
        (member) => !trashedSet.has(member.path),
      );
      const representativeStillPresent = members.some(
        (member) => member.path === group.representative,
      );
      const representative = representativeStillPresent
        ? group.representative
        : (members[0]?.path ?? group.representative);
      const representativeSizeBytes = representativeStillPresent
        ? group.representativeSizeBytes
        : (members[0]?.sizeBytes ?? group.representativeSizeBytes);
      const totalBytes = members.reduce(
        (total, member) => total + (member.sizeBytes ?? 0),
        0,
      );
      const maxDistance = members.reduce(
        (worst, member) => Math.max(worst, member.distance ?? 0),
        0,
      );
      return {
        ...group,
        members,
        representative,
        representativeSizeBytes,
        count: members.length,
        wastedBytes: Math.max(0, totalBytes - representativeSizeBytes),
        maxDistance,
      };
    })
    .filter((group) => group.count >= 2);

  const bigFiles = (scan.bigFiles ?? []).filter(
    (file) => !trashedSet.has(file.path),
  );
  const brokenFiles = (scan.brokenFiles ?? []).filter(
    (file) => !trashedSet.has(file.path),
  );
  const emptyFiles = (scan.emptyFiles ?? []).filter(
    (file) => !trashedSet.has(file.path),
  );
  const emptyFolders = (scan.emptyFolders ?? []).filter(
    (folder) => !trashedSet.has(folder.path),
  );
  const temporaryFiles = (scan.temporaryFiles ?? []).filter(
    (file) => !trashedSet.has(file.path),
  );
  const invalidSymlinks = (scan.invalidSymlinks ?? []).filter(
    (link) => !trashedSet.has(link.path),
  );
  const badExtensions = (scan.badExtensions ?? []).filter(
    (file) => !trashedSet.has(file.path),
  );

  const mode = normalizeMode(scan.mode) ?? 'exact';
  const wastedBytes =
    groups.reduce((total, group) => total + group.wastedBytes, 0) +
    similarGroups.reduce((total, group) => total + group.wastedBytes, 0);
  const matched =
    emptyFiles.length +
    emptyFolders.length +
    temporaryFiles.length +
    invalidSymlinks.length +
    badExtensions.length;

  return {
    ...scan,
    groups,
    similarGroups,
    bigFiles,
    brokenFiles,
    emptyFiles,
    emptyFolders,
    temporaryFiles,
    invalidSymlinks,
    badExtensions,
    totals: {
      ...scan.totals,
      groups:
        mode === 'similarImages' || mode === 'similarVideos'
          ? similarGroups.length
          : groups.length,
      wastedBytes,
      matched:
        mode === 'emptyFiles' ||
        mode === 'emptyFolders' ||
        mode === 'temporaryFiles' ||
        mode === 'invalidSymlinks' ||
        mode === 'badExtensions'
          ? matched
          : scan.totals.matched,
    },
  };
}
