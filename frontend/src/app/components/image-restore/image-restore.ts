import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal
} from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  LucideFolderOpen as FolderOpen,
  LucideDynamicIcon,
  LucideRefreshCw as RefreshCw,
  LucideShieldCheck as ShieldCheck,
  LucideSparkles as Sparkles,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { PreferencesService } from '../../services/preferences.service';
import { LastRequestService } from '../../services/last-request.service';
import { ActivityService } from '../../services/activity.service';
import { ToolchainStateService } from '../../services/toolchain-state.service';
import {
  FileInfo,
  JobRequest,
  ToolchainComponent,
  ToolchainInstallOptions,
  ToolchainStatus,
  Wails,
} from '../../services/wails';
import {
  fileExtension,
  formatBytes,
  formatCount,
} from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';

const RESTORE_TOOL_ID = 'tool.image.restore';
const PLAN_DEBOUNCE_MS = 250;
const OPTIONS_SCHEMA_VERSION = 1;
const PACK_INSTALL_POLL_MS = 500;
const PACK_INSTALL_TIMEOUT_MS = 10 * 60 * 1000;
const DEFAULT_OCR_LANGUAGES = ['eng', 'spa'];
const BLEND_DEFAULT = 70;

const SUPPORTED_IMAGE_EXTENSIONS = new Set(['jpg', 'jpeg', 'png', 'webp']);

type CapabilityStatus = 'loading' | 'ok' | 'error';

export interface PackBanner {
  title: string;
  detail: string;
}

export interface PackComponentState {
  id: string;
  label: string;
  ready: boolean;
  detail: string;
}

type ImageRestoreOptions = {
  blendPercent: number;
};

function defaultOptions(): ImageRestoreOptions {
  return { blendPercent: BLEND_DEFAULT };
}

function clampBlend(value: number): number {
  return Math.min(100, Math.max(0, Math.round(value)));
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<ImageRestoreOptions> {
  const result: Partial<ImageRestoreOptions> = {};
  const blend = Number(stored['blendPercent']);
  if (Number.isFinite(blend) && blend >= 0 && blend <= 100) {
    result.blendPercent = Math.round(blend);
  }
  return result;
}

@Component({
  selector: 'app-image-restore',
  standalone: true,
  imports: [
    RouterLink,
    LucideDynamicIcon,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    OutputPlanCard,
    ResultCard,
    JobCard,
  ],
  templateUrl: './image-restore.html',
  styleUrl: './image-restore.css',
})
export class ImageRestore implements OnDestroy, OnInit {
  private readonly dropIntake = inject(DropIntakeService);
  private readonly preferences = inject(PreferencesService);
  readonly i18n = inject(I18nService);
  private readonly wailsService = inject(Wails);

  /** Shared toolchain state: the page installs and repairs the pack inline. */
  private readonly pack = inject(ToolchainStateService);

  private readonly settings = createToolOptions(this.preferences, {
    toolId: RESTORE_TOOL_ID,
    schemaVersion: OPTIONS_SCHEMA_VERSION,
    defaults: defaultOptions,
    normalize: normalizeOptions,
  });

  private readonly job: ToolRunController = new ToolRunController({
    toolId: RESTORE_TOOL_ID,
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
      this.selectedPaths().length > 0 &&
      this.packReady() &&
      this.optionsValid(),
    canRun: () => this.canRun(),
    extraBlocked: () => this.planBlocked(),
    describeFileInfo: (info) => this.describeFileInfo(info),
    afterPathsChanged: () => this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS),
    noticeText: (rejected) =>
      rejected.length > 0
        ? { tone: 'warning', text: this.rejectionNotice(rejected) }
        : null,
    messages: {
      start: 'imageRestore.error.start',
      planFailed: 'imageRestore.error.plan',
      waiting: 'imageRestore.status.waiting',
      inspectFailed: 'imageRestore.error.inspect',
      statusMissing: 'imageRestore.error.status',
      cancelFailed: 'imageRestore.error.cancel',
      openFileFailed: 'imageRestore.error.openFile',
      revealFailed: 'imageRestore.error.openFolder',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
    },
    onRunAgainAdopted: (request) => this.applyRequestOptions(request),
  });

  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly recheckIcon = RefreshCw;
  readonly restoreIcon = Sparkles;

  readonly selectedPaths = this.job.selectedPaths;
  readonly fileItems = this.job.fileItems;

  readonly blend = signal(BLEND_DEFAULT);
  readonly outputDir = this.job.outputDir;

  readonly toolchain = this.pack.status;
  readonly toolchainEvent = this.pack.event;
  readonly toolchainChecking = signal(false);
  private readonly toolchainChecked = signal(false);

  /** Progress of an install started from this page. */
  private readonly packInstallRequested = signal(false);
  private readonly packInstallFailed = signal('');

  readonly toolchainState = computed<CapabilityStatus>(() => {
    if (!this.toolchainChecked()) {
      return 'loading';
    }
    return this.toolchain()?.success ? 'ok' : 'error';
  });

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

  readonly packInstalling = computed(
    () =>
      this.toolchain()?.installing === true || this.packInstallRequested(),
  );

  readonly packCancelling = computed(
    () =>
      this.toolchain()?.cancelling === true ||
      (this.packInstallRequested() &&
        this.toolchainEvent()?.phase === 'cancelling'),
  );

  readonly packPercent = computed(() => {
    const status = this.toolchain();
    const event = this.toolchainEvent();
    const raw =
      status?.installing && event && !event.done
        ? event.percent
        : (status?.percent ?? 0);
    if (!Number.isFinite(raw)) {
      return 0;
    }
    return Math.min(100, Math.max(0, Math.round(raw)));
  });

  readonly packProgressMessage = computed(() => {
    const event = this.toolchainEvent();
    if (event?.message) {
      return event.message;
    }
    const status = this.toolchain();
    return status?.detail || status?.message || '';
  });

  readonly packInstallError = computed(
    () =>
      this.packInstallFailed().trim() ||
      (this.toolchain()?.error ?? '').trim() ||
      (this.toolchainEvent()?.error ?? '').trim(),
  );

  readonly packComponents = computed<PackComponentState[]>(() => {
    const components = this.toolchain()?.components ?? [];
    const resolve = (
      id: string,
      fallbackLabel: string,
    ): PackComponentState => {
      const component: ToolchainComponent | undefined = components.find(
        (candidate) => candidate.id === id,
      );
      return {
        id,
        label: component?.label?.trim() || fallbackLabel,
        ready: component?.ready === true,
        detail: component?.detail?.trim() ?? '',
      };
    };

    return [
      resolve('restore', this.i18n.t('imageRestore.pack.engineFallback')),
      resolve('restore-model', this.i18n.t('imageRestore.pack.modelFallback')),
      resolve(
        'anonymize-model',
        this.i18n.t('imageRestore.pack.detectorFallback'),
      ),
    ];
  });

  readonly missingPackComponents = computed(() =>
    this.packComponents().filter((component) => !component.ready),
  );

  /** Ready only when the engine, restore model and face detector are verified. */
  readonly packReady = computed(() =>
    this.packComponents().every((component) => component.ready),
  );

  readonly packBanner = computed<PackBanner | null>(() => {
    if (this.packReady() || this.toolchainState() === 'loading') {
      return null;
    }

    if (this.toolchainState() === 'error') {
      return {
        title: this.i18n.t('imageRestore.pack.checkErrorTitle'),
        detail: this.i18n.t('imageRestore.pack.checkErrorDetail'),
      };
    }

    const anyReady = this.packComponents().some(
      (component) => component.ready,
    );
    return {
      title: anyReady
        ? this.i18n.t('imageRestore.pack.needsRepairTitle')
        : this.i18n.t('imageRestore.pack.missingTitle'),
      detail: this.i18n.t('imageRestore.pack.detail', {
        size: this.i18n.t('imageRestore.pack.size'),
      }),
    };
  });

  readonly packBadge = computed(() => {
    if (this.toolchainState() === 'loading' || this.toolchainChecking()) {
      return this.i18n.t('imageRestore.pack.badge.checking');
    }
    return this.packReady()
      ? this.i18n.t('imageRestore.pack.badge.ready')
      : this.i18n.t('imageRestore.pack.badge.missing');
  });

  readonly normalizedBlend = computed(() => clampBlend(this.blend()));

  readonly blendLabel = computed(() => `${this.normalizedBlend()}%`);

  readonly optionsValid = computed(
    () =>
      Number.isFinite(this.blend()) &&
      this.blend() >= 0 &&
      this.blend() <= 100,
  );

  readonly planBlocked = computed(() => this.plan()?.success === false);

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      this.packReady() &&
      this.optionsValid() &&
      !this.planBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('imageRestore.action.restoring');
    }
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('imageRestore.action.restore');
    }
    return count === 1
      ? this.i18n.t('imageRestore.action.restoreOne')
      : this.i18n.t('imageRestore.action.restoreMany', { count });
  });

  readonly helper = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('imageRestore.helper.addImage');
    }
    if (this.toolchainState() === 'loading' || this.toolchainChecking()) {
      return this.i18n.t('imageRestore.helper.checking');
    }
    if (!this.packReady()) {
      return this.i18n.t('imageRestore.helper.notReady');
    }
    return '';
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('imageRestore.destination.original'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly processedSummary = computed<string | null>(() => {
    const job = this.terminalJob();
    if (!job) {
      return null;
    }

    const item = (job.items ?? []).find(
      (candidate) => candidate.success && candidate.message?.trim(),
    );
    return item ? item.message.trim() : null;
  });

  ngOnInit(): void {
    this.restoreOptions();
    void this.refreshToolchain();

    this.job.takePendingDrop('/image-restore');
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.imageOne'),
      this.i18n.t('common.imageMany'),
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

  onBlendInput(event: Event): void {
    const raw = (event.target as HTMLInputElement | null)?.value ?? '';
    const value = Number(raw);
    if (!Number.isFinite(value)) {
      return;
    }
    this.blend.set(clampBlend(value));
    this.actionMessage.set('');
    this.schedulePlan();
  }

  async chooseOutputFolder(): Promise<void> {
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }
    this.outputDir.set(directory);
    this.actionMessage.set('');
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  useOriginalFolders(): void {
    if (this.outputDir() === '') {
      return;
    }
    this.outputDir.set('');
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  async refreshToolchain(): Promise<void> {
    this.toolchainChecking.set(true);
    try {
      await this.pack.refresh();
    } finally {
      this.toolchainChecking.set(false);
      this.toolchainChecked.set(true);
    }

    if (this.selectedPaths().length === 0) {
      return;
    }
    if (this.packReady()) {
      this.schedulePlan();
    } else {
      this.job.clearPlan();
    }
  }

  async installPack(): Promise<void> {
    if (this.packInstalling()) {
      return;
    }

    this.packInstallFailed.set('');
    this.packInstallRequested.set(true);

    const status = this.toolchain();
    const response = await this.pack.install(this.packInstallOptions(status));
    if (!response) {
      this.packInstallRequested.set(false);
      this.packInstallFailed.set(
        this.i18n.t('imageRestore.pack.installFailed'),
      );
      return;
    }

    if (!response.installing) {
      await this.finishPackInstall();
      return;
    }

    void this.awaitPackInstall();
  }

  async cancelPackInstall(): Promise<void> {
    await this.pack.cancel();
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

  private packInstallOptions(
    status: ToolchainStatus | null,
  ): ToolchainInstallOptions {
    return {
      model: status?.model || 'medium',
      ocrLanguages:
        status?.ocrLanguages && status.ocrLanguages.length > 0
          ? [...status.ocrLanguages]
          : [...DEFAULT_OCR_LANGUAGES],
    };
  }

  private async awaitPackInstall(): Promise<void> {
    const deadline = Date.now() + PACK_INSTALL_TIMEOUT_MS;
    while (this.toolchain()?.installing && Date.now() < deadline) {
      await new Promise((resolve) => setTimeout(resolve, PACK_INSTALL_POLL_MS));
    }
    await this.finishPackInstall();
  }

  private async finishPackInstall(): Promise<void> {
    this.packInstallRequested.set(false);
    await this.refreshToolchain();
    if (this.selectedPaths().length > 0 && this.packReady()) {
      this.schedulePlan();
    }
  }

  private currentOptions(): ImageRestoreOptions {
    return { blendPercent: this.normalizedBlend() };
  }

  private restoreOptions(): void {
    const options = this.settings.restore();
    this.blend.set(options.blendPercent);
  }

  private applyRequestOptions(request: JobRequest): void {
    const options = request.options ?? {};
    const blend = Number(options['blendPercent']);
    if (Number.isFinite(blend) && blend >= 0 && blend <= 100) {
      this.blend.set(clampBlend(blend));
    }
  }

  private schedulePlan(): void {
    if (
      this.selectedPaths().length === 0 ||
      !this.packReady() ||
      !this.optionsValid()
    ) {
      this.job.clearPlan();
      return;
    }
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    return {
      toolId: RESTORE_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir(),
      options: { blendPercent: this.normalizedBlend() },
    };
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }
    if (typeof info.width === 'number' && typeof info.height === 'number') {
      parts.push(`${info.width} × ${info.height}`);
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
        ? this.i18n.t('imageRestore.notice.filesOne')
        : this.i18n.t('imageRestore.notice.filesMany', { count });

    let extensionsCopy: string;
    if (extensions.length === 1) {
      extensionsCopy = this.i18n.t('imageRestore.notice.extensionOne', {
        extension: extensions[0],
      });
    } else {
      const head = extensions.slice(0, -1).join(', ');
      extensionsCopy = this.i18n.t('imageRestore.notice.extensionsMany', {
        head,
        tail: extensions[extensions.length - 1],
      });
    }

    return `${filesCopy} ${extensionsCopy}`;
  }
}
