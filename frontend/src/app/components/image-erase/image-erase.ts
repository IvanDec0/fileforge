import {
  Component,
  ElementRef,
  OnDestroy,
  OnInit,
  ViewChild,
  computed,
  inject,
  signal
} from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  LucideEraser as Eraser,
  LucideFolderOpen as FolderOpen,
  LucideDynamicIcon,
  LucideRefreshCw as RefreshCw,
  LucideShieldCheck as ShieldCheck,
  LucideTrash2 as Trash2,
  LucideTriangleAlert as TriangleAlert,
  LucideUndo2 as Undo2,
  LucideX as X,
} from '../../ui/icons';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import {
  describeToolError,
  localizeToolError,
} from '../../services/tool-error';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { PreferencesService } from '../../services/preferences.service';
import { LastRequestService } from '../../services/last-request.service';
import { ActivityService } from '../../services/activity.service';
import { ToolchainStateService } from '../../services/toolchain-state.service';
import {
  FileInfo,
  ImagePreviewSourceResponse,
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
import { ToolRunController } from '../../utils/tool-run-controller';

const ERASE_TOOL_ID = 'tool.image.erase';
const PLAN_DEBOUNCE_MS = 250;
const PACK_INSTALL_POLL_MS = 500;
const PACK_INSTALL_TIMEOUT_MS = 10 * 60 * 1000;
const DEFAULT_OCR_LANGUAGES = ['eng', 'spa'];
const MAX_REGIONS = 20;
const MIN_REGION_SIZE = 0.005;
const BOUNDS_EPSILON = 1e-6;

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

export interface EraseRegion {
  x: number;
  y: number;
  w: number;
  h: number;
}

interface DrawDraft {
  startX: number;
  startY: number;
  endX: number;
  endY: number;
}

function clamp01(value: number): number {
  return Math.min(1, Math.max(0, value));
}

function round6(value: number): number {
  return Math.round(value * 1e6) / 1e6;
}

function isValidRegion(value: unknown): value is EraseRegion {
  if (!value || typeof value !== 'object' || Array.isArray(value)) {
    return false;
  }
  const region = value as Record<string, unknown>;
  const keys = Object.keys(region);
  if (
    keys.length !== 4 ||
    !['x', 'y', 'w', 'h'].every((key) => Object.prototype.hasOwnProperty.call(region, key))
  ) {
    return false;
  }
  const rawX = region['x'];
  const rawY = region['y'];
  const rawW = region['w'];
  const rawH = region['h'];
  if (
    typeof rawX !== 'number' ||
    typeof rawY !== 'number' ||
    typeof rawW !== 'number' ||
    typeof rawH !== 'number'
  ) {
    return false;
  }
  const x = rawX;
  const y = rawY;
  const w = rawW;
  const h = rawH;
  if (
    !Number.isFinite(x) ||
    !Number.isFinite(y) ||
    !Number.isFinite(w) ||
    !Number.isFinite(h)
  ) {
    return false;
  }
  if (x < 0 || y < 0 || x > 1 || y > 1 || w <= 0 || h <= 0 || w > 1 || h > 1) {
    return false;
  }
  return x + w <= 1 + BOUNDS_EPSILON && y + h <= 1 + BOUNDS_EPSILON;
}

function draftToRegion(draft: DrawDraft): EraseRegion | null {
  const x1 = clamp01(Math.min(draft.startX, draft.endX));
  const y1 = clamp01(Math.min(draft.startY, draft.endY));
  const x2 = clamp01(Math.max(draft.startX, draft.endX));
  const y2 = clamp01(Math.max(draft.startY, draft.endY));
  const x = round6(x1);
  const y = round6(y1);
  let w = round6(x2 - x1);
  let h = round6(y2 - y1);
  if (x + w > 1) {
    w = round6(Math.max(0, 1 - x));
  }
  if (y + h > 1) {
    h = round6(Math.max(0, 1 - y));
  }
  if (w < MIN_REGION_SIZE || h < MIN_REGION_SIZE) {
    return null;
  }
  return { x, y, w, h };
}

function parseRegionsOption(raw: unknown): EraseRegion[] {
  if (typeof raw !== 'string' || raw.trim().length === 0) {
    return [];
  }
  try {
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) {
      return [];
    }
    const regions = parsed.filter(isValidRegion).slice(0, MAX_REGIONS);
    return regions.map((region) => ({
      x: region.x,
      y: region.y,
      w: region.w,
      h: region.h,
    }));
  } catch {
    return [];
  }
}

@Component({
  selector: 'app-image-erase',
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
  templateUrl: './image-erase.html',
  styleUrl: './image-erase.css',
})
export class ImageErase implements OnDestroy, OnInit {
  private readonly dropIntake = inject(DropIntakeService);
  private readonly preferences = inject(PreferencesService);
  readonly i18n = inject(I18nService);
  private readonly wailsService = inject(Wails);

  /** Shared toolchain state: the page installs and repairs the pack inline. */
  private readonly pack = inject(ToolchainStateService);

  @ViewChild('previewImage') previewImage?: ElementRef<HTMLImageElement>;

  private readonly job: ToolRunController = new ToolRunController({
    toolId: ERASE_TOOL_ID,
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
      this.selectedPaths().length === 1 &&
      this.packReady() &&
      this.regionsValid(),
    canRun: () => this.canRun(),
    extraBlocked: () => this.planBlocked(),
    describeFileInfo: (info) => this.describeFileInfo(info),
    fileDialog: 'single',
    afterPathsChanged: (previousPaths, paths) =>
      this.onQueueChanged(previousPaths, paths),
    noticeText: (rejected) =>
      rejected.length > 0
        ? { tone: 'warning', text: this.i18n.t('imageErase.notice.unsupported') }
        : null,
    messages: {
      start: 'imageErase.error.start',
      planFailed: 'imageErase.error.plan',
      waiting: 'imageErase.status.waiting',
      inspectFailed: 'imageErase.error.inspect',
      statusMissing: 'imageErase.error.status',
      cancelFailed: 'imageErase.error.cancel',
      openFileFailed: 'imageErase.error.openFile',
      revealFailed: 'imageErase.error.openFolder',
    },
  });

  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly recheckIcon = RefreshCw;
  readonly eraseIcon = Eraser;
  readonly trashIcon = Trash2;
  readonly undoIcon = Undo2;

  readonly selectedPaths = this.job.selectedPaths;
  readonly fileItems = this.job.fileItems;
  readonly outputDir = this.job.outputDir;

  readonly toolchain = this.pack.status;
  readonly toolchainEvent = this.pack.event;
  readonly toolchainChecking = signal(false);
  private readonly toolchainChecked = signal(false);

  /** Progress of an install started from this page. */
  private readonly packInstallRequested = signal(false);
  private readonly packInstallFailed = signal('');

  readonly previewUrl = signal('');
  readonly imageWidth = signal(0);
  readonly imageHeight = signal(0);
  readonly previewLoading = signal(false);
  readonly previewError = signal('');

  readonly regions = signal<EraseRegion[]>([]);
  readonly drawDraft = signal<DrawDraft | null>(null);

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
      resolve('erase', this.i18n.t('imageErase.pack.engineFallback')),
      resolve('erase-model', this.i18n.t('imageErase.pack.modelFallback')),
    ];
  });

  readonly missingPackComponents = computed(() =>
    this.packComponents().filter((component) => !component.ready),
  );

  /** Ready only when the shared engine and the LaMa model are verified. */
  readonly packReady = computed(() =>
    this.packComponents().every((component) => component.ready),
  );

  readonly packBanner = computed<PackBanner | null>(() => {
    if (this.packReady() || this.toolchainState() === 'loading') {
      return null;
    }

    if (this.toolchainState() === 'error') {
      return {
        title: this.i18n.t('imageErase.pack.checkErrorTitle'),
        detail: this.i18n.t('imageErase.pack.checkErrorDetail'),
      };
    }

    const anyReady = this.packComponents().some(
      (component) => component.ready,
    );
    return {
      title: anyReady
        ? this.i18n.t('imageErase.pack.needsRepairTitle')
        : this.i18n.t('imageErase.pack.missingTitle'),
      detail: this.i18n.t('imageErase.pack.detail', {
        size: this.i18n.t('imageErase.pack.size'),
      }),
    };
  });

  readonly packBadge = computed(() => {
    if (this.toolchainState() === 'loading' || this.toolchainChecking()) {
      return this.i18n.t('imageErase.pack.badge.checking');
    }
    return this.packReady()
      ? this.i18n.t('imageErase.pack.badge.ready')
      : this.i18n.t('imageErase.pack.badge.missing');
  });

  readonly hasPreview = computed(
    () =>
      this.previewUrl().length > 0 &&
      this.imageWidth() > 0 &&
      this.imageHeight() > 0,
  );

  readonly regionsValid = computed(() => {
    const list = this.regions();
    return (
      list.length >= 1 &&
      list.length <= MAX_REGIONS &&
      list.every((region) => isValidRegion(region))
    );
  });

  readonly draftRegion = computed<EraseRegion | null>(() => {
    const draft = this.drawDraft();
    return draft ? draftToRegion(draft) : null;
  });

  readonly regionCount = computed(() => this.regions().length);

  readonly planBlocked = computed(() => this.plan()?.success === false);

  readonly canRun = computed(
    () =>
      this.selectedPaths().length === 1 &&
      this.packReady() &&
      this.regionsValid() &&
      !this.planBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('imageErase.action.erasing');
    }
    return this.i18n.t('imageErase.action.erase');
  });

  readonly helper = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('imageErase.helper.addImage');
    }
    if (this.toolchainState() === 'loading' || this.toolchainChecking()) {
      return this.i18n.t('imageErase.helper.checking');
    }
    if (!this.packReady()) {
      return this.i18n.t('imageErase.helper.notReady');
    }
    if (this.regions().length === 0) {
      return this.i18n.t('imageErase.helper.drawRegion');
    }
    return '';
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('imageErase.destination.original'),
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

  private previewGeneration = 0;

  ngOnInit(): void {
    void this.refreshToolchain();

    const pending = this.dropIntake.take('/image-erase');
    if (pending.length > 0) {
      this.onPathsSelected(pending);
    }
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
    this.previewGeneration += 1;
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.imageOne'),
      this.i18n.t('common.imageMany'),
    );
  }

  regionDetail(region: EraseRegion): string {
    return this.i18n.t('imageErase.regions.detail', {
      x: Math.round(region.x * 100),
      y: Math.round(region.y * 100),
      width: Math.round(region.w * 100),
      height: Math.round(region.h * 100),
    });
  }

  onPathsSelected(paths: string[]): void {
    const incoming = (Array.isArray(paths) ? paths : [])
      .map((path) => path.trim())
      .filter((path) => path.length > 0);
    if (incoming.length === 0) {
      return;
    }

    const accepted = incoming.filter((path) =>
      SUPPORTED_IMAGE_EXTENSIONS.has(fileExtension(path).toLowerCase()),
    );
    const rejected = incoming.filter((path) => !accepted.includes(path));
    const parts: string[] = [];
    if (accepted.length > 1) {
      parts.push(this.i18n.t('imageErase.notice.onlyOne'));
    }
    if (rejected.length > 0) {
      parts.push(this.i18n.t('imageErase.notice.unsupported'));
    }
    this.job.notice.set(
      parts.length > 0 ? { tone: 'warning', text: parts.join(' ') } : null,
    );

    if (accepted.length === 0) {
      return;
    }

    const first = accepted[0];
    const current = this.selectedPaths();
    if (current.length === 1 && current[0] === first) {
      return;
    }

    this.job.replacePaths([first]);
  }

  async chooseFiles(): Promise<void> {
    const path = (await this.wailsService.openFileDialog()).trim();
    if (path.length > 0) {
      this.onPathsSelected([path]);
    }
  }

  clear(): void {
    this.job.clear();
  }

  removeFile(path: string): void {
    this.job.removeFile(path);
  }

  onOverlayPointerDown(event: PointerEvent): void {
    if (!this.hasPreview()) {
      return;
    }
    const point = this.pointerToNormalized(event);
    if (!point) {
      return;
    }
    if (this.regions().length >= MAX_REGIONS) {
      this.actionMessage.set(this.i18n.t('imageErase.regions.limit'));
      return;
    }

    this.drawDraft.set({
      startX: point.x,
      startY: point.y,
      endX: point.x,
      endY: point.y,
    });

    const target = event.currentTarget as Element | null;
    target?.setPointerCapture?.(event.pointerId);
    this.actionMessage.set('');
  }

  onOverlayPointerMove(event: PointerEvent): void {
    const draft = this.drawDraft();
    if (!draft) {
      return;
    }
    const point = this.pointerToNormalized(event);
    if (!point) {
      return;
    }
    this.drawDraft.set({
      ...draft,
      endX: point.x,
      endY: point.y,
    });
  }

  onOverlayPointerUp(): void {
    const draft = this.drawDraft();
    if (!draft) {
      return;
    }
    this.drawDraft.set(null);

    const region = draftToRegion(draft);
    if (!region) {
      return;
    }
    if (this.regions().length >= MAX_REGIONS) {
      this.actionMessage.set(this.i18n.t('imageErase.regions.limit'));
      return;
    }
    this.regions.update((list) => [...list, region]);
    this.onRegionsChanged();
  }

  removeRegion(index: number): void {
    const list = this.regions();
    if (index < 0 || index >= list.length) {
      return;
    }
    this.regions.set(list.filter((_, position) => position !== index));
    this.onRegionsChanged();
  }

  undoRegion(): void {
    const list = this.regions();
    if (list.length === 0) {
      return;
    }
    this.regions.set(list.slice(0, -1));
    this.onRegionsChanged();
  }

  clearRegions(): void {
    if (this.regions().length === 0) {
      return;
    }
    this.regions.set([]);
    this.drawDraft.set(null);
    this.onRegionsChanged();
  }

  onPreviewImageLoaded(): void {
    // The overlay maps pointer coordinates from the rendered image rect on
    // demand; no cached geometry needs refreshing here.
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
        this.i18n.t('imageErase.pack.installFailed'),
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
    const previous = this.selectedPaths()[0] ?? '';
    this.job.adoptRunAgain(event);
    this.applyRequestOptions(event.request);
    const next = this.selectedPaths()[0] ?? '';
    if (previous !== next) {
      this.resetRegions();
      void this.refreshPreviewSource();
    }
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

    const previous = this.selectedPaths()[0] ?? '';
    const next = failed[0];
    this.job.replacePaths([next], { notify: false });
    this.job.clearRunOutcome();
    if (previous !== next) {
      this.resetRegions();
      await this.refreshPreviewSource();
    }

    const planned = await this.job.refreshPlan();
    if (!planned) {
      return;
    }

    await this.job.run();
  }

  reset(): void {
    this.job.reset();
    this.previewGeneration += 1;
    this.previewUrl.set('');
    this.imageWidth.set(0);
    this.imageHeight.set(0);
    this.previewLoading.set(false);
    this.previewError.set('');
    this.resetRegions();
  }

  private onQueueChanged(
    previousPaths: readonly string[],
    paths: readonly string[],
  ): void {
    let effective = [...paths];
    if (effective.length > 1) {
      this.job.replacePaths([effective[0]], { notify: false });
      this.job.notice.set({
        tone: 'warning',
        text: this.i18n.t('imageErase.notice.onlyOne'),
      });
      effective = [...this.selectedPaths()];
    }

    const previousFirst = previousPaths[0] ?? '';
    const first = effective[0] ?? '';
    if (previousFirst !== first) {
      this.resetRegions();
      void this.refreshPreviewSource();
    }

    if (first.length > 0 && this.packReady() && this.regionsValid()) {
      this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
    } else {
      this.job.clearPlan();
    }
  }

  private resetRegions(): void {
    this.regions.set([]);
    this.drawDraft.set(null);
  }

  private onRegionsChanged(): void {
    this.actionMessage.set('');
    if (
      this.selectedPaths().length === 1 &&
      this.packReady() &&
      this.regionsValid()
    ) {
      this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
    } else {
      this.job.clearPlan();
    }
  }

  private schedulePlan(): void {
    if (
      this.selectedPaths().length !== 1 ||
      !this.packReady() ||
      !this.regionsValid()
    ) {
      this.job.clearPlan();
      return;
    }
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  private buildRequest(): JobRequest {
    const path = this.selectedPaths()[0] ?? '';
    return {
      toolId: ERASE_TOOL_ID,
      mode: 'single',
      inputPaths: path ? [path] : [],
      outputDir: this.outputDir(),
      options: { regions: JSON.stringify(this.regions()) },
    };
  }

  private applyRequestOptions(request: JobRequest): void {
    const options = request.options ?? {};
    this.regions.set(parseRegionsOption(options['regions']));
    this.drawDraft.set(null);
  }

  private pointerToNormalized(
    event: PointerEvent,
  ): { x: number; y: number } | null {
    const element = this.previewImage?.nativeElement;
    if (!element) {
      return null;
    }
    const rect = element.getBoundingClientRect();
    if (rect.width <= 0 || rect.height <= 0) {
      return null;
    }

    return {
      x: clamp01((event.clientX - rect.left) / rect.width),
      y: clamp01((event.clientY - rect.top) / rect.height),
    };
  }

  private async refreshPreviewSource(): Promise<void> {
    const path = this.selectedPaths()[0]?.trim() ?? '';
    const generation = (this.previewGeneration += 1);

    this.previewError.set('');
    this.actionMessage.set('');

    if (!path) {
      this.previewLoading.set(false);
      this.previewUrl.set('');
      this.imageWidth.set(0);
      this.imageHeight.set(0);
      return;
    }

    this.previewLoading.set(true);

    const response: ImagePreviewSourceResponse = await this.wailsService
      .getImagePreviewSource(path)
      .catch(() => ({
        success: false,
        message: this.i18n.t('imageErase.canvas.error.preview'),
        error: {
          code: 'EXEC_IO_TRANSIENT',
          detail_code: 'IMAGE_PREVIEW_READ_FAILED',
          message: this.i18n.t('imageErase.canvas.error.preview'),
        },
      }));
    if (generation !== this.previewGeneration) {
      return;
    }

    this.previewLoading.set(false);

    if (!response.success || !response.dataBase64) {
      this.previewUrl.set('');
      this.imageWidth.set(0);
      this.imageHeight.set(0);
      this.previewError.set(
        localizeToolError(
          (key) => this.i18n.t(key),
          describeToolError(
            response.error,
            this.i18n.t('imageErase.canvas.error.preview'),
          ),
        ).description,
      );
      return;
    }

    const mimeType = response.mimeType || 'image/png';
    this.imageWidth.set(response.width ?? 0);
    this.imageHeight.set(response.height ?? 0);
    this.previewUrl.set(`data:${mimeType};base64,${response.dataBase64}`);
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
}
