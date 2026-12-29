import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import {
  LucideColumns3 as Columns3,
  LucideDynamicIcon,
  LucideFolderOpen as FolderOpen,
  LucideShieldCheck as ShieldCheck,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue, FileQueueReorder } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';
import { ActivityService } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { PreferencesService } from '../../services/preferences.service';
import { FileInfo, JobRequest, Wails } from '../../services/wails';
import {
  fileExtension,
  fileName,
  formatBytes,
  formatCount,
} from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';

const PDF_COMPARE_TOOL_ID = 'tool.pdf.compare';
const PDF_COMPARE_ROUTE = '/pdf-compare';
const PLAN_DEBOUNCE_MS = 200;
const DEFAULT_DPI = 120;
const DEFAULT_THRESHOLD = 24;
const MIN_DPI = 72;
const MAX_DPI = 200;
const MIN_THRESHOLD = 0;
const MAX_THRESHOLD = 255;

export type CompareMode = 'text' | 'visual' | 'both';

export type CompareOptionsState = {
  mode: CompareMode;
  visualDpi: number;
  threshold: number;
  ignoreWhitespace: boolean;
};

export interface CompareBounds {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface CompareVisualMetrics {
  mae: number;
  rmse: number;
  psnr: number | null;
  ssim: number;
  diffPixels: number;
  diffRatio: number;
  diffBounds?: CompareBounds;
}

export interface CompareVisualDiff {
  compared: boolean;
  sizeMismatch: boolean;
  baseWidth: number;
  baseHeight: number;
  revisedWidth: number;
  revisedHeight: number;
  width: number;
  height: number;
  dpi: number;
  metrics: CompareVisualMetrics | null;
  diffImage: string;
}

export type CompareHunkKind = 'added' | 'removed' | 'changed';

export interface CompareTextHunk {
  kind: CompareHunkKind;
  baseStart?: number;
  baseEnd?: number;
  revisedStart?: number;
  revisedEnd?: number;
  baseLines: string[];
  revisedLines: string[];
}

export interface CompareTextDiff {
  changed: boolean;
  baseLines: number;
  revisedLines: number;
  addedLines: number;
  removedLines: number;
  changedLines: number;
  hunks: CompareTextHunk[];
  truncated: boolean;
}

export interface ComparePageReport {
  page: number;
  status: 'compared' | 'added' | 'removed';
  added: boolean;
  removed: boolean;
  text: CompareTextDiff | null;
  visual: CompareVisualDiff | null;
  warnings: string[];
}

export interface CompareSummary {
  pagesCompared: number;
  pagesAdded: number;
  pagesRemoved: number;
  textChangedPages: number;
  textAddedLines: number;
  textRemovedLines: number;
  textChangedLines: number;
  textHunks: number;
  visualComparedPages: number;
  visualChangedPages: number;
  sizeMismatchPages: number;
  diffImages: number;
  identical: boolean;
}

export interface CompareInputInfo {
  name: string;
  pageCount: number;
}

export interface CompareResult {
  inputPath: string;
  outputPath: string;
  reportPath: string;
  mode: CompareMode;
  visualDpi: number;
  threshold: number;
  ignoreWhitespace: boolean;
  base: CompareInputInfo;
  revised: CompareInputInfo;
  summary: CompareSummary;
  pages: ComparePageReport[];
  warnings: string[];
  diffImages: number;
}

type DetailsRecord = Record<string, unknown>;
type PageKind = 'identical' | 'changed' | 'added' | 'removed';

function defaultCompareOptions(): CompareOptionsState {
  return {
    mode: 'both',
    visualDpi: DEFAULT_DPI,
    threshold: DEFAULT_THRESHOLD,
    ignoreWhitespace: false,
  };
}

function isCompareMode(value: unknown): value is CompareMode {
  return value === 'text' || value === 'visual' || value === 'both';
}

function isWholeInRange(value: unknown, min: number, max: number): value is number {
  return (
    typeof value === 'number' &&
    Number.isInteger(value) &&
    value >= min &&
    value <= max
  );
}

function normalizeCompareOptions(
  stored: Record<string, unknown>,
): Partial<CompareOptionsState> {
  const result: Partial<CompareOptionsState> = {};
  if (isCompareMode(stored['mode'])) {
    result.mode = stored['mode'];
  }
  if (isWholeInRange(stored['visualDpi'], MIN_DPI, MAX_DPI)) {
    result.visualDpi = stored['visualDpi'];
  }
  if (isWholeInRange(stored['threshold'], MIN_THRESHOLD, MAX_THRESHOLD)) {
    result.threshold = stored['threshold'];
  }
  if (typeof stored['ignoreWhitespace'] === 'boolean') {
    result.ignoreWhitespace = stored['ignoreWhitespace'];
  }
  return result;
}

function parseWholeNumber(raw: string): number | null {
  const trimmed = raw.trim();
  if (!/^\d+$/.test(trimmed)) {
    return null;
  }
  const value = Number(trimmed);
  return Number.isFinite(value) ? value : null;
}

function isRecord(raw: unknown): raw is DetailsRecord {
  return !!raw && typeof raw === 'object' && !Array.isArray(raw);
}

function detailString(raw: unknown): string {
  return typeof raw === 'string' ? raw : '';
}

function detailNumber(raw: unknown, fallback = 0): number {
  return typeof raw === 'number' && Number.isFinite(raw) ? raw : fallback;
}

function detailCount(raw: unknown): number {
  return Math.max(0, Math.trunc(detailNumber(raw, 0)));
}

function detailBool(raw: unknown): boolean {
  return raw === true;
}

function detailStringList(raw: unknown): string[] {
  if (!Array.isArray(raw)) {
    return [];
  }
  return raw.filter(
    (entry): entry is string =>
      typeof entry === 'string' && entry.trim().length > 0,
  );
}

function toBounds(raw: unknown): CompareBounds | undefined {
  if (!isRecord(raw)) {
    return undefined;
  }
  return {
    x: detailNumber(raw['x']),
    y: detailNumber(raw['y']),
    width: detailNumber(raw['width']),
    height: detailNumber(raw['height']),
  };
}

function toMetrics(raw: unknown): CompareVisualMetrics | null {
  if (!isRecord(raw)) {
    return null;
  }
  const psnrRaw = raw['psnr'];
  const psnr =
    typeof psnrRaw === 'number' && Number.isFinite(psnrRaw) ? psnrRaw : null;
  return {
    mae: detailNumber(raw['mae']),
    rmse: detailNumber(raw['rmse']),
    psnr,
    ssim: detailNumber(raw['ssim']),
    diffPixels: detailCount(raw['diffPixels']),
    diffRatio: detailNumber(raw['diffRatio']),
    diffBounds: toBounds(raw['diffBounds']),
  };
}

function toVisualDiff(raw: unknown): CompareVisualDiff | null {
  if (!isRecord(raw)) {
    return null;
  }
  return {
    compared: detailBool(raw['compared']),
    sizeMismatch: detailBool(raw['sizeMismatch']),
    baseWidth: detailCount(raw['baseWidth']),
    baseHeight: detailCount(raw['baseHeight']),
    revisedWidth: detailCount(raw['revisedWidth']),
    revisedHeight: detailCount(raw['revisedHeight']),
    width: detailCount(raw['width']),
    height: detailCount(raw['height']),
    dpi: detailCount(raw['dpi']),
    metrics: toMetrics(raw['metrics']),
    diffImage: detailString(raw['diffImage']),
  };
}

function toHunkKind(raw: unknown): CompareHunkKind {
  return raw === 'added' || raw === 'removed' ? raw : 'changed';
}

function optionalNumber(raw: unknown): number | undefined {
  return typeof raw === 'number' && Number.isFinite(raw)
    ? Math.trunc(raw)
    : undefined;
}

function toHunks(raw: unknown): CompareTextHunk[] {
  if (!Array.isArray(raw)) {
    return [];
  }
  return raw
    .filter((entry): entry is DetailsRecord => isRecord(entry))
    .map((entry) => ({
      kind: toHunkKind(entry['kind']),
      baseStart: optionalNumber(entry['baseStart']),
      baseEnd: optionalNumber(entry['baseEnd']),
      revisedStart: optionalNumber(entry['revisedStart']),
      revisedEnd: optionalNumber(entry['revisedEnd']),
      baseLines: detailStringList(entry['baseLines']),
      revisedLines: detailStringList(entry['revisedLines']),
    }));
}

function toTextDiff(raw: unknown): CompareTextDiff | null {
  if (!isRecord(raw)) {
    return null;
  }
  return {
    changed: detailBool(raw['changed']),
    baseLines: detailCount(raw['baseLines']),
    revisedLines: detailCount(raw['revisedLines']),
    addedLines: detailCount(raw['addedLines']),
    removedLines: detailCount(raw['removedLines']),
    changedLines: detailCount(raw['changedLines']),
    hunks: toHunks(raw['hunks']),
    truncated: detailBool(raw['truncated']),
  };
}

function toPageReport(raw: unknown): ComparePageReport | null {
  if (!isRecord(raw)) {
    return null;
  }
  const page = detailCount(raw['page']);
  if (page < 1) {
    return null;
  }
  const statusRaw = raw['status'];
  const status =
    statusRaw === 'added' || statusRaw === 'removed' ? statusRaw : 'compared';
  return {
    page,
    status,
    added: detailBool(raw['added']) || status === 'added',
    removed: detailBool(raw['removed']) || status === 'removed',
    text: toTextDiff(raw['text']),
    visual: toVisualDiff(raw['visual']),
    warnings: detailStringList(raw['warnings']),
  };
}

function toSummary(raw: unknown): CompareSummary {
  const summary = isRecord(raw) ? raw : {};
  return {
    pagesCompared: detailCount(summary['pagesCompared']),
    pagesAdded: detailCount(summary['pagesAdded']),
    pagesRemoved: detailCount(summary['pagesRemoved']),
    textChangedPages: detailCount(summary['textChangedPages']),
    textAddedLines: detailCount(summary['textAddedLines']),
    textRemovedLines: detailCount(summary['textRemovedLines']),
    textChangedLines: detailCount(summary['textChangedLines']),
    textHunks: detailCount(summary['textHunks']),
    visualComparedPages: detailCount(summary['visualComparedPages']),
    visualChangedPages: detailCount(summary['visualChangedPages']),
    sizeMismatchPages: detailCount(summary['sizeMismatchPages']),
    diffImages: detailCount(summary['diffImages']),
    identical: detailBool(summary['identical']),
  };
}

function toInputInfo(raw: unknown): CompareInputInfo {
  const info = isRecord(raw) ? raw : {};
  return {
    name: detailString(info['name']),
    pageCount: detailCount(info['pageCount']),
  };
}

/**
 * PDF comparison page. The user queues exactly two PDFs (original first,
 * revised second), picks text/visual/both plus the visual thresholds, runs the
 * shared plan/run controller and reads the per-page report from the job item
 * details without re-parsing any PDF.
 */
@Component({
  selector: 'app-pdf-compare',
  standalone: true,
  imports: [
    LucideDynamicIcon,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    OutputPlanCard,
    ResultCard,
    JobCard,
  ],
  templateUrl: './pdf-compare.html',
  styleUrls: ['./pdf-compare.css', '../pdf-page-ops/pdf-page-ops.css'],
})
export class PdfCompare implements OnInit, OnDestroy {
  private readonly preferences = inject(PreferencesService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly settings = createToolOptions<CompareOptionsState>(
    this.preferences,
    {
      toolId: PDF_COMPARE_TOOL_ID,
      schemaVersion: 1,
      defaults: defaultCompareOptions,
      normalize: normalizeCompareOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: PDF_COMPARE_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: inject(LastRequestService),
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) => fileExtension(path).toLowerCase() === 'pdf',
    canPlan: () =>
      this.selectedPaths().length === 2 && !this.optionsBlocked(),
    canRun: () => this.canRun(),
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    messages: {
      start: 'pdfCompare.error.start',
      planFailed: 'pdfCompare.error.plan',
      waiting: 'pdfCompare.status.waiting',
      inspectFailed: 'pdfCompare.error.inspect',
      statusMissing: 'pdfCompare.error.status',
      cancelFailed: 'pdfCompare.error.cancel',
      openFileFailed: 'pdfCompare.error.openFile',
      revealFailed: 'pdfCompare.error.openFolder',
    },
    notice: {
      rejectedOne: 'pdfCompare.notice.rejectedOne',
      rejectedMany: 'pdfCompare.notice.rejectedMany',
      duplicateOne: 'pdfCompare.notice.duplicateOne',
      duplicateMany: 'pdfCompare.notice.duplicateMany',
      rejectedManyFormat: 'names',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptionsState());
    },
    onRunAgainAdopted: (request) => {
      this.applyOptionsFromOptions(request.options);
    },
  });

  readonly compareIcon = Columns3;
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly acceptAttribute = '.pdf,application/pdf';
  readonly modes: readonly CompareMode[] = ['text', 'visual', 'both'];

  readonly selectedPaths = this.job.selectedPaths;
  readonly fileItems = this.job.fileItems;
  readonly outputDir = this.job.outputDir;
  readonly plan = this.job.plan;
  readonly planError = this.job.planError;
  readonly planLoading = this.job.planLoading;
  readonly jobResult = this.job.jobResult;
  readonly jobError = this.job.jobError;
  readonly outputInfos = this.job.outputInfos;
  readonly isSubmitting = this.job.isSubmitting;
  readonly isPolling = this.job.isPolling;
  readonly activeJobId = this.job.activeJobId;
  readonly notice = this.job.notice;
  readonly actionMessage = this.job.actionMessage;
  readonly terminalJob = this.job.terminalJob;
  readonly showProgress = this.job.showProgress;
  readonly jobErrorCopy = this.job.jobErrorCopy;
  readonly verification = this.job.verification;
  readonly verificationLoading = this.job.verificationLoading;
  readonly verificationUnavailable = this.job.verificationUnavailable;

  readonly mode = signal<CompareMode>('both');
  readonly visualDpiText = signal(String(DEFAULT_DPI));
  readonly thresholdText = signal(String(DEFAULT_THRESHOLD));
  readonly ignoreWhitespace = signal(false);
  readonly results = signal<CompareResult[]>([]);

  readonly visualDpi = computed(() => parseWholeNumber(this.visualDpiText()));
  readonly threshold = computed(() => parseWholeNumber(this.thresholdText()));

  readonly visualDpiValid = computed(() => {
    const value = this.visualDpi();
    return value !== null && value >= MIN_DPI && value <= MAX_DPI;
  });

  readonly thresholdValid = computed(() => {
    const value = this.threshold();
    return value !== null && value >= MIN_THRESHOLD && value <= MAX_THRESHOLD;
  });

  readonly optionsBlocked = computed(
    () => !this.visualDpiValid() || !this.thresholdValid(),
  );

  readonly canRun = computed(
    () =>
      this.selectedPaths().length === 2 &&
      !this.optionsBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('pdfCompare.action.busy');
    }
    return this.i18n.t('pdfCompare.action.compare');
  });

  readonly actionHelper = computed(() => {
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('pdfCompare.helper.addTwo');
    }
    if (count === 1) {
      return this.i18n.t('pdfCompare.helper.addOneMore');
    }
    if (count > 2) {
      return this.i18n.t('pdfCompare.helper.tooMany');
    }
    if (!this.visualDpiValid()) {
      return this.i18n.t('pdfCompare.error.dpi');
    }
    if (!this.thresholdValid()) {
      return this.i18n.t('pdfCompare.error.threshold');
    }
    return '';
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('pdfCompare.destination.default'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  private lastAdoptedJob = '';

  constructor() {
    effect(() => {
      const job = this.terminalJob();
      if (!job) {
        this.lastAdoptedJob = '';
        this.results.set([]);
        return;
      }
      if (job.jobId === this.lastAdoptedJob) {
        return;
      }
      this.lastAdoptedJob = job.jobId;
      this.results.set(this.adoptResults(job));
    });
  }

  ngOnInit(): void {
    this.applyOptions(this.settings.restore());
    this.job.takePendingDrop(PDF_COMPARE_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  modeLabel(mode: CompareMode): string {
    return this.i18n.t(`pdfCompare.mode.${mode}`);
  }

  modeHelp(mode: CompareMode): string {
    return this.i18n.t(`pdfCompare.mode.help.${mode}`);
  }

  outputBadge(): string {
    return this.i18n.t(`pdfCompare.badge.mode.${this.mode()}`);
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.pdfOne'),
      this.i18n.t('common.pdfMany'),
    );
  }

  fileLabel(path: string): string {
    return fileName(path);
  }

  roleLabel(index: number): string {
    return this.i18n.t(
      index === 0 ? 'pdfCompare.role.original' : 'pdfCompare.role.revised',
    );
  }

  onPathsSelected(paths: string[]): void {
    this.job.onPathsSelected(paths);
  }

  async chooseFiles(): Promise<void> {
    const paths = await this.wailsService.openMultipleFilesDialog();
    if (paths.length > 0) {
      this.job.onPathsSelected(paths);
    }
  }

  clear(): void {
    this.job.clear();
  }

  removeFile(path: string): void {
    this.job.removeFile(path);
  }

  moveUp(path: string): void {
    this.job.movePath(path, -1);
  }

  moveDown(path: string): void {
    this.job.movePath(path, 1);
  }

  onReorder(event: FileQueueReorder): void {
    this.job.reorderPath(event.path, event.to);
  }

  selectMode(mode: CompareMode): void {
    if (this.mode() === mode) {
      return;
    }
    this.mode.set(mode);
    this.onOptionsChanged();
  }

  onVisualDpiInput(event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.visualDpiText.set(value);
    this.onOptionsChanged();
  }

  onThresholdInput(event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.thresholdText.set(value);
    this.onOptionsChanged();
  }

  onIgnoreWhitespaceChange(event: Event): void {
    this.ignoreWhitespace.set(
      !!(event.target as HTMLInputElement | null)?.checked,
    );
    this.onOptionsChanged();
  }

  async chooseOutputFolder(): Promise<void> {
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }
    this.outputDir.set(directory);
    this.actionMessage.set('');
    await this.job.refreshPlan();
  }

  useOriginalFolder(): void {
    if (this.outputDir() === '') {
      return;
    }
    this.outputDir.set('');
    void this.job.refreshPlan();
  }

  async run(): Promise<void> {
    await this.job.run();
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.job.adoptRunAgain(event);
  }

  async cancel(): Promise<void> {
    await this.job.cancel();
  }

  async onOpen(path: string): Promise<void> {
    await this.job.openPath(path);
  }

  async onReveal(path: string): Promise<void> {
    await this.job.revealPath(path);
  }

  async retry(): Promise<void> {
    if (!this.canRun()) {
      return;
    }
    this.job.clearRunOutcome();
    const planned = await this.job.refreshPlan();
    if (!planned) {
      return;
    }
    await this.job.run();
  }

  reset(): void {
    this.job.reset();
    this.applyOptions(this.settings.restore());
  }

  resultTitle(result: CompareResult): string {
    const base =
      result.base.name || this.i18n.t('pdfCompare.results.originalFallback');
    const revised =
      result.revised.name || this.i18n.t('pdfCompare.results.revisedFallback');
    return `${base} → ${revised}`;
  }

  resultMeta(result: CompareResult): string {
    return this.i18n.t('pdfCompare.results.meta', {
      mode: this.modeLabel(result.mode),
      dpi: result.visualDpi,
      pages: result.base.pageCount + ' / ' + result.revised.pageCount,
    });
  }

  verdictLabel(result: CompareResult): string {
    return this.i18n.t(
      result.summary.identical
        ? 'pdfCompare.results.verdict.identical'
        : 'pdfCompare.results.verdict.different',
    );
  }

  pageKind(page: ComparePageReport): PageKind {
    if (page.added || page.status === 'added') {
      return 'added';
    }
    if (page.removed || page.status === 'removed') {
      return 'removed';
    }
    if (this.pageChanged(page)) {
      return 'changed';
    }
    return 'identical';
  }

  pageChanged(page: ComparePageReport): boolean {
    return (
      page.text?.changed === true ||
      (page.visual?.metrics?.diffPixels ?? 0) > 0 ||
      page.visual?.sizeMismatch === true
    );
  }

  pageStatusLabel(page: ComparePageReport): string {
    return this.i18n.t(`pdfCompare.page.status.${this.pageKind(page)}`);
  }

  pageNote(page: ComparePageReport): string {
    const kind = this.pageKind(page);
    if (kind === 'added') {
      return this.i18n.t('pdfCompare.page.addedNote');
    }
    if (kind === 'removed') {
      return this.i18n.t('pdfCompare.page.removedNote');
    }
    if (kind === 'identical') {
      return this.i18n.t('pdfCompare.page.unchangedNote');
    }
    return '';
  }

  hunkKindLabel(kind: CompareHunkKind): string {
    return this.i18n.t(`pdfCompare.hunk.kind.${kind}`);
  }

  hunkRange(hunk: CompareTextHunk): string {
    if (hunk.kind === 'added') {
      return this.i18n.t('pdfCompare.hunk.range.revised', {
        range: this.lineRange(hunk.revisedStart, hunk.revisedEnd),
      });
    }
    if (hunk.kind === 'removed') {
      return this.i18n.t('pdfCompare.hunk.range.original', {
        range: this.lineRange(hunk.baseStart, hunk.baseEnd),
      });
    }
    return this.i18n.t('pdfCompare.hunk.range.both', {
      original: this.lineRange(hunk.baseStart, hunk.baseEnd),
      revised: this.lineRange(hunk.revisedStart, hunk.revisedEnd),
    });
  }

  lineNumber(start: number | undefined, index: number): number {
    return (start ?? 1) + index;
  }

  formatMetric(value: number, digits = 3): string {
    return Number.isFinite(value) ? value.toFixed(digits) : '—';
  }

  formatPsnr(value: number | null): string {
    if (value === null) {
      return this.i18n.t('pdfCompare.metrics.infinite');
    }
    return `${value.toFixed(2)} dB`;
  }

  formatPercent(value: number): string {
    return Number.isFinite(value) ? `${(value * 100).toFixed(2)}%` : '—';
  }

  protected currentOptionsState(): CompareOptionsState {
    return {
      mode: this.mode(),
      visualDpi: this.visualDpi() ?? DEFAULT_DPI,
      threshold: this.threshold() ?? DEFAULT_THRESHOLD,
      ignoreWhitespace: this.ignoreWhitespace(),
    };
  }

  private onOptionsChanged(): void {
    this.actionMessage.set('');
    if (this.optionsBlocked()) {
      this.job.clearPlan();
      return;
    }
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  private buildOptions(): Record<string, unknown> {
    return { ...this.currentOptionsState() };
  }

  private buildRequest(): JobRequest {
    return {
      toolId: PDF_COMPARE_TOOL_ID,
      mode: 'single',
      inputPaths: [...this.selectedPaths()],
      outputDir: this.outputDir(),
      options: this.buildOptions(),
    };
  }

  private applyOptions(options: Record<string, unknown>): void {
    const normalized = normalizeCompareOptions(options);
    this.mode.set(normalized.mode ?? 'both');
    this.visualDpiText.set(String(normalized.visualDpi ?? DEFAULT_DPI));
    this.thresholdText.set(String(normalized.threshold ?? DEFAULT_THRESHOLD));
    this.ignoreWhitespace.set(normalized.ignoreWhitespace ?? false);
  }

  private applyOptionsFromOptions(options: Record<string, unknown>): void {
    if (!options || typeof options !== 'object') {
      return;
    }
    this.applyOptions(options);
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }
    if (typeof info.pageCount === 'number' && info.pageCount > 0) {
      parts.push(
        formatCount(
          info.pageCount,
          this.i18n.t('common.pageOne'),
          this.i18n.t('common.pageMany'),
        ),
      );
    }
    return parts.join(' · ');
  }

  private adoptResults(job: {
    items?: Array<{
      success?: boolean;
      inputPath?: string;
      details?: DetailsRecord | null;
    }> | null;
  }): CompareResult[] {
    const adopted: CompareResult[] = [];
    for (const item of job.items ?? []) {
      if (
        !item.success ||
        !isRecord(item.details) ||
        !Array.isArray(item.details['pages'])
      ) {
        continue;
      }
      const details = item.details;
      const modeRaw = details['mode'];
      const mode: CompareMode = isCompareMode(modeRaw) ? modeRaw : 'both';
      const pages = Array.isArray(details['pages'])
        ? details['pages']
            .map((entry) => toPageReport(entry))
            .filter((entry): entry is ComparePageReport => entry !== null)
        : [];
      adopted.push({
        inputPath: item.inputPath ?? '',
        outputPath: detailString(details['outputPath']),
        reportPath: detailString(details['reportPath']),
        mode,
        visualDpi: detailCount(details['visualDpi']),
        threshold: detailCount(details['threshold']),
        ignoreWhitespace: detailBool(details['ignoreWhitespace']),
        base: toInputInfo(details['base']),
        revised: toInputInfo(details['revised']),
        summary: toSummary(details['summary']),
        pages,
        warnings: detailStringList(details['warnings']),
        diffImages: detailCount(details['diffImages']),
      });
    }
    return adopted;
  }

  private lineRange(start?: number, end?: number): string {
    if (start === undefined) {
      return '?';
    }
    if (end === undefined || end === start) {
      return String(start);
    }
    return `${start}–${end}`;
  }
}
