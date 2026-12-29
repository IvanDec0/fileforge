import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  LucideFolderOpen as FolderOpen,
  LucideDynamicIcon,
  LucideShieldCheck as ShieldCheck,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { ActivityService } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { PreferencesService } from '../../services/preferences.service';
import { FileInfo, JobRequest, Wails } from '../../services/wails';
import {
  fileExtension,
  formatBytes,
  formatCount,
} from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';

const VIDEO_SUBTITLES_TOOL_ID = 'tool.video.subtitles';
const VIDEO_SUBTITLES_ROUTE = '/video-subtitles';
const OPTIONS_SCHEMA_VERSION = 1;
const PLAN_DEBOUNCE_MS = 200;

const SUPPORTED_SUBTITLE_EXTENSIONS = new Set(['srt', 'vtt', 'ass', 'ssa']);

const MODES = ['convert', 'retime', 'fix'] as const;
const FORMATS = ['srt', 'vtt', 'ass'] as const;

const OFFSET_MIN = -3600;
const OFFSET_MAX = 3600;
const SCALE_MIN = 0.1;
const SCALE_MAX = 10;
const DEFAULT_OFFSET = 0;
const DEFAULT_SCALE = 1;
const DEFAULT_FORMAT: SubtitleFormat = 'vtt';

type SubtitleMode = (typeof MODES)[number];
type SubtitleFormat = (typeof FORMATS)[number];

type SubtitleOptions = {
  mode: SubtitleMode;
  format: SubtitleFormat;
  offsetSeconds: number;
  scaleFactor: number;
  fixOverlaps: boolean;
  dropEmpty: boolean;
};

export interface SubtitleResultSummary {
  tone: 'success' | 'warning';
  text: string;
  warnings: string[];
}

function defaultOptions(): SubtitleOptions {
  return {
    mode: 'convert',
    format: DEFAULT_FORMAT,
    offsetSeconds: DEFAULT_OFFSET,
    scaleFactor: DEFAULT_SCALE,
    fixOverlaps: true,
    dropEmpty: true,
  };
}

function isMode(value: unknown): value is SubtitleMode {
  return (
    typeof value === 'string' && (MODES as readonly string[]).includes(value)
  );
}

function isFormat(value: unknown): value is SubtitleFormat {
  return (
    typeof value === 'string' && (FORMATS as readonly string[]).includes(value)
  );
}

function parseBoundedNumber(raw: string, min: number, max: number): number | null {
  const text = raw.trim();
  if (!text) {
    return null;
  }
  const value = Number(text);
  if (!Number.isFinite(value) || value < min || value > max) {
    return null;
  }
  return value;
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<SubtitleOptions> {
  const result: Partial<SubtitleOptions> = {};
  if (isMode(stored['mode'])) {
    result.mode = stored['mode'];
  }
  if (isFormat(stored['format'])) {
    result.format = stored['format'];
  }
  const offset = stored['offsetSeconds'];
  if (
    typeof offset === 'number' &&
    Number.isFinite(offset) &&
    offset >= OFFSET_MIN &&
    offset <= OFFSET_MAX
  ) {
    result.offsetSeconds = offset;
  }
  const scale = stored['scaleFactor'];
  if (
    typeof scale === 'number' &&
    Number.isFinite(scale) &&
    scale >= SCALE_MIN &&
    scale <= SCALE_MAX
  ) {
    result.scaleFactor = scale;
  }
  for (const key of ['fixOverlaps', 'dropEmpty'] as const) {
    if (typeof stored[key] === 'boolean') {
      result[key] = stored[key] as boolean;
    }
  }
  return result;
}

/**
 * Subtitle tools page: convert SRT/WebVTT/ASS, retime by offset and scale, or
 * fix overlap/order/empty cues. Everything runs locally with no external tools.
 */
@Component({
  selector: 'app-video-subtitles',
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
  templateUrl: './video-subtitles.html',
  styleUrl: './video-subtitles.css',
})
export class VideoSubtitles implements OnDestroy, OnInit {
  private readonly dropIntake = inject(DropIntakeService);
  private readonly preferences = inject(PreferencesService);
  readonly i18n = inject(I18nService);
  private readonly wailsService = inject(Wails);

  private readonly settings = createToolOptions(this.preferences, {
    toolId: VIDEO_SUBTITLES_TOOL_ID,
    schemaVersion: OPTIONS_SCHEMA_VERSION,
    defaults: defaultOptions,
    normalize: normalizeOptions,
  });

  private readonly job: ToolRunController = new ToolRunController({
    toolId: VIDEO_SUBTITLES_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: inject(LastRequestService),
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) =>
      SUPPORTED_SUBTITLE_EXTENSIONS.has(fileExtension(path).toLowerCase()),
    canPlan: () => this.selectedPaths().length > 0 && !this.toolBlocked(),
    canRun: () => this.canRun(),
    alwaysRefreshPlanBeforeRun: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    noticeText: (rejected) =>
      rejected.length > 0
        ? { tone: 'warning', text: this.rejectionNotice(rejected) }
        : null,
    messages: {
      start: 'videoSubtitles.error.start',
      planFailed: 'videoSubtitles.error.plan',
      waiting: 'videoSubtitles.status.waiting',
      inspectFailed: 'videoSubtitles.error.inspect',
      statusMissing: 'videoSubtitles.error.status',
      cancelFailed: 'videoSubtitles.error.cancel',
      openFileFailed: 'videoSubtitles.error.openFile',
      revealFailed: 'videoSubtitles.error.openFolder',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
    },
    onRunAgainAdopted: (request) => {
      this.applyOptions(request.options);
    },
  });

  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly modes = MODES;
  readonly formats = FORMATS;
  readonly offsetMin = OFFSET_MIN;
  readonly offsetMax = OFFSET_MAX;
  readonly scaleMin = SCALE_MIN;
  readonly scaleMax = SCALE_MAX;

  readonly accept =
    '.srt,.vtt,.ass,.ssa,text/vtt,application/x-subrip';

  readonly mode = signal<SubtitleMode>('convert');
  readonly format = signal<SubtitleFormat>(DEFAULT_FORMAT);
  readonly offsetInput = signal(String(DEFAULT_OFFSET));
  readonly scaleInput = signal(String(DEFAULT_SCALE));
  readonly fixOverlaps = signal(true);
  readonly dropEmpty = signal(true);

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

  readonly offsetValue = computed(() =>
    parseBoundedNumber(this.offsetInput(), OFFSET_MIN, OFFSET_MAX),
  );
  readonly scaleValue = computed(() =>
    parseBoundedNumber(this.scaleInput(), SCALE_MIN, SCALE_MAX),
  );

  readonly offsetError = computed(() => {
    if (this.mode() !== 'retime' || this.offsetValue() !== null) {
      return '';
    }
    return this.i18n.t('videoSubtitles.offset.error', {
      min: OFFSET_MIN,
      max: OFFSET_MAX,
    });
  });

  readonly scaleError = computed(() => {
    if (this.mode() !== 'retime' || this.scaleValue() !== null) {
      return '';
    }
    return this.i18n.t('videoSubtitles.scale.error', {
      min: SCALE_MIN,
      max: SCALE_MAX,
    });
  });

  readonly retimeEmptyError = computed(() => {
    if (this.mode() !== 'retime') {
      return '';
    }
    const offset = this.offsetValue();
    const scale = this.scaleValue();
    if (offset === null || scale === null) {
      return '';
    }
    return offset === 0 && scale === 1
      ? this.i18n.t('videoSubtitles.retime.empty')
      : '';
  });

  readonly fixEmptyError = computed(() =>
    this.mode() === 'fix' && !this.fixOverlaps() && !this.dropEmpty()
      ? this.i18n.t('videoSubtitles.fix.empty')
      : '',
  );

  readonly modeBannerError = computed(
    () => this.retimeEmptyError() || this.fixEmptyError(),
  );

  readonly modeError = computed(
    () => this.offsetError() || this.scaleError() || this.modeBannerError(),
  );

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      !this.isSubmitting() &&
      !this.isPolling() &&
      !this.toolBlocked(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('videoSubtitles.action.busy');
    }
    const count = this.selectedPaths().length;
    const mode = this.mode();
    if (count === 0) {
      return this.i18n.t(`videoSubtitles.action.${mode}Idle`);
    }
    return count === 1
      ? this.i18n.t(`videoSubtitles.action.${mode}One`)
      : this.i18n.t(`videoSubtitles.action.${mode}Many`, { count });
  });

  readonly outputBadge = computed(() => {
    const mode = this.mode();
    if (mode === 'convert') {
      return this.i18n.t('videoSubtitles.badge.convert', {
        format: this.format().toUpperCase(),
      });
    }
    return this.i18n.t(`videoSubtitles.badge.${mode}`);
  });

  readonly verbPast = computed(() =>
    this.mode() === 'convert' ? 'converted' : 'processed',
  );

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('videoSubtitles.output.destinationEach'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly actionHelper = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('videoSubtitles.helper.addOne');
    }
    return this.modeError();
  });

  readonly resultSummary = computed<SubtitleResultSummary | null>(() => {
    const job = this.terminalJob();
    if (!job) {
      return null;
    }
    const items = job.items ?? [];
    const warnings: string[] = [];
    for (const item of items) {
      const raw = item.details?.['warnings'];
      if (!Array.isArray(raw)) {
        continue;
      }
      for (const entry of raw) {
        if (
          typeof entry === 'string' &&
          entry.trim().length > 0 &&
          !warnings.includes(entry.trim())
        ) {
          warnings.push(entry.trim());
        }
      }
    }
    const successItem = items.find(
      (item) => item.success && (item.message ?? '').trim().length > 0,
    );
    if (!successItem && warnings.length === 0) {
      return null;
    }
    const failed = items.some((item) => !item.success);
    return {
      tone:
        warnings.length > 0 || failed || job.status === 'partial_success'
          ? 'warning'
          : 'success',
      text:
        successItem?.message?.trim() ||
        job.message?.trim() ||
        this.i18n.t('videoSubtitles.result.done'),
      warnings,
    };
  });

  ngOnInit(): void {
    this.applyOptions(this.settings.restore());
    this.job.takePendingDrop(VIDEO_SUBTITLES_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  modeLabel(mode: SubtitleMode): string {
    return this.i18n.t(`videoSubtitles.mode.${mode}`);
  }

  formatLabel(format: SubtitleFormat): string {
    return format === 'vtt' ? 'WebVTT' : format.toUpperCase();
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.fileOne'),
      this.i18n.t('common.fileMany'),
    );
  }

  selectMode(mode: SubtitleMode): void {
    if (!isMode(mode) || mode === this.mode()) {
      return;
    }
    this.mode.set(mode);
    this.actionMessage.set('');
    this.schedulePlanForOptions();
  }

  onFormatChange(event: Event): void {
    const value = (event.target as HTMLSelectElement | null)?.value ?? '';
    if (!isFormat(value)) {
      return;
    }
    this.format.set(value);
    this.actionMessage.set('');
    this.schedulePlanForOptions();
  }

  onOffsetInput(event: Event): void {
    this.offsetInput.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.actionMessage.set('');
    this.schedulePlanForOptions();
  }

  onScaleInput(event: Event): void {
    this.scaleInput.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.actionMessage.set('');
    this.schedulePlanForOptions();
  }

  onFixOverlapsToggle(event: Event): void {
    this.fixOverlaps.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.actionMessage.set('');
    this.schedulePlanForOptions();
  }

  onDropEmptyToggle(event: Event): void {
    this.dropEmpty.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.actionMessage.set('');
    this.schedulePlanForOptions();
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

  async chooseOutputFolder(): Promise<void> {
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }
    this.outputDir.set(directory);
    this.actionMessage.set('');
    await this.job.refreshPlan();
  }

  useOriginalFolders(): void {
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

  async retryFailed(): Promise<void> {
    const failed = (this.jobResult()?.items ?? [])
      .filter((item) => !item.success)
      .map((item) => item.inputPath)
      .filter((path) => path.length > 0);

    if (failed.length === 0) {
      return;
    }

    this.job.replacePaths([...new Set(failed)], { notify: false });
    this.job.clearRunOutcome();

    const planned = await this.job.refreshPlan();
    if (!planned) {
      return;
    }

    await this.job.run();
  }

  reset(): void {
    this.job.reset();
  }

  private toolBlocked(): boolean {
    return this.modeError().length > 0;
  }

  private schedulePlanForOptions(): void {
    if (this.toolBlocked()) {
      this.job.clearPlan();
      return;
    }
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  private applyOptions(options: Record<string, unknown>): void {
    const restored = normalizeOptions(options);
    this.mode.set(restored.mode ?? 'convert');
    this.format.set(restored.format ?? DEFAULT_FORMAT);
    this.offsetInput.set(String(restored.offsetSeconds ?? DEFAULT_OFFSET));
    this.scaleInput.set(String(restored.scaleFactor ?? DEFAULT_SCALE));
    this.fixOverlaps.set(restored.fixOverlaps ?? true);
    this.dropEmpty.set(restored.dropEmpty ?? true);
  }

  private currentOptions(): SubtitleOptions {
    return {
      mode: this.mode(),
      format: this.format(),
      offsetSeconds: this.offsetValue() ?? DEFAULT_OFFSET,
      scaleFactor: this.scaleValue() ?? DEFAULT_SCALE,
      fixOverlaps: this.fixOverlaps(),
      dropEmpty: this.dropEmpty(),
    };
  }

  private buildOptions(): Record<string, unknown> {
    switch (this.mode()) {
      case 'retime':
        return {
          mode: 'retime',
          offsetSeconds: this.offsetValue() ?? DEFAULT_OFFSET,
          scaleFactor: this.scaleValue() ?? DEFAULT_SCALE,
        };
      case 'fix':
        return {
          mode: 'fix',
          fixOverlaps: this.fixOverlaps(),
          dropEmpty: this.dropEmpty(),
        };
      default:
        return { mode: 'convert', format: this.format() };
    }
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    return {
      toolId: VIDEO_SUBTITLES_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir(),
      options: { ...this.buildOptions() },
    };
  }

  private describeFileInfo(info: FileInfo): string {
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      return formatBytes(info.sizeBytes);
    }
    return '';
  }

  private rejectionNotice(rejected: readonly string[]): string {
    const extensions = [
      ...new Set(
        rejected.map((path) => fileExtension(path).toUpperCase() || 'UNKNOWN'),
      ),
    ];
    const count = rejected.length;
    const filesCopy =
      count === 1
        ? this.i18n.t('videoSubtitles.notice.filesOne')
        : this.i18n.t('videoSubtitles.notice.filesMany', { count });
    let extensionsCopy: string;
    if (extensions.length === 1) {
      extensionsCopy = this.i18n.t('videoSubtitles.notice.extensionOne', {
        extension: extensions[0],
      });
    } else {
      const head = extensions.slice(0, -1).join(', ');
      extensionsCopy = this.i18n.t('videoSubtitles.notice.extensionsMany', {
        head,
        tail: extensions[extensions.length - 1],
      });
    }
    return `${filesCopy} ${extensionsCopy}`;
  }
}
