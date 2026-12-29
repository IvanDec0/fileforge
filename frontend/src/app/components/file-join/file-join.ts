import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
} from '@angular/core';
import {
  LucideCombine as Combine,
  LucideFolderOpen as FolderOpen,
  LucideDynamicIcon,
  LucideShieldCheck as ShieldCheck,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';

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

const JOIN_TOOL_ID = 'tool.files.join';
const JOIN_ROUTE = '/file-join';

const PART_FILE_PATTERN = /\.part\d+$/i;

/**
 * Join numbered .partNNN parts into one file.
 *
 * The user picks any part; the backend discovers siblings from .part001 and
 * validates the optional manifest. Planning, running and results use the
 * shared ToolRunController.
 */
@Component({
  selector: 'app-file-join',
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
  templateUrl: './file-join.html',
  styleUrl: './file-join.css',
})
export class FileJoin implements OnDestroy, OnInit {
  private readonly lastRequests = inject(LastRequestService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly job: ToolRunController = new ToolRunController({
    toolId: JOIN_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: this.lastRequests,
    initialOutputDir: '',
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) => PART_FILE_PATTERN.test(path.trim()),
    canPlan: () => this.selectedPaths().length === 1,
    canRun: () => this.canRun(),
    loadThumbnails: false,
    fileDialog: 'single',
    describeFileInfo: (info) => this.describeFileInfo(info),
    messages: {
      start: 'fileJoin.error.start',
      planFailed: 'fileJoin.error.plan',
      waiting: 'fileJoin.status.waiting',
      inspectFailed: 'fileJoin.error.inspect',
      statusMissing: 'fileJoin.error.status',
      cancelFailed: 'fileJoin.error.cancel',
      openFileFailed: 'fileJoin.error.openFile',
      revealFailed: 'fileJoin.error.openFolder',
    },
    notice: {
      rejectedOne: 'fileJoin.notice.rejectedOne',
      rejectedMany: 'fileJoin.notice.rejectedMany',
      duplicateOne: 'fileJoin.notice.duplicateOne',
      duplicateMany: 'fileJoin.notice.duplicateMany',
      rejectedManyFormat: 'count',
    },
  });

  readonly joinIcon = Combine;
  readonly shieldIcon = ShieldCheck;
  readonly alertIcon = TriangleAlert;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;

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

  readonly canRun = computed(
    () =>
      this.selectedPaths().length === 1 &&
      this.plan()?.success === true &&
      !this.planLoading() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly planBlocked = computed(() => this.plan()?.success === false);

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('fileJoin.action.busy');
    }
    if (this.planLoading()) {
      return this.i18n.t('fileJoin.action.planning');
    }
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('fileJoin.action.idle');
    }

    return this.i18n.t('fileJoin.action.one');
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() || this.i18n.t('fileJoin.destination.default'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly planTitle = computed(() => this.i18n.t('fileJoin.plan.title'));
  readonly planSub = computed(() => this.i18n.t('fileJoin.plan.sub'));

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('fileJoin.helper.addFile');
    }
    if (this.selectedPaths().length > 1) {
      return this.i18n.t('fileJoin.helper.oneFile');
    }

    return '';
  });

  ngOnInit(): void {
    this.job.takePendingDrop(JOIN_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.fileOne'),
      this.i18n.t('common.fileMany'),
    );
  }

  onPathsSelected(paths: string[]): void {
    this.job.onPathsSelected(paths);
  }

  async chooseFiles(): Promise<void> {
    const path = (await this.wailsService.openFileDialog()).trim();
    if (path) {
      this.job.onPathsSelected([path]);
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
    this.job.replacePaths([...new Set(failed)].slice(0, 1), { notify: false });
    this.job.clearRunOutcome();
    await this.job.refreshPlan();
  }

  reset(): void {
    this.job.reset();
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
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

    return {
      toolId: JOIN_TOOL_ID,
      mode: 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir().trim(),
      options: {},
    };
  }
}
