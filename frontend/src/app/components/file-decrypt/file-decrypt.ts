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
  LucideLockKeyhole as LockKeyhole,
  LucideDynamicIcon,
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

const DECRYPT_TOOL_ID = 'tool.files.decrypt';
const DECRYPT_ROUTE = '/file-decrypt';

export type DecryptMode = 'passphrase' | 'identity';

const MODES: readonly DecryptMode[] = ['passphrase', 'identity'];

const MODE_LABELS: Record<DecryptMode, TranslationKey> = {
  passphrase: 'fileDecrypt.mode.passphrase.label',
  identity: 'fileDecrypt.mode.identity.label',
};

const MODE_HINTS: Record<DecryptMode, TranslationKey> = {
  passphrase: 'fileDecrypt.mode.passphrase.hint',
  identity: 'fileDecrypt.mode.identity.hint',
};

/**
 * Decrypt age files with a passphrase or a local identity file path.
 *
 * Passwords and identity contents live in the request only: the tool is
 * non-remembered, the identity file is read during execution, and the password
 * is cleared from the page after a run starts.
 */
@Component({
  selector: 'app-file-decrypt',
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
  templateUrl: './file-decrypt.html',
  styleUrl: './file-decrypt.css',
})
export class FileDecrypt implements OnDestroy, OnInit {
  private readonly lastRequests = inject(LastRequestService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly job: ToolRunController = new ToolRunController({
    toolId: DECRYPT_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: this.lastRequests,
    initialOutputDir: '',
    buildRequest: () => this.buildRequest(),
    acceptsPath: () => true,
    canPlan: () => this.selectedPaths().length > 0 && this.formReady(),
    canRun: () => this.canRun(),
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    messages: {
      start: 'fileDecrypt.error.start',
      planFailed: 'fileDecrypt.error.plan',
      waiting: 'fileDecrypt.status.waiting',
      inspectFailed: 'fileDecrypt.error.inspect',
      statusMissing: 'fileDecrypt.error.status',
      cancelFailed: 'fileDecrypt.error.cancel',
      openFileFailed: 'fileDecrypt.error.openFile',
      revealFailed: 'fileDecrypt.error.openFolder',
    },
    notice: {
      rejectedOne: 'fileDecrypt.notice.rejectedOne',
      rejectedMany: 'fileDecrypt.notice.rejectedMany',
      duplicateOne: 'fileDecrypt.notice.duplicateOne',
      duplicateMany: 'fileDecrypt.notice.duplicateMany',
      rejectedManyFormat: 'count',
    },
  });

  readonly lockIcon = LockKeyhole;
  readonly shieldIcon = ShieldCheck;
  readonly alertIcon = TriangleAlert;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;

  readonly modes = MODES;

  readonly mode = signal<DecryptMode>('passphrase');
  readonly password = signal('');
  readonly identityPath = signal('');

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
  readonly activeJobId = this.job.activeJobId;

  readonly notice = this.job.notice;
  readonly actionMessage = this.job.actionMessage;
  readonly terminalJob = this.job.terminalJob;
  readonly showProgress = this.job.showProgress;
  readonly jobErrorCopy = this.job.jobErrorCopy;

  readonly verification = this.job.verification;
  readonly verificationLoading = this.job.verificationLoading;
  readonly verificationUnavailable = this.job.verificationUnavailable;

  readonly formReady = computed(() => {
    if (this.mode() === 'passphrase') {
      return this.password().length > 0;
    }
    return this.identityPath().trim().length > 0;
  });

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      this.formReady() &&
      this.plan()?.success === true &&
      !this.planLoading() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly planBlocked = computed(() => this.plan()?.success === false);

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('fileDecrypt.action.busy');
    }
    if (this.planLoading()) {
      return this.i18n.t('fileDecrypt.action.planning');
    }
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('fileDecrypt.action.idle');
    }
    if (count === 1) {
      return this.i18n.t('fileDecrypt.action.one');
    }

    return this.i18n.t('fileDecrypt.action.many', { count });
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('fileDecrypt.destination.original'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly planTitle = computed(() => this.i18n.t('fileDecrypt.plan.title'));
  readonly planSub = computed(() => this.i18n.t('fileDecrypt.plan.sub'));

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('fileDecrypt.helper.addFile');
    }
    if (this.mode() === 'passphrase' && this.password().length === 0) {
      return this.i18n.t('fileDecrypt.helper.passwordRequired');
    }
    if (this.mode() === 'identity' && this.identityPath().trim().length === 0) {
      return this.i18n.t('fileDecrypt.helper.identityRequired');
    }

    return '';
  });

  ngOnInit(): void {
    this.job.takePendingDrop(DECRYPT_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  modeLabel(mode: DecryptMode): string {
    return this.i18n.t(MODE_LABELS[mode]);
  }

  modeHint(mode: DecryptMode): string {
    return this.i18n.t(MODE_HINTS[mode]);
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.fileOne'),
      this.i18n.t('common.fileMany'),
    );
  }

  selectMode(mode: DecryptMode): void {
    if (this.mode() === mode) {
      return;
    }
    this.mode.set(mode);
    this.actionMessage.set('');
    if (mode === 'identity') {
      this.password.set('');
    } else {
      this.identityPath.set('');
    }
    void this.job.refreshPlan();
  }

  onPassword(event: Event): void {
    this.password.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.actionMessage.set('');
    this.job.schedulePlanRefresh(150);
  }

  onIdentityPath(event: Event): void {
    this.identityPath.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.actionMessage.set('');
    this.job.schedulePlanRefresh(150);
  }

  async chooseIdentityFile(): Promise<void> {
    const path = (await this.wailsService.openFileDialog()).trim();
    if (!path) {
      return;
    }
    this.identityPath.set(path);
    this.actionMessage.set('');
    await this.job.refreshPlan();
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
    this.password.set('');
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
    this.password.set('');
    await this.job.refreshPlan();
  }

  reset(): void {
    this.job.reset();
    this.password.set('');
    this.identityPath.set('');
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.password.set('');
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

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    const options: Record<string, unknown> = { mode: this.mode() };
    if (this.mode() === 'passphrase') {
      options['password'] = this.password();
    } else {
      options['identityPath'] = this.identityPath().trim();
    }

    return {
      toolId: DECRYPT_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir().trim(),
      options,
    };
  }
}
