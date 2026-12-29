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
  LucideScissors as Scissors,
  LucideShieldCheck as ShieldCheck,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';

import type { TranslationKey } from '../../i18n';
import { ActivityService } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { FileInfo, JobRequest, Wails } from '../../services/wails';
import { formatBytes, formatCount } from '../../utils/format';
import { ToolRunController } from '../../utils/tool-run-controller';
import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';

const SPLIT_TOOL_ID = 'tool.files.split';
const SPLIT_ROUTE = '/file-split';

/** Matches the backend limits so the page never asks for a plan it refuses. */
const MAX_INPUTS = 100;
const MIN_PART_SIZE_BYTES = 1024;
const MAX_PART_SIZE_BYTES = 8 * 1024 * 1024 * 1024;
const KB = 1024;
const MB = 1024 * 1024;

export type PartSizeUnit = 'KB' | 'MB';

const UNITS: readonly PartSizeUnit[] = ['KB', 'MB'];

/**
 * Split regular files into numbered .partNNN pieces plus a SHA-256 manifest.
 *
 * The part size field accepts KB or MB and is converted to bytes in the
 * request. Planning, running, progress and results come from the shared
 * ToolRunController.
 */
@Component({
  selector: 'app-file-split',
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
  templateUrl: './file-split.html',
  styleUrl: './file-split.css',
})
export class FileSplit implements OnDestroy, OnInit {
  private readonly lastRequests = inject(LastRequestService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  readonly inspectedSizes = signal<Record<string, number>>({});

  private readonly job: ToolRunController = new ToolRunController({
    toolId: SPLIT_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: this.lastRequests,
    initialOutputDir: '',
    buildRequest: () => this.buildRequest(),
    acceptsPath: () => true,
    canPlan: () =>
      this.selectedPaths().length > 0 &&
      !this.overLimit() &&
      this.partSizeErrorKey() === '',
    canRun: () => this.canRun(),
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    onFilesInspected: (infos) => this.rememberSizes(infos),
    messages: {
      start: 'fileSplit.error.start',
      planFailed: 'fileSplit.error.plan',
      waiting: 'fileSplit.status.waiting',
      inspectFailed: 'fileSplit.error.inspect',
      statusMissing: 'fileSplit.error.status',
      cancelFailed: 'fileSplit.error.cancel',
      openFileFailed: 'fileSplit.error.openFile',
      revealFailed: 'fileSplit.error.openFolder',
    },
    notice: {
      rejectedOne: 'fileSplit.notice.rejectedOne',
      rejectedMany: 'fileSplit.notice.rejectedMany',
      duplicateOne: 'fileSplit.notice.duplicateOne',
      duplicateMany: 'fileSplit.notice.duplicateMany',
      rejectedManyFormat: 'count',
    },
  });

  readonly splitIcon = Scissors;
  readonly shieldIcon = ShieldCheck;
  readonly alertIcon = TriangleAlert;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;

  readonly units = UNITS;

  readonly partSizeInput = signal('16');
  readonly partSizeUnit = signal<PartSizeUnit>('MB');

  readonly selectedPaths = this.job.selectedPaths;
  readonly fileItems = this.job.fileItems;
  readonly outputDir = this.job.outputDir;

  readonly plan = this.job.plan;
  readonly planError = this.job.planError;
  readonly planLoading = this.job.planLoading;

  readonly jobResult = this.job.jobResult;
  readonly outputInfos = this.job.outputInfos;

  readonly isSubmitting = this.job.isSubmitting;
  readonly isPolling = this.job.isPolling;

  readonly notice = this.job.notice;
  readonly actionMessage = this.job.actionMessage;
  readonly terminalJob = this.job.terminalJob;
  readonly showProgress = this.job.showProgress;
  readonly jobErrorCopy = this.job.jobErrorCopy;

  readonly verification = this.job.verification;
  readonly verificationLoading = this.job.verificationLoading;
  readonly verificationUnavailable = this.job.verificationUnavailable;

  readonly overLimit = computed(
    () => this.selectedPaths().length > MAX_INPUTS,
  );

  readonly partSizeErrorKey = computed<TranslationKey | ''>(() => {
    const raw = this.parsePartSizeValue();
    if (raw === null) {
      return 'fileSplit.partSize.invalid';
    }
    const bytes = raw * this.unitFactor();
    if (bytes < MIN_PART_SIZE_BYTES) {
      return 'fileSplit.partSize.tooSmall';
    }
    if (bytes > MAX_PART_SIZE_BYTES) {
      return 'fileSplit.partSize.tooLarge';
    }

    return '';
  });

  readonly partSizeBytes = computed(() => {
    if (this.partSizeErrorKey() !== '') {
      return 0;
    }
    const raw = this.parsePartSizeValue();

    return raw === null ? 0 : Math.round(raw * this.unitFactor());
  });

  readonly approximateParts = computed<number | null>(() => {
    const bytes = this.partSizeBytes();
    if (bytes <= 0) {
      return null;
    }
    const paths = this.selectedPaths();
    if (paths.length === 0) {
      return null;
    }
    const sizes = this.inspectedSizes();
    let total = 0;
    for (const path of paths) {
      const size = sizes[path];
      if (typeof size !== 'number' || !Number.isFinite(size) || size < 0) {
        return null;
      }
      total += Math.max(1, Math.ceil(size / bytes));
    }

    return total;
  });

  readonly approximatePartsLabel = computed(() => {
    const count = this.approximateParts();
    if (count === null) {
      return '';
    }

    return this.i18n.t('fileSplit.partSize.approximate', { count });
  });

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      !this.overLimit() &&
      this.partSizeErrorKey() === '' &&
      this.plan()?.success === true &&
      !this.planLoading() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly planBlocked = computed(() => this.plan()?.success === false);

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('fileSplit.action.busy');
    }
    if (this.planLoading()) {
      return this.i18n.t('fileSplit.action.planning');
    }
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('fileSplit.action.idle');
    }
    if (count === 1) {
      return this.i18n.t('fileSplit.action.one');
    }

    return this.i18n.t('fileSplit.action.many', { count });
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('fileSplit.destination.default'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly planTitle = computed(() => this.i18n.t('fileSplit.plan.title'));
  readonly planSub = computed(() => this.i18n.t('fileSplit.plan.sub'));

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('fileSplit.helper.addFile');
    }
    if (this.overLimit()) {
      return this.i18n.t('fileSplit.helper.overLimit');
    }
    if (this.partSizeErrorKey() !== '') {
      return this.i18n.t('fileSplit.helper.invalidPartSize');
    }

    return '';
  });

  ngOnInit(): void {
    this.job.takePendingDrop(SPLIT_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  partSizeErrorText(): string {
    const key = this.partSizeErrorKey();
    return key ? this.i18n.t(key) : '';
  }

  unitLabel(unit: PartSizeUnit): string {
    return this.i18n.t(
      unit === 'KB' ? 'fileSplit.partSize.unit.KB' : 'fileSplit.partSize.unit.MB',
    );
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.fileOne'),
      this.i18n.t('common.fileMany'),
    );
  }

  onPartSizeInput(event: Event): void {
    this.partSizeInput.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.actionMessage.set('');
    this.job.schedulePlanRefresh(150);
  }

  onPartSizeUnit(event: Event): void {
    const value = (event.target as HTMLSelectElement | null)?.value;
    if (value !== 'KB' && value !== 'MB') {
      return;
    }
    this.partSizeUnit.set(value);
    this.actionMessage.set('');
    this.job.schedulePlanRefresh(150);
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
    await this.job.refreshPlan();
  }

  reset(): void {
    this.job.reset();
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.job.adoptRunAgain(event);
  }

  private parsePartSizeValue(): number | null {
    const raw = this.partSizeInput().trim().replace(',', '.');
    if (raw === '') {
      return null;
    }
    const value = Number(raw);
    if (!Number.isFinite(value) || value <= 0) {
      return null;
    }

    return value;
  }

  private unitFactor(): number {
    return this.partSizeUnit() === 'MB' ? MB : KB;
  }

  private rememberSizes(infos: FileInfo[]): void {
    const sizes: Record<string, number> = {};
    for (const info of infos) {
      if (
        info.path &&
        typeof info.sizeBytes === 'number' &&
        Number.isFinite(info.sizeBytes) &&
        info.sizeBytes >= 0
      ) {
        sizes[info.path] = info.sizeBytes;
      }
    }
    this.inspectedSizes.set(sizes);
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }
    if (info.kind && info.kind !== 'other') {
      parts.push(info.kind);
    }

    return parts.join(' · ');
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();

    return {
      toolId: SPLIT_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir().trim(),
      options: {
        partSizeBytes: this.partSizeBytes(),
      },
    };
  }
}
