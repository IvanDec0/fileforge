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

const ENCRYPT_TOOL_ID = 'tool.files.encrypt';
const ENCRYPT_ROUTE = '/file-encrypt';

export type EncryptMode = 'passphrase' | 'recipient';

const MODES: readonly EncryptMode[] = ['passphrase', 'recipient'];

const MODE_LABELS: Record<EncryptMode, TranslationKey> = {
  passphrase: 'fileEncrypt.mode.passphrase.label',
  recipient: 'fileEncrypt.mode.recipient.label',
};

const MODE_HINTS: Record<EncryptMode, TranslationKey> = {
  passphrase: 'fileEncrypt.mode.passphrase.hint',
  recipient: 'fileEncrypt.mode.recipient.hint',
};

/**
 * Encrypt files with age to <name>.age.
 *
 * Passwords live in signals only: the tool is non-remembered, the password is
 * never included in the plan or the last-request snapshot, and it is cleared
 * from the page after a run starts.
 */
@Component({
  selector: 'app-file-encrypt',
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
  templateUrl: './file-encrypt.html',
  styleUrl: './file-encrypt.css',
})
export class FileEncrypt implements OnDestroy, OnInit {
  private readonly lastRequests = inject(LastRequestService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly job: ToolRunController = new ToolRunController({
    toolId: ENCRYPT_TOOL_ID,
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
      start: 'fileEncrypt.error.start',
      planFailed: 'fileEncrypt.error.plan',
      waiting: 'fileEncrypt.status.waiting',
      inspectFailed: 'fileEncrypt.error.inspect',
      statusMissing: 'fileEncrypt.error.status',
      cancelFailed: 'fileEncrypt.error.cancel',
      openFileFailed: 'fileEncrypt.error.openFile',
      revealFailed: 'fileEncrypt.error.openFolder',
    },
    notice: {
      rejectedOne: 'fileEncrypt.notice.rejectedOne',
      rejectedMany: 'fileEncrypt.notice.rejectedMany',
      duplicateOne: 'fileEncrypt.notice.duplicateOne',
      duplicateMany: 'fileEncrypt.notice.duplicateMany',
      rejectedManyFormat: 'count',
    },
  });

  readonly lockIcon = LockKeyhole;
  readonly shieldIcon = ShieldCheck;
  readonly alertIcon = TriangleAlert;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;

  readonly modes = MODES;

  readonly mode = signal<EncryptMode>('passphrase');
  readonly password = signal('');
  readonly confirmPassword = signal('');
  readonly recipient = signal('');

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

  readonly passwordsMatch = computed(
    () =>
      this.password().length === 0 ||
      this.password() === this.confirmPassword(),
  );

  readonly formReady = computed(() => {
    if (this.mode() === 'passphrase') {
      return (
        this.password().length > 0 &&
        this.password() === this.confirmPassword()
      );
    }
    return this.recipient().trim().length > 0;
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
      return this.i18n.t('fileEncrypt.action.busy');
    }
    if (this.planLoading()) {
      return this.i18n.t('fileEncrypt.action.planning');
    }
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('fileEncrypt.action.idle');
    }
    if (count === 1) {
      return this.i18n.t('fileEncrypt.action.one');
    }

    return this.i18n.t('fileEncrypt.action.many', { count });
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('fileEncrypt.destination.original'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly planTitle = computed(() => this.i18n.t('fileEncrypt.plan.title'));
  readonly planSub = computed(() => this.i18n.t('fileEncrypt.plan.sub'));

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('fileEncrypt.helper.addFile');
    }
    if (this.mode() === 'passphrase') {
      if (this.password().length === 0) {
        return this.i18n.t('fileEncrypt.helper.passwordRequired');
      }
      if (!this.passwordsMatch()) {
        return this.i18n.t('fileEncrypt.helper.passwordMismatch');
      }
      return '';
    }
    if (this.recipient().trim().length === 0) {
      return this.i18n.t('fileEncrypt.helper.recipientRequired');
    }

    return '';
  });

  ngOnInit(): void {
    this.job.takePendingDrop(ENCRYPT_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  modeLabel(mode: EncryptMode): string {
    return this.i18n.t(MODE_LABELS[mode]);
  }

  modeHint(mode: EncryptMode): string {
    return this.i18n.t(MODE_HINTS[mode]);
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.fileOne'),
      this.i18n.t('common.fileMany'),
    );
  }

  selectMode(mode: EncryptMode): void {
    if (this.mode() === mode) {
      return;
    }
    this.mode.set(mode);
    this.actionMessage.set('');
    // Drop the secret or key that belongs to the other mode.
    if (mode === 'recipient') {
      this.password.set('');
      this.confirmPassword.set('');
    } else {
      this.recipient.set('');
    }
    void this.job.refreshPlan();
  }

  onPassword(event: Event): void {
    this.password.set((event.target as HTMLInputElement | null)?.value ?? '');
    this.actionMessage.set('');
    this.job.schedulePlanRefresh(150);
  }

  onConfirmPassword(event: Event): void {
    this.confirmPassword.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.actionMessage.set('');
    this.job.schedulePlanRefresh(150);
  }

  onRecipient(event: Event): void {
    this.recipient.set((event.target as HTMLInputElement | null)?.value ?? '');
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
    // The request already copied the values; nothing keeps them in the page.
    this.password.set('');
    this.confirmPassword.set('');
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
    this.confirmPassword.set('');
    this.job.clearPlan();
  }

  reset(): void {
    this.job.reset();
    this.password.set('');
    this.confirmPassword.set('');
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.password.set('');
    this.confirmPassword.set('');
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
      options['recipient'] = this.recipient().trim();
    }

    return {
      toolId: ENCRYPT_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir().trim(),
      options,
    };
  }
}
