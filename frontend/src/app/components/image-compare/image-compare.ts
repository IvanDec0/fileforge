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
import { fileExtension, fileName, formatBytes } from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';

const IMAGE_COMPARE_TOOL_ID = 'tool.image.compare';
const IMAGE_COMPARE_ROUTE = '/image-compare';
const OPTIONS_SCHEMA_VERSION = 1;
const PLAN_DEBOUNCE_MS = 200;
const DEFAULT_THRESHOLD = 24;
const MIN_THRESHOLD = 0;
const MAX_THRESHOLD = 255;
const SUPPORTED_IMAGE_EXTENSIONS = new Set([
  'jpg',
  'jpeg',
  'png',
  'gif',
  'webp',
  'bmp',
  'tif',
  'tiff',
]);

export type ImageCompareOptionsState = {
  threshold: number;
};

export interface ImageCompareInputInfo {
  name: string;
  width: number;
  height: number;
}

export interface ImageCompareBounds {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface ImageCompareMetrics {
  mae: number;
  rmse: number;
  psnr: number | null;
  ssim: number;
  diffPixels: number;
  diffRatio: number;
  diffBounds: ImageCompareBounds | null;
}

export interface ImageCompareResult {
  inputPath: string;
  outputPath: string;
  reportPath: string;
  threshold: number;
  sizeMismatch: boolean;
  base: ImageCompareInputInfo;
  revised: ImageCompareInputInfo;
  metrics: ImageCompareMetrics | null;
  diffImage: string;
  warnings: string[];
}

type DetailsRecord = Record<string, unknown>;
type VerdictKind = 'identical' | 'different' | 'mismatch';

function defaultCompareOptions(): ImageCompareOptionsState {
  return { threshold: DEFAULT_THRESHOLD };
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
): Partial<ImageCompareOptionsState> {
  if (isWholeInRange(stored['threshold'], MIN_THRESHOLD, MAX_THRESHOLD)) {
    return { threshold: stored['threshold'] };
  }
  return {};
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

function toInputInfo(raw: unknown): ImageCompareInputInfo {
  const info = isRecord(raw) ? raw : {};
  return {
    name: detailString(info['name']),
    width: detailCount(info['width']),
    height: detailCount(info['height']),
  };
}

function toBounds(raw: unknown): ImageCompareBounds | null {
  if (!isRecord(raw)) {
    return null;
  }
  return {
    x: detailNumber(raw['x']),
    y: detailNumber(raw['y']),
    width: detailCount(raw['width']),
    height: detailCount(raw['height']),
  };
}

function toMetrics(raw: unknown): ImageCompareMetrics | null {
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

/**
 * Image comparison page. The user queues exactly two images (base first,
 * revised second), sets the pixel threshold, runs the shared plan/run
 * controller and reads the metrics from the job item details without decoding
 * the images again.
 */
@Component({
  selector: 'app-image-compare',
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
  templateUrl: './image-compare.html',
  styleUrls: [
    './image-compare.css',
    '../pdf-compare/pdf-compare.css',
    '../pdf-page-ops/pdf-page-ops.css',
  ],
})
export class ImageCompare implements OnInit, OnDestroy {
  private readonly preferences = inject(PreferencesService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly settings = createToolOptions<ImageCompareOptionsState>(
    this.preferences,
    {
      toolId: IMAGE_COMPARE_TOOL_ID,
      schemaVersion: OPTIONS_SCHEMA_VERSION,
      defaults: defaultCompareOptions,
      normalize: normalizeCompareOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: IMAGE_COMPARE_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: inject(LastRequestService),
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) =>
      SUPPORTED_IMAGE_EXTENSIONS.has(fileExtension(path).toLowerCase()),
    canPlan: () =>
      this.selectedPaths().length === 2 && !this.optionsBlocked(),
    canRun: () => this.canRun(),
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    messages: {
      start: 'imageCompare.error.start',
      planFailed: 'imageCompare.error.plan',
      waiting: 'imageCompare.status.waiting',
      inspectFailed: 'imageCompare.error.inspect',
      statusMissing: 'imageCompare.error.status',
      cancelFailed: 'imageCompare.error.cancel',
      openFileFailed: 'imageCompare.error.openFile',
      revealFailed: 'imageCompare.error.openFolder',
    },
    notice: {
      rejectedOne: 'imageCompare.notice.rejectedOne',
      rejectedMany: 'imageCompare.notice.rejectedMany',
      duplicateOne: 'imageCompare.notice.duplicateOne',
      duplicateMany: 'imageCompare.notice.duplicateMany',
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

  readonly acceptAttribute =
    '.jpg,.jpeg,.png,.gif,.webp,.bmp,.tif,.tiff,image/*';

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

  readonly thresholdText = signal(String(DEFAULT_THRESHOLD));
  readonly results = signal<ImageCompareResult[]>([]);

  readonly threshold = computed(() => parseWholeNumber(this.thresholdText()));
  readonly thresholdValid = computed(() => {
    const value = this.threshold();
    return value !== null && value >= MIN_THRESHOLD && value <= MAX_THRESHOLD;
  });
  readonly optionsBlocked = computed(() => !this.thresholdValid());

  readonly canRun = computed(
    () =>
      this.selectedPaths().length === 2 &&
      !this.optionsBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('imageCompare.action.busy');
    }
    return this.i18n.t('imageCompare.action.compare');
  });

  readonly actionHelper = computed(() => {
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('imageCompare.helper.addTwo');
    }
    if (count === 1) {
      return this.i18n.t('imageCompare.helper.addOneMore');
    }
    if (count > 2) {
      return this.i18n.t('imageCompare.helper.tooMany');
    }
    if (!this.thresholdValid()) {
      return this.i18n.t('imageCompare.error.threshold');
    }
    return '';
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('imageCompare.destination.default'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly outputBadge = computed(() =>
    this.i18n.t('imageCompare.badge', {
      threshold: this.threshold() ?? DEFAULT_THRESHOLD,
    }),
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
    this.job.takePendingDrop(IMAGE_COMPARE_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  fileCountLabel(): string {
    return `${this.selectedPaths().length} / 2`;
  }

  fileLabel(path: string): string {
    return fileName(path);
  }

  roleLabel(index: number): string {
    return this.i18n.t(
      index === 0 ? 'imageCompare.role.base' : 'imageCompare.role.revised',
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

  onThresholdInput(event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.thresholdText.set(value);
    this.actionMessage.set('');
    if (this.optionsBlocked()) {
      this.job.clearPlan();
      return;
    }
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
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

  resultTitle(result: ImageCompareResult): string {
    const base =
      result.base.name || this.i18n.t('imageCompare.results.baseFallback');
    const revised =
      result.revised.name || this.i18n.t('imageCompare.results.revisedFallback');
    return `${base} → ${revised}`;
  }

  resultMeta(result: ImageCompareResult): string {
    return this.i18n.t('imageCompare.results.meta', {
      threshold: result.threshold,
      baseWidth: result.base.width,
      baseHeight: result.base.height,
      revisedWidth: result.revised.width,
      revisedHeight: result.revised.height,
    });
  }

  resultSizes(result: ImageCompareResult): string {
    return this.i18n.t('imageCompare.results.originalSizes', {
      baseWidth: result.base.width,
      baseHeight: result.base.height,
      revisedWidth: result.revised.width,
      revisedHeight: result.revised.height,
    });
  }

  verdictKind(result: ImageCompareResult): VerdictKind {
    if (result.sizeMismatch) {
      return 'mismatch';
    }
    return (result.metrics?.diffPixels ?? 0) === 0 ? 'identical' : 'different';
  }

  verdictLabel(result: ImageCompareResult): string {
    return this.i18n.t(
      `imageCompare.results.verdict.${this.verdictKind(result)}`,
    );
  }

  formatMetric(value: number, digits = 2): string {
    return Number.isFinite(value) ? value.toFixed(digits) : '—';
  }

  formatPsnr(value: number | null): string {
    if (value === null) {
      return this.i18n.t('imageCompare.metrics.infinite');
    }
    return `${value.toFixed(2)} dB`;
  }

  formatPercent(value: number): string {
    return Number.isFinite(value) ? `${(value * 100).toFixed(2)}%` : '—';
  }

  protected currentOptionsState(): ImageCompareOptionsState {
    return { threshold: this.threshold() ?? DEFAULT_THRESHOLD };
  }

  private buildRequest(): JobRequest {
    return {
      toolId: IMAGE_COMPARE_TOOL_ID,
      mode: 'single',
      inputPaths: [...this.selectedPaths()],
      outputDir: this.outputDir(),
      options: { ...this.currentOptionsState() },
    };
  }

  private applyOptions(options: Record<string, unknown>): void {
    const normalized = normalizeCompareOptions(options);
    this.thresholdText.set(String(normalized.threshold ?? DEFAULT_THRESHOLD));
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
    if (
      typeof info.width === 'number' &&
      info.width > 0 &&
      typeof info.height === 'number' &&
      info.height > 0
    ) {
      parts.push(`${info.width} × ${info.height}`);
    }
    return parts.join(' · ');
  }

  private adoptResults(job: {
    items?: Array<{
      success?: boolean;
      inputPath?: string;
      details?: DetailsRecord | null;
    }> | null;
  }): ImageCompareResult[] {
    const adopted: ImageCompareResult[] = [];
    for (const item of job.items ?? []) {
      if (!item.success || !isRecord(item.details)) {
        continue;
      }
      const details = item.details;
      if (!isRecord(details['base']) || !isRecord(details['revised'])) {
        continue;
      }
      adopted.push({
        inputPath: item.inputPath ?? '',
        outputPath: detailString(details['outputPath']),
        reportPath: detailString(details['reportPath']),
        threshold: detailCount(details['threshold']),
        sizeMismatch: detailBool(details['sizeMismatch']),
        base: toInputInfo(details['base']),
        revised: toInputInfo(details['revised']),
        metrics: toMetrics(details['metrics']),
        diffImage: detailString(details['diffImage']),
        warnings: detailStringList(details['warnings']),
      });
    }
    return adopted;
  }
}
