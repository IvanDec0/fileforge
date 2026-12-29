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
  formatDuration,
} from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';

const VIDEO_ENHANCE_TOOL_ID = 'tool.video.enhance';
const VIDEO_ENHANCE_ROUTE = '/video-enhance';
const OPTIONS_SCHEMA_VERSION = 1;
const PLAN_DEBOUNCE_MS = 200;

const SUPPORTED_VIDEO_EXTENSIONS = new Set(['mp4', 'mov', 'mkv', 'webm']);

const PRESETS = [
  'phone-shaky',
  'low-light',
  'old-tape',
  'banding',
  'custom',
] as const;
const DENOISE_LEVELS = ['off', 'light', 'medium', 'strong'] as const;

const SHAKINESS_MIN = 1;
const SHAKINESS_MAX = 10;
const SMOOTHING_MIN = 0;
const SMOOTHING_MAX = 1000;
const DEFAULT_SHAKINESS = 5;
const DEFAULT_SMOOTHING = 15;

type EnhancePreset = (typeof PRESETS)[number];
type DenoiseLevel = (typeof DENOISE_LEVELS)[number];

type VideoEnhanceOptions = {
  preset: EnhancePreset;
  stabilize: boolean;
  shakiness: number;
  smoothing: number;
  denoise: DenoiseLevel;
  deband: boolean;
  deflicker: boolean;
  deinterlace: boolean;
};

function defaultOptions(): VideoEnhanceOptions {
  return {
    preset: 'phone-shaky',
    stabilize: true,
    shakiness: DEFAULT_SHAKINESS,
    smoothing: DEFAULT_SMOOTHING,
    denoise: 'off',
    deband: false,
    deflicker: false,
    deinterlace: false,
  };
}

function isPreset(value: unknown): value is EnhancePreset {
  return (
    typeof value === 'string' && (PRESETS as readonly string[]).includes(value)
  );
}

function isDenoiseLevel(value: unknown): value is DenoiseLevel {
  return (
    typeof value === 'string' &&
    (DENOISE_LEVELS as readonly string[]).includes(value)
  );
}

function parseBoundedInteger(
  raw: string,
  min: number,
  max: number,
): number | null {
  const text = raw.trim();
  if (!text) {
    return null;
  }
  const value = Number(text);
  if (!Number.isInteger(value) || value < min || value > max) {
    return null;
  }
  return value;
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<VideoEnhanceOptions> {
  const result: Partial<VideoEnhanceOptions> = {};
  if (isPreset(stored['preset'])) {
    result.preset = stored['preset'];
  }
  for (const key of [
    'stabilize',
    'deband',
    'deflicker',
    'deinterlace',
  ] as const) {
    if (typeof stored[key] === 'boolean') {
      result[key] = stored[key] as boolean;
    }
  }
  const shakiness = stored['shakiness'];
  if (
    typeof shakiness === 'number' &&
    Number.isInteger(shakiness) &&
    shakiness >= SHAKINESS_MIN &&
    shakiness <= SHAKINESS_MAX
  ) {
    result.shakiness = shakiness;
  }
  const smoothing = stored['smoothing'];
  if (
    typeof smoothing === 'number' &&
    Number.isInteger(smoothing) &&
    smoothing >= SMOOTHING_MIN &&
    smoothing <= SMOOTHING_MAX
  ) {
    result.smoothing = smoothing;
  }
  if (isDenoiseLevel(stored['denoise'])) {
    result.denoise = stored['denoise'];
  }
  return result;
}

/**
 * Video enhancement page: presets or custom ffmpeg filter chains with
 * two-pass vidstab stabilization, denoise, deband, deflicker and deinterlace.
 */
@Component({
  selector: 'app-video-enhance',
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
  templateUrl: './video-enhance.html',
  styleUrl: './video-enhance.css',
})
export class VideoEnhance implements OnDestroy, OnInit {
  private readonly dropIntake = inject(DropIntakeService);
  private readonly preferences = inject(PreferencesService);
  readonly i18n = inject(I18nService);
  private readonly wailsService = inject(Wails);

  private readonly settings = createToolOptions(this.preferences, {
    toolId: VIDEO_ENHANCE_TOOL_ID,
    schemaVersion: OPTIONS_SCHEMA_VERSION,
    defaults: defaultOptions,
    normalize: normalizeOptions,
  });

  private readonly job: ToolRunController = new ToolRunController({
    toolId: VIDEO_ENHANCE_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: inject(LastRequestService),
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) =>
      SUPPORTED_VIDEO_EXTENSIONS.has(fileExtension(path).toLowerCase()),
    canPlan: () => this.selectedPaths().length > 0,
    canRun: () => this.canRun(),
    alwaysRefreshPlanBeforeRun: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    noticeText: (rejected) =>
      rejected.length > 0
        ? { tone: 'warning', text: this.rejectionNotice(rejected) }
        : null,
    messages: {
      start: 'videoEnhance.error.start',
      planFailed: 'videoEnhance.error.plan',
      waiting: 'videoEnhance.status.waiting',
      inspectFailed: 'videoEnhance.error.inspect',
      statusMissing: 'videoEnhance.error.status',
      cancelFailed: 'videoEnhance.error.cancel',
      openFileFailed: 'videoEnhance.error.openFile',
      revealFailed: 'videoEnhance.error.openFolder',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
    },
  });

  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly presets = PRESETS;
  readonly denoiseLevels = DENOISE_LEVELS;
  readonly shakinessMin = SHAKINESS_MIN;
  readonly shakinessMax = SHAKINESS_MAX;
  readonly smoothingMin = SMOOTHING_MIN;
  readonly smoothingMax = SMOOTHING_MAX;

  readonly preset = signal<EnhancePreset>('phone-shaky');
  readonly stabilize = signal(true);
  readonly shakinessInput = signal(String(DEFAULT_SHAKINESS));
  readonly smoothingInput = signal(String(DEFAULT_SMOOTHING));
  readonly denoise = signal<DenoiseLevel>('off');
  readonly deband = signal(false);
  readonly deflicker = signal(false);
  readonly deinterlace = signal(false);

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

  readonly isCustom = computed(() => this.preset() === 'custom');
  readonly shakinessValue = computed(() =>
    parseBoundedInteger(this.shakinessInput(), SHAKINESS_MIN, SHAKINESS_MAX),
  );
  readonly smoothingValue = computed(() =>
    parseBoundedInteger(this.smoothingInput(), SMOOTHING_MIN, SMOOTHING_MAX),
  );

  readonly shakinessError = computed(() => {
    if (!this.isCustom() || !this.stabilize()) {
      return '';
    }
    if (this.shakinessValue() !== null) {
      return '';
    }
    return this.i18n.t('videoEnhance.shakiness.error', {
      min: SHAKINESS_MIN,
      max: SHAKINESS_MAX,
    });
  });

  readonly smoothingError = computed(() => {
    if (!this.isCustom() || !this.stabilize()) {
      return '';
    }
    if (this.smoothingValue() !== null) {
      return '';
    }
    return this.i18n.t('videoEnhance.smoothing.error', {
      min: SMOOTHING_MIN,
      max: SMOOTHING_MAX,
    });
  });

  readonly customEmpty = computed(
    () =>
      this.isCustom() &&
      !this.stabilize() &&
      this.denoise() === 'off' &&
      !this.deband() &&
      !this.deflicker() &&
      !this.deinterlace(),
  );

  readonly customError = computed(() =>
    this.customEmpty() ? this.i18n.t('videoEnhance.custom.empty') : '',
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('videoEnhance.action.busy');
    }
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('videoEnhance.action.idle');
    }
    return count === 1
      ? this.i18n.t('videoEnhance.action.one')
      : this.i18n.t('videoEnhance.action.many', { count });
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('videoEnhance.output.destinationEach'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      !this.isSubmitting() &&
      !this.isPolling() &&
      !this.toolBlocked(),
  );

  readonly actionHelper = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('videoEnhance.helper.addOne');
    }
    const customError = this.customError();
    if (customError) {
      return customError;
    }
    return this.shakinessError() || this.smoothingError();
  });

  ngOnInit(): void {
    this.applyOptions(this.settings.restore());
    this.job.takePendingDrop(VIDEO_ENHANCE_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  outputBadge(): string {
    return this.presetLabel(this.preset());
  }

  presetLabel(preset: EnhancePreset): string {
    return this.i18n.t(`videoEnhance.preset.${preset}`);
  }

  denoiseLabel(level: DenoiseLevel): string {
    return this.i18n.t(`videoEnhance.denoise.${level}`);
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.videoOne'),
      this.i18n.t('common.videoMany'),
    );
  }

  selectPreset(preset: EnhancePreset): void {
    if (!isPreset(preset) || preset === this.preset()) {
      return;
    }
    this.preset.set(preset);
    this.actionMessage.set('');
    void this.job.refreshPlan();
  }

  onStabilizeToggle(event: Event): void {
    this.stabilize.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.scheduleCustomPlan();
  }

  onShakinessInput(event: Event): void {
    this.shakinessInput.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.scheduleCustomPlan();
  }

  onSmoothingInput(event: Event): void {
    this.smoothingInput.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.scheduleCustomPlan();
  }

  onDenoiseChange(event: Event): void {
    const value = (event.target as HTMLSelectElement | null)?.value ?? '';
    if (!isDenoiseLevel(value)) {
      return;
    }
    this.denoise.set(value);
    this.scheduleCustomPlan();
  }

  onDebandToggle(event: Event): void {
    this.deband.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.scheduleCustomPlan();
  }

  onDeflickerToggle(event: Event): void {
    this.deflicker.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.scheduleCustomPlan();
  }

  onDeinterlaceToggle(event: Event): void {
    this.deinterlace.set(!!(event.target as HTMLInputElement | null)?.checked);
    this.scheduleCustomPlan();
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
    return Boolean(
      this.customError() || this.shakinessError() || this.smoothingError(),
    );
  }

  private scheduleCustomPlan(): void {
    if (this.toolBlocked()) {
      this.job.clearPlan();
      return;
    }
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  private normalizeOptions(
    stored: Record<string, unknown>,
  ): Partial<VideoEnhanceOptions> {
    return normalizeOptions(stored);
  }

  private applyOptions(options: Record<string, unknown>): void {
    const restored = this.normalizeOptions(options);
    this.preset.set(
      isPreset(restored.preset) ? restored.preset : 'phone-shaky',
    );
    this.stabilize.set(
      typeof restored.stabilize === 'boolean' ? restored.stabilize : true,
    );
    this.shakinessInput.set(
      String(
        typeof restored.shakiness === 'number'
          ? restored.shakiness
          : DEFAULT_SHAKINESS,
      ),
    );
    this.smoothingInput.set(
      String(
        typeof restored.smoothing === 'number'
          ? restored.smoothing
          : DEFAULT_SMOOTHING,
      ),
    );
    this.denoise.set(
      isDenoiseLevel(restored.denoise) ? restored.denoise : 'off',
    );
    this.deband.set(
      typeof restored.deband === 'boolean' ? restored.deband : false,
    );
    this.deflicker.set(
      typeof restored.deflicker === 'boolean' ? restored.deflicker : false,
    );
    this.deinterlace.set(
      typeof restored.deinterlace === 'boolean' ? restored.deinterlace : false,
    );
  }

  private currentOptions(): VideoEnhanceOptions {
    return {
      preset: this.preset(),
      stabilize: this.stabilize(),
      shakiness: this.shakinessValue() ?? DEFAULT_SHAKINESS,
      smoothing: this.smoothingValue() ?? DEFAULT_SMOOTHING,
      denoise: this.denoise(),
      deband: this.deband(),
      deflicker: this.deflicker(),
      deinterlace: this.deinterlace(),
    };
  }

  private buildOptions(): Record<string, unknown> {
    if (!this.isCustom()) {
      return { preset: this.preset() };
    }
    const options: Record<string, unknown> = {
      preset: 'custom',
      stabilize: this.stabilize(),
      denoise: this.denoise(),
      deband: this.deband(),
      deflicker: this.deflicker(),
      deinterlace: this.deinterlace(),
    };
    if (this.stabilize()) {
      options['shakiness'] = this.shakinessValue() ?? DEFAULT_SHAKINESS;
      options['smoothing'] = this.smoothingValue() ?? DEFAULT_SMOOTHING;
    }
    return options;
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    return {
      toolId: VIDEO_ENHANCE_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir(),
      options: { ...this.buildOptions() },
    };
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }
    if (typeof info.durationSeconds === 'number' && info.durationSeconds > 0) {
      parts.push(formatDuration(info.durationSeconds));
    }
    return parts.join(' · ');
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
        ? this.i18n.t('videoEnhance.notice.filesOne')
        : this.i18n.t('videoEnhance.notice.filesMany', { count });
    let extensionsCopy: string;
    if (extensions.length === 1) {
      extensionsCopy = this.i18n.t('videoEnhance.notice.extensionOne', {
        extension: extensions[0],
      });
    } else {
      const head = extensions.slice(0, -1).join(', ');
      extensionsCopy = this.i18n.t('videoEnhance.notice.extensionsMany', {
        head,
        tail: extensions[extensions.length - 1],
      });
    }
    return `${filesCopy} ${extensionsCopy}`;
  }
}
