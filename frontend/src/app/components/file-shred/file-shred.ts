import {
  Component,
  ElementRef,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import {
  LucideFolderOpen as FolderOpen,
  LucideDynamicIcon,
  LucideShieldCheck as ShieldCheck,
  LucideTrash2 as Trash2,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';

import type { TranslationKey } from '../../i18n';
import { ActivityService } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { FileInfo, JobRequest, Wails } from '../../services/wails';
import { fileName, formatBytes, formatCount } from '../../utils/format';
import { ToolRunController } from '../../utils/tool-run-controller';
import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';

const SHRED_TOOL_ID = 'tool.files.shred';
const SHRED_ROUTE = '/file-shred';

export type ShredPasses = 1 | 2 | 3;

interface ShredRow {
  key: string;
  path: string;
  name: string;
  sizeBytes: number;
  sizeLabel: string;
  problem: string;
  problemCode: string;
}

const PASS_OPTIONS: readonly ShredPasses[] = [1, 2, 3];

const PASS_LABELS: Record<ShredPasses, TranslationKey> = {
  1: 'fileShred.passes.one',
  2: 'fileShred.passes.two',
  3: 'fileShred.passes.three',
};

const PROBLEM_KEYS: Readonly<Record<string, TranslationKey>> = {
  FILES_SHRED_INPUT_REQUIRED: 'fileShred.problem.inputRequired',
  FILES_SHRED_INPUT_NOT_FOUND: 'fileShred.problem.inputNotFound',
  FILES_SHRED_DUPLICATE_INPUT: 'fileShred.problem.duplicateInput',
  FILES_SHRED_SYMLINK_REFUSED: 'fileShred.problem.symlinkRefused',
  FILES_SHRED_DIRECTORY_REFUSED: 'fileShred.problem.directoryRefused',
  FILES_SHRED_NOT_REGULAR: 'fileShred.problem.notRegular',
  FILES_SHRED_OPTION_INVALID: 'fileShred.problem.optionInvalid',
  FILES_SHRED_PASSES_INVALID: 'fileShred.problem.passesInvalid',
  FILES_SHRED_PLAN_STALE: 'fileShred.problem.planStale',
  FILES_SHRED_PLAN_MISMATCH: 'fileShred.problem.planMismatch',
  FILES_SHRED_CONFIRM_REQUIRED: 'fileShred.problem.confirmRequired',
  FILES_SHRED_SOURCE_CHANGED: 'fileShred.problem.sourceChanged',
};

function stringValue(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function numberValue(value: unknown): number {
  return typeof value === 'number' && Number.isFinite(value) ? value : 0;
}

function shredRowsFromPlan(
  effective: Record<string, unknown> | undefined,
): ShredRow[] {
  const raw = effective?.['shreds'];
  if (!Array.isArray(raw)) {
    return [];
  }
  const rows: ShredRow[] = [];
  for (const [index, item] of raw.entries()) {
    if (!item || typeof item !== 'object') {
      continue;
    }
    const record = item as Record<string, unknown>;
    const path = stringValue(record['path']);
    if (!path) {
      continue;
    }
    const sizeBytes = numberValue(record['sizeBytes']);
    rows.push({
      key: `${index}:${path}`,
      path,
      name: stringValue(record['name']) || fileName(path),
      sizeBytes,
      sizeLabel: formatBytes(sizeBytes),
      problem: stringValue(record['problem']),
      problemCode: stringValue(record['problemCode']),
    });
  }

  return rows;
}

/**
 * Overwrite and remove regular files in place.
 *
 * The plan preview is read-only. Running is gated twice: the page opens a
 * blocking confirmation, and the request only carries `confirm: true` with the
 * confirmation hash from the preview after the user accepts.
 */
@Component({
  selector: 'app-file-shred',
  standalone: true,
  imports: [
    LucideDynamicIcon,
    OpenWindowAction,
    FileDrop,
    FileQueue,
    ResultCard,
    JobCard,
  ],
  templateUrl: './file-shred.html',
  styleUrl: './file-shred.css',
})
export class FileShred implements OnDestroy, OnInit {
  private readonly lastRequests = inject(LastRequestService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly confirmDialog =
    viewChild<ElementRef<HTMLElement>>('confirmDialog');

  private readonly job: ToolRunController = new ToolRunController({
    toolId: SHRED_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: this.lastRequests,
    initialOutputDir: '',
    buildRequest: () => this.buildRequest(),
    acceptsPath: () => true,
    canPlan: () => this.selectedPaths().length > 0,
    canRun: () => this.canRun(),
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    messages: {
      start: 'fileShred.error.start',
      planFailed: 'fileShred.error.plan',
      waiting: 'fileShred.status.waiting',
      inspectFailed: 'fileShred.error.inspect',
      statusMissing: 'fileShred.error.status',
      cancelFailed: 'fileShred.error.cancel',
      openFileFailed: 'fileShred.error.openFile',
      revealFailed: 'fileShred.error.openFolder',
    },
    notice: {
      rejectedOne: 'fileShred.notice.rejectedOne',
      rejectedMany: 'fileShred.notice.rejectedMany',
      duplicateOne: 'fileShred.notice.duplicateOne',
      duplicateMany: 'fileShred.notice.duplicateMany',
      rejectedManyFormat: 'count',
    },
  });

  readonly shieldIcon = ShieldCheck;
  readonly trashIcon = Trash2;
  readonly alertIcon = TriangleAlert;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;

  readonly passOptions = PASS_OPTIONS;

  readonly passes = signal<ShredPasses>(1);
  readonly confirmOpen = signal(false);
  private readonly confirmRequested = signal(false);

  readonly selectedPaths = this.job.selectedPaths;
  readonly fileItems = this.job.fileItems;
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

  readonly rows = computed<ShredRow[]>(() =>
    shredRowsFromPlan(this.plan()?.effectiveOptions),
  );

  readonly problemCount = computed(
    () => this.rows().filter((row) => row.problem !== '').length,
  );

  readonly blocked = computed(
    () => this.plan()?.success === false || this.problemCount() > 0,
  );

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      this.plan()?.success === true &&
      !this.blocked() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('fileShred.action.busy');
    }
    if (this.planLoading()) {
      return this.i18n.t('fileShred.action.planning');
    }
    const count = this.rows().length;
    if (count === 0) {
      return this.i18n.t('fileShred.action.idle');
    }
    if (count === 1) {
      return this.i18n.t('fileShred.action.one');
    }

    return this.i18n.t('fileShred.action.many', { count });
  });

  readonly fileCountLabel = computed(() =>
    formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.fileOne'),
      this.i18n.t('common.fileMany'),
    ),
  );

  readonly plannedLabel = computed(() =>
    formatCount(
      this.rows().length,
      this.i18n.t('common.fileOne'),
      this.i18n.t('common.fileMany'),
    ),
  );

  readonly confirmBody = computed(() =>
    this.i18n.t('fileShred.confirm.body', { files: this.plannedLabel() }),
  );

  readonly confirmRunLabel = computed(() =>
    this.i18n.t('fileShred.confirm.run', { files: this.plannedLabel() }),
  );

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('fileShred.helper.addFile');
    }
    if (this.planLoading()) {
      return this.i18n.t('fileShred.helper.planning');
    }
    if (this.blocked()) {
      return this.i18n.t('fileShred.helper.blocked');
    }

    return '';
  });

  ngOnInit(): void {
    this.job.takePendingDrop(SHRED_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  passLabel(value: ShredPasses): string {
    return this.i18n.t(PASS_LABELS[value]);
  }

  problemText(row: ShredRow): string {
    const key = PROBLEM_KEYS[row.problemCode];
    return key ? this.i18n.t(key) : row.problem;
  }

  onPathsSelected(paths: string[]): void {
    this.confirmOpen.set(false);
    this.job.onPathsSelected(paths);
  }

  async chooseFiles(): Promise<void> {
    const paths = await this.wailsService.openMultipleFilesDialog();
    if (paths.length > 0) {
      this.job.onPathsSelected(paths);
    }
  }

  clear(): void {
    this.confirmOpen.set(false);
    this.job.clear();
  }

  removeFile(path: string): void {
    this.confirmOpen.set(false);
    this.job.removeFile(path);
  }

  selectPasses(passes: ShredPasses): void {
    if (this.passes() === passes) {
      return;
    }
    this.passes.set(passes);
    this.confirmOpen.set(false);
    this.actionMessage.set('');
    this.job.schedulePlanRefresh(150);
  }

  requestRun(): void {
    if (!this.canRun()) {
      return;
    }
    this.confirmOpen.set(true);
    queueMicrotask(() => this.confirmDialog()?.nativeElement.focus());
  }

  cancelConfirm(): void {
    this.confirmOpen.set(false);
  }

  async confirmRun(): Promise<void> {
    if (!this.canRun()) {
      this.confirmOpen.set(false);
      return;
    }
    this.confirmOpen.set(false);
    this.confirmRequested.set(true);
    try {
      await this.job.run();
    } finally {
      this.confirmRequested.set(false);
      this.confirmOpen.set(false);
    }
  }

  async onOpen(path: string): Promise<void> {
    await this.job.openPath(path);
  }

  async onReveal(path: string): Promise<void> {
    await this.job.revealPath(path);
  }

  async cancel(): Promise<void> {
    await this.job.cancel();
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
    if (planned) {
      this.requestRun();
    }
  }

  reset(): void {
    this.confirmOpen.set(false);
    this.confirmRequested.set(false);
    this.job.reset();
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.confirmOpen.set(false);
    this.job.adoptRunAgain(event);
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

  private planHash(): string {
    const plan = this.job.plan();
    if (!plan || plan.success !== true) {
      return '';
    }
    const hash = plan.effectiveOptions?.['confirmPlan'];
    return typeof hash === 'string' ? hash : '';
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    const confirmed = this.confirmRequested();
    const options: Record<string, unknown> = {
      passes: this.passes(),
      confirmPlan: confirmed ? this.planHash() : '',
    };
    if (confirmed) {
      options['confirm'] = true;
    }

    return {
      toolId: SHRED_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: '',
      options,
    };
  }
}
