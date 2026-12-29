import {
  ChangeDetectionStrategy,
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  LucideFolderOpen as FolderOpen,
  LucidePlus as Plus,
  LucideShieldCheck as ShieldCheck,
  LucideTrash2 as Trash2,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
  LucideDynamicIcon,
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
import {
  FileInfo,
  JobRequest,
  VideoStreamInfoResponse,
  Wails,
} from '../../services/wails';
import {
  fileExtension,
  formatBytes,
  formatCount,
  formatDuration,
} from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';

const VIDEO_REMUX_TOOL_ID = 'tool.video.remux';
const VIDEO_REMUX_ROUTE = '/video-remux';
const OPTIONS_SCHEMA_VERSION = 1;
const PLAN_DEBOUNCE_MS = 200;
const MAX_SUBTITLE_FILES = 16;

const SUPPORTED_VIDEO_EXTENSIONS = new Set(['mp4', 'mov', 'mkv', 'webm']);
const CONTAINERS = ['same', 'mkv', 'mp4'] as const;
const TRACK_GROUPS = ['video', 'audio', 'subtitle', 'attachment'] as const;
const SELECTABLE_STREAM_TYPES = new Set<string>(TRACK_GROUPS);

type RemuxContainer = (typeof CONTAINERS)[number];
type TrackGroup = (typeof TRACK_GROUPS)[number];
type ProbeState = 'idle' | 'loading' | 'ready' | 'error';

interface RemuxTrackRow {
  index: number;
  codecType: TrackGroup;
  codecName: string;
  profile: string;
  language: string;
  originalLanguage: string;
  title: string;
  originalTitle: string;
  isDefault: boolean;
  forced: boolean;
  attachedPic: boolean;
  channels: number;
  width: number;
  height: number;
  durationSeconds: number;
  keep: boolean;
}

interface SubtitleRow {
  id: number;
  path: string;
  language: string;
  title: string;
}

type RemuxOptions = {
  container: RemuxContainer;
};

export interface RemuxResultSummary {
  tone: 'success' | 'warning';
  text: string;
  warnings: string[];
}

function defaultOptions(): RemuxOptions {
  return { container: 'same' };
}

function isContainer(value: unknown): value is RemuxContainer {
  return (
    typeof value === 'string' &&
    (CONTAINERS as readonly string[]).includes(value)
  );
}

function normalizeOptions(
  stored: Record<string, unknown>,
): Partial<RemuxOptions> {
  const result: Partial<RemuxOptions> = {};
  if (isContainer(stored['container'])) {
    result.container = stored['container'];
  }
  return result;
}

/**
 * Video remux page: inspect streams, select or drop tracks, edit language and
 * title tags, add external subtitles and switch container without re-encoding
 * video or audio.
 */
@Component({
  selector: 'app-video-remux',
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
  templateUrl: './video-remux.html',
  styleUrl: './video-remux.css',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class VideoRemux implements OnDestroy, OnInit {
  private readonly dropIntake = inject(DropIntakeService);
  private readonly preferences = inject(PreferencesService);
  readonly i18n = inject(I18nService);
  private readonly wailsService = inject(Wails);

  private readonly settings = createToolOptions(this.preferences, {
    toolId: VIDEO_REMUX_TOOL_ID,
    schemaVersion: OPTIONS_SCHEMA_VERSION,
    defaults: defaultOptions,
    normalize: normalizeOptions,
  });

  private readonly job: ToolRunController = new ToolRunController({
    toolId: VIDEO_REMUX_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: inject(LastRequestService),
    initialOutputDir: this.preferences.defaultOutputDir(),
    fileDialog: 'single',
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) =>
      SUPPORTED_VIDEO_EXTENSIONS.has(fileExtension(path).toLowerCase()),
    canPlan: () => this.canPlan(),
    canRun: () => this.canRun(),
    alwaysRefreshPlanBeforeRun: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    noticeText: (rejected) =>
      rejected.length > 0
        ? { tone: 'warning', text: this.rejectionNotice(rejected) }
        : null,
    afterPathsChanged: (_previous, paths) => this.onSourceChanged(paths),
    messages: {
      start: 'videoRemux.error.start',
      planFailed: 'videoRemux.error.plan',
      waiting: 'videoRemux.status.waiting',
      inspectFailed: 'videoRemux.error.inspect',
      statusMissing: 'videoRemux.error.status',
      cancelFailed: 'videoRemux.error.cancel',
      openFileFailed: 'videoRemux.error.openFile',
      revealFailed: 'videoRemux.error.openFolder',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
    },
    onRunAgainAdopted: (request) => {
      const container = request.options['container'];
      if (isContainer(container)) {
        this.container.set(container);
      }
      const path = request.inputPaths[0]?.trim();
      if (path) {
        void this.ensureProbe(path);
      }
    },
  });

  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;
  readonly addIcon = Plus;
  readonly removeIcon = Trash2;

  readonly containers = CONTAINERS;
  readonly maxSubtitleFiles = MAX_SUBTITLE_FILES;

  readonly accept =
    '.mp4,.mov,.mkv,.webm,video/mp4,video/quicktime,video/x-matroska,video/webm';

  private readonly probeCache = new Map<string, VideoStreamInfoResponse>();
  private probeToken = 0;
  private nextSubtitleId = 1;

  readonly container = signal<RemuxContainer>('same');
  readonly probeState = signal<ProbeState>('idle');
  readonly probeError = signal('');
  readonly probeResponse = signal<VideoStreamInfoResponse | null>(null);
  readonly tracks = signal<RemuxTrackRow[]>([]);
  readonly subtitleRows = signal<SubtitleRow[]>([]);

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

  readonly sourceExtension = computed(() =>
    fileExtension(this.selectedPaths()[0] ?? '').toLowerCase(),
  );

  readonly resolvedFamily = computed<'mp4' | 'mkv' | 'webm'>(() => {
    const container = this.container();
    if (container === 'mkv') {
      return 'mkv';
    }
    if (container === 'mp4') {
      return 'mp4';
    }
    if (this.sourceExtension() === 'mkv') {
      return 'mkv';
    }
    if (this.sourceExtension() === 'webm') {
      return 'webm';
    }
    return 'mp4';
  });

  readonly attachmentsSupported = computed(
    () => this.resolvedFamily() === 'mkv',
  );

  readonly groupedTracks = computed(() => {
    const rows = this.tracks();
    return TRACK_GROUPS.map((id) => ({
      id,
      rows: rows.filter((row) => row.codecType === id),
    })).filter((group) => group.rows.length > 0);
  });

  readonly videoError = computed(() => {
    if (this.probeState() !== 'ready') {
      return '';
    }
    const rows = this.tracks();
    const mainVideo = rows.filter(
      (row) => row.codecType === 'video' && !row.attachedPic,
    );
    if (mainVideo.length === 0) {
      return this.i18n.t('videoRemux.tracks.error.noVideo');
    }
    if (!mainVideo.some((row) => row.keep)) {
      return this.i18n.t('videoRemux.tracks.error.keepVideo');
    }
    return '';
  });

  readonly canRun = computed(
    () =>
      this.selectedPaths().length === 1 &&
      this.probeState() === 'ready' &&
      this.videoError() === '' &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('videoRemux.action.busy');
    }
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('videoRemux.action.idle');
    }
    return this.i18n.t('videoRemux.action.one');
  });

  readonly outputBadge = computed(() => {
    switch (this.container()) {
      case 'mkv':
        return this.i18n.t('videoRemux.badge.mkv');
      case 'mp4':
        return this.i18n.t('videoRemux.badge.mp4');
      default:
        return this.i18n.t('videoRemux.badge.same');
    }
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('videoRemux.output.destinationEach'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly actionHelper = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('videoRemux.action.helper.addOne');
    }
    if (this.probeState() === 'loading') {
      return this.i18n.t('videoRemux.helper.probing');
    }
    return this.videoError();
  });

  readonly resultSummary = computed<RemuxResultSummary | null>(() => {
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
        this.i18n.t('videoRemux.result.done'),
      warnings,
    };
  });

  readonly subtitleLimitReached = computed(
    () => this.subtitleRows().length >= MAX_SUBTITLE_FILES,
  );

  ngOnInit(): void {
    this.applyOptions(this.settings.restore());
    this.job.takePendingDrop(VIDEO_REMUX_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  groupLabel(group: TrackGroup): string {
    return this.i18n.t(`videoRemux.tracks.group.${group}`);
  }

  isAttachment(row: RemuxTrackRow): boolean {
    return row.codecType === 'attachment';
  }

  trackDetails(row: RemuxTrackRow): string {
    const parts: string[] = [];
    if (row.profile) {
      parts.push(row.profile);
    }
    if (row.codecType === 'video' && row.width > 0 && row.height > 0) {
      parts.push(`${row.width}×${row.height}`);
    }
    if (row.codecType === 'audio' && row.channels > 0) {
      parts.push(
        this.i18n.t('videoRemux.tracks.channels', { count: row.channels }),
      );
    }
    if (row.durationSeconds > 0) {
      parts.push(formatDuration(row.durationSeconds));
    }
    return parts.join(' · ');
  }

  containerLabel(container: RemuxContainer): string {
    return this.i18n.t(`videoRemux.container.${container}`);
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.videoOne'),
      this.i18n.t('common.videoMany'),
    );
  }

  onPathsSelected(paths: string[]): void {
    const incoming = (Array.isArray(paths) ? paths : [])
      .map((path) => path.trim())
      .filter((path) => path.length > 0);
    if (incoming.length === 0) {
      return;
    }
    const accepted = incoming.filter((path) =>
      SUPPORTED_VIDEO_EXTENSIONS.has(fileExtension(path).toLowerCase()),
    );
    const rejected = incoming.filter((path) => !accepted.includes(path));
    this.job.notice.set(
      rejected.length > 0
        ? { tone: 'warning', text: this.rejectionNotice(rejected) }
        : null,
    );
    const selected = accepted[accepted.length - 1];
    if (!selected) {
      return;
    }
    this.job.replacePaths([selected]);
  }

  async chooseFiles(): Promise<void> {
    const path = (await this.wailsService.openFileDialog()).trim();
    if (path) {
      this.onPathsSelected([path]);
    }
  }

  clear(): void {
    this.job.clear();
  }

  removeFile(path: string): void {
    this.job.removeFile(path);
  }

  async retryProbe(): Promise<void> {
    const path = this.selectedPaths()[0]?.trim();
    if (!path) {
      return;
    }
    this.onSourceChanged([path]);
  }

  onTrackKeepChange(index: number, event: Event): void {
    const checked = !!(event.target as HTMLInputElement | null)?.checked;
    const row = this.tracks().find((candidate) => candidate.index === index);
    if (!row) {
      return;
    }
    if (row.codecType === 'attachment' && !this.attachmentsSupported()) {
      return;
    }
    this.tracks.update((rows) =>
      rows.map((candidate) =>
        candidate.index === index ? { ...candidate, keep: checked } : candidate,
      ),
    );
    this.actionMessage.set('');
    this.schedulePlanForOptions();
  }

  onTrackLanguageInput(index: number, event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.tracks.update((rows) =>
      rows.map((candidate) =>
        candidate.index === index
          ? { ...candidate, language: value }
          : candidate,
      ),
    );
    this.actionMessage.set('');
    this.schedulePlanForOptions();
  }

  onTrackTitleInput(index: number, event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.tracks.update((rows) =>
      rows.map((candidate) =>
        candidate.index === index ? { ...candidate, title: value } : candidate,
      ),
    );
    this.actionMessage.set('');
    this.schedulePlanForOptions();
  }

  onContainerChange(event: Event): void {
    const value = (event.target as HTMLSelectElement | null)?.value ?? '';
    if (!isContainer(value)) {
      return;
    }
    this.container.set(value);
    this.actionMessage.set('');
    this.schedulePlanForOptions();
  }

  addSubtitleRow(): void {
    if (this.subtitleLimitReached()) {
      return;
    }
    const id = this.nextSubtitleId++;
    this.subtitleRows.update((rows) => [
      ...rows,
      { id, path: '', language: '', title: '' },
    ]);
  }

  removeSubtitleRow(id: number): void {
    this.subtitleRows.update((rows) =>
      rows.filter((row) => row.id !== id),
    );
    this.actionMessage.set('');
    this.schedulePlanForOptions();
  }

  onSubtitleInput(
    id: number,
    field: 'path' | 'language' | 'title',
    event: Event,
  ): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.subtitleRows.update((rows) =>
      rows.map((row) =>
        row.id === id ? { ...row, [field]: value } : row,
      ),
    );
    this.actionMessage.set('');
    this.schedulePlanForOptions();
  }

  async browseSubtitle(id: number): Promise<void> {
    const path = (await this.wailsService.openFileDialog()).trim();
    if (!path) {
      return;
    }
    this.subtitleRows.update((rows) =>
      rows.map((row) => (row.id === id ? { ...row, path } : row)),
    );
    this.actionMessage.set('');
    this.schedulePlanForOptions();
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

    this.job.replacePaths([failed[0]], { notify: false });
    this.job.clearRunOutcome();
    const ready = await this.ensureProbe(failed[0]);
    if (!ready) {
      return;
    }

    const planned = await this.job.refreshPlan();
    if (!planned) {
      return;
    }

    await this.job.run();
  }

  reset(): void {
    this.job.reset();
    this.probeToken += 1;
    this.probeState.set('idle');
    this.probeResponse.set(null);
    this.probeError.set('');
    this.tracks.set([]);
    this.subtitleRows.set([]);
  }

  private applyOptions(options: Record<string, unknown>): void {
    const restored = normalizeOptions(options);
    this.container.set(restored.container ?? 'same');
  }

  private currentOptions(): RemuxOptions {
    return { container: this.container() };
  }

  private canPlan(): boolean {
    return (
      this.selectedPaths().length === 1 &&
      this.probeState() === 'ready' &&
      this.videoError() === ''
    );
  }

  private toolBlocked(): boolean {
    return this.videoError() !== '';
  }

  private schedulePlanForOptions(): void {
    if (this.toolBlocked()) {
      this.job.clearPlan();
      return;
    }
    if (this.selectedPaths().length !== 1 || this.probeState() !== 'ready') {
      this.job.clearPlan();
      return;
    }
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  private onSourceChanged(paths: readonly string[]): void {
    const path = paths.length === 1 ? paths[0].trim() : '';
    this.probeToken += 1;
    const token = this.probeToken;
    if (!path) {
      this.probeState.set('idle');
      this.probeResponse.set(null);
      this.probeError.set('');
      this.tracks.set([]);
      this.job.clearPlan();
      return;
    }

    const cached = this.probeCache.get(path);
    if (cached) {
      this.applyProbe(cached);
      void this.job.refreshPlan();
      return;
    }

    this.probeState.set('loading');
    this.probeResponse.set(null);
    this.probeError.set('');
    this.tracks.set([]);
    void this.fetchProbe(path, token).then((ready) => {
      if (ready) {
        void this.job.refreshPlan();
      }
    });
  }

  private async ensureProbe(path: string): Promise<boolean> {
    const trimmed = path.trim();
    if (!trimmed) {
      return false;
    }
    const cached = this.probeCache.get(trimmed);
    if (cached) {
      this.probeToken += 1;
      this.applyProbe(cached);
      return true;
    }
    this.probeToken += 1;
    const token = this.probeToken;
    this.probeState.set('loading');
    this.probeResponse.set(null);
    this.probeError.set('');
    this.tracks.set([]);
    return this.fetchProbe(trimmed, token);
  }

  private async fetchProbe(path: string, token: number): Promise<boolean> {
    const response = await this.wailsService
      .probeVideoStreams(path)
      .catch(() => null);
    if (token !== this.probeToken || !this.selectedPaths().includes(path)) {
      return false;
    }
    if (!response || !response.success) {
      this.probeState.set('error');
      this.probeResponse.set(null);
      this.tracks.set([]);
      this.probeError.set(
        response?.message?.trim() || this.i18n.t('videoRemux.probe.error'),
      );
      this.job.clearPlan();
      return false;
    }
    this.probeCache.set(path, response);
    this.applyProbe(response);
    return true;
  }

  private applyProbe(response: VideoStreamInfoResponse): void {
    this.probeResponse.set(response);
    this.probeState.set('ready');
    this.probeError.set('');
    const rows: RemuxTrackRow[] = [];
    for (const stream of response.streams) {
      if (!SELECTABLE_STREAM_TYPES.has(stream.codecType)) {
        continue;
      }
      const language = (stream.language ?? '').trim();
      const title = (stream.title ?? '').trim();
      rows.push({
        index: stream.index,
        codecType: stream.codecType as TrackGroup,
        codecName: stream.codecName,
        profile: stream.profile ?? '',
        language,
        originalLanguage: language,
        title,
        originalTitle: title,
        isDefault: stream.default,
        forced: stream.forced,
        attachedPic: stream.attachedPic,
        channels: stream.channels,
        width: stream.width,
        height: stream.height,
        durationSeconds: stream.durationSeconds,
        keep: true,
      });
    }
    this.tracks.set(rows);
  }

  private buildTracksPayload(): Array<Record<string, unknown>> {
    const attachmentsAllowed = this.attachmentsSupported();
    return this.tracks().map((row) => {
      const keep =
        row.codecType === 'attachment' && !attachmentsAllowed
          ? false
          : row.keep;
      const entry: Record<string, unknown> = {
        index: row.index,
        keep,
      };
      if (row.codecType !== 'attachment') {
        const language = row.language.trim();
        const title = row.title.trim();
        if (language !== row.originalLanguage) {
          entry['language'] = language;
        }
        if (title !== row.originalTitle) {
          entry['title'] = title;
        }
      }
      return entry;
    });
  }

  private buildSubtitlesPayload(): Array<Record<string, string>> {
    const payload: Array<Record<string, string>> = [];
    for (const row of this.subtitleRows()) {
      const path = row.path.trim();
      if (!path) {
        continue;
      }
      const entry: Record<string, string> = { path };
      const language = row.language.trim();
      const title = row.title.trim();
      if (language) {
        entry['language'] = language;
      }
      if (title) {
        entry['title'] = title;
      }
      payload.push(entry);
    }
    return payload;
  }

  private buildOptions(): Record<string, unknown> {
    return {
      container: this.container(),
      tracks: JSON.stringify(this.buildTracksPayload()),
      addSubtitles: JSON.stringify(this.buildSubtitlesPayload()),
    };
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    return {
      toolId: VIDEO_REMUX_TOOL_ID,
      mode: 'single',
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
        ? this.i18n.t('videoRemux.notice.filesOne')
        : this.i18n.t('videoRemux.notice.filesMany', { count });
    let extensionsCopy: string;
    if (extensions.length === 1) {
      extensionsCopy = this.i18n.t('videoRemux.notice.extensionOne', {
        extension: extensions[0],
      });
    } else {
      const head = extensions.slice(0, -1).join(', ');
      extensionsCopy = this.i18n.t('videoRemux.notice.extensionsMany', {
        head,
        tail: extensions[extensions.length - 1],
      });
    }
    return `${filesCopy} ${extensionsCopy}`;
  }
}
