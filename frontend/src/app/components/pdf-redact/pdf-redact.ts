import {
  ChangeDetectorRef,
  Component,
  ElementRef,
  HostListener,
  OnDestroy,
  OnInit,
  ViewChild,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import {
  LucideDynamicIcon,
  LucideEraser as Eraser,
  LucideFolderOpen as FolderOpen,
  LucideShieldCheck as ShieldCheck,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';

import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';
import { ActivityService } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { PreferencesService } from '../../services/preferences.service';
import {
  FileInfo,
  JobRequest,
  RedactPreviewFile,
  RedactPreviewIssue,
  RedactPreviewOptions,
  RedactPreviewResponse,
  Wails,
} from '../../services/wails';
import {
  fileExtension,
  fileName,
  formatBytes,
  formatCount,
} from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';

const PDF_REDACT_TOOL_ID = 'tool.pdf.redact';
const PDF_REDACT_ROUTE = '/pdf-redact';
const OPTIONS_SCHEMA_VERSION = 1;
const PLAN_DEBOUNCE_MS = 200;
const PREVIEW_DEBOUNCE_MS = 300;
const MAX_INPUTS = 100;
const DISPLAY_MATCHES_LIMIT = 20;

export type RedactOptionsState = {
  terms: string;
  useRegex: boolean;
  regions: string;
  pages: string;
  stripHiddenLayers: boolean;
  removeUnsupportedImages: boolean;
  removeUnsupportedInlineImages: boolean;
};

export interface RedactReportResult {
  inputPath: string;
  outputPath: string;
  pages: number;
  targets: number;
  matched: number;
  glyphsRemoved: number;
  textOpsRewritten: number;
  pathsNeutralized: number;
  shadingsNeutralized: number;
  imagesRemoved: number;
  imagesBlanked: number;
  formsRedacted: number;
  removedAnnotations: number;
  removedAttachments: number;
  removedFormFields: number;
  removedJavaScript: number;
  removedThumbnails: number;
  verified: boolean;
  verificationPassed: boolean;
  secondaryTextCheck: string;
  warnings: string[];
}

interface PreviewRow {
  readonly path: string;
  readonly name: string;
  readonly loading: boolean;
  readonly result: RedactPreviewFile | null;
  readonly error: RedactPreviewIssue | null;
}

type DetailsRecord = Record<string, unknown>;

function defaultRedactOptions(): RedactOptionsState {
  return {
    terms: '',
    useRegex: false,
    regions: '',
    pages: '',
    stripHiddenLayers: false,
    removeUnsupportedImages: false,
    removeUnsupportedInlineImages: false,
  };
}

function normalizeRedactOptions(
  stored: Record<string, unknown>,
): Partial<RedactOptionsState> {
  const result: Partial<RedactOptionsState> = {};
  for (const key of ['terms', 'regions', 'pages'] as const) {
    if (typeof stored[key] === 'string') {
      result[key] = stored[key] as string;
    }
  }
  for (const key of [
    'useRegex',
    'stripHiddenLayers',
    'removeUnsupportedImages',
    'removeUnsupportedInlineImages',
  ] as const) {
    if (typeof stored[key] === 'boolean') {
      result[key] = stored[key] as boolean;
    }
  }
  return result;
}

function splitLines(raw: string): string[] {
  return raw
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line.length > 0);
}

function isRecord(raw: unknown): raw is DetailsRecord {
  return !!raw && typeof raw === 'object' && !Array.isArray(raw);
}

function detailString(raw: unknown): string {
  return typeof raw === 'string' ? raw : '';
}

function detailCount(raw: unknown): number {
  return typeof raw === 'number' && Number.isFinite(raw)
    ? Math.max(0, Math.trunc(raw))
    : 0;
}

function detailBool(raw: unknown): boolean {
  return raw === true;
}

function detailStringList(raw: unknown): string[] {
  if (!Array.isArray(raw)) {
    return [];
  }
  return raw.filter(
    (entry): entry is string =>
      typeof entry === 'string' && entry.trim().length > 0,
  );
}

/**
 * PDF redaction page. The user queues PDFs, enters terms or regexes plus
 * optional page regions, previews matches read-only through RedactionService,
 * confirms the irreversible redaction in a blocking dialog, and reads the
 * verified report counts from the job details.
 */
@Component({
  selector: 'app-pdf-redact',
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
  templateUrl: './pdf-redact.html',
  styleUrl: './pdf-redact.css',
})
export class PdfRedact implements OnInit, OnDestroy {
  private readonly preferences = inject(PreferencesService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  private readonly changeDetector = inject(ChangeDetectorRef);
  readonly i18n = inject(I18nService);

  @ViewChild('confirmDialog') private confirmDialog?: ElementRef<HTMLElement>;
  @ViewChild('confirmCancelButton')
  private confirmCancelButton?: ElementRef<HTMLButtonElement>;

  private readonly settings = createToolOptions<RedactOptionsState>(
    this.preferences,
    {
      toolId: PDF_REDACT_TOOL_ID,
      schemaVersion: OPTIONS_SCHEMA_VERSION,
      defaults: defaultRedactOptions,
      normalize: normalizeRedactOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: PDF_REDACT_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: inject(LastRequestService),
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) => fileExtension(path).toLowerCase() === 'pdf',
    canPlan: () =>
      this.selectedPaths().length > 0 &&
      this.hasTargets() &&
      !this.overLimit(),
    canRun: () => this.canRun(),
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    afterPathsChanged: () => {
      void this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
      this.schedulePreviewRefresh();
    },
    messages: {
      start: 'pdfRedact.error.start',
      planFailed: 'pdfRedact.error.plan',
      waiting: 'pdfRedact.error.waiting',
      inspectFailed: 'pdfRedact.error.inspect',
      statusMissing: 'pdfRedact.error.status',
      cancelFailed: 'pdfRedact.error.cancel',
      openFileFailed: 'pdfRedact.error.openFile',
      revealFailed: 'pdfRedact.error.openFolder',
    },
    notice: {
      rejectedOne: 'pdfRedact.notice.rejectedOne',
      rejectedMany: 'pdfRedact.notice.rejectedMany',
      duplicateOne: 'pdfRedact.notice.duplicateOne',
      duplicateMany: 'pdfRedact.notice.duplicateMany',
      rejectedManyFormat: 'names',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
    },
    onRunAgainAdopted: (request) => {
      this.applyOptionsFromOptions(request.options);
      this.schedulePreviewRefresh();
    },
  });

  readonly eraserIcon = Eraser;
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly acceptAttribute = '.pdf,application/pdf';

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

  readonly options = signal<RedactOptionsState>(defaultRedactOptions());
  readonly previewLoading = signal(false);
  readonly previewError = signal('');
  readonly previewIssue = signal<RedactPreviewIssue | null>(null);
  readonly previewByPath = signal<Record<string, RedactPreviewFile>>({});
  readonly results = signal<RedactReportResult[]>([]);
  readonly confirmOpen = signal(false);

  private previewTimer: ReturnType<typeof setTimeout> | null = null;
  private previewToken = 0;
  private lastAdoptedJob = '';
  private pendingConfirmRun: (() => Promise<void>) | null = null;
  private confirmFocusOrigin: HTMLElement | null = null;

  readonly targetLines = computed(() => splitLines(this.options().terms));
  readonly regionLines = computed(() => splitLines(this.options().regions));
  readonly hasTargets = computed(
    () => this.targetLines().length > 0 || this.regionLines().length > 0,
  );
  readonly textTargetsPresent = computed(() => this.targetLines().length > 0);
  readonly overLimit = computed(
    () => this.selectedPaths().length > MAX_INPUTS,
  );
  readonly planBlocked = computed(() => this.plan()?.success === false);

  readonly previewRows = computed<PreviewRow[]>(() => {
    const paths = this.selectedPaths();
    const map = this.previewByPath();
    const loading = this.previewLoading();
    return paths.map((path) => {
      const result = map[path] ?? null;
      return {
        path,
        name: fileName(path),
        loading: loading && !result,
        result,
        error: result?.error ?? null,
      };
    });
  });

  readonly previewReady = computed(
    () =>
      this.selectedPaths().length > 0 &&
      !this.previewLoading() &&
      this.previewRows().every((row) => !!row.result || !!row.error),
  );

  readonly eligibleCount = computed(() => {
    const requiresTextMatch = this.textTargetsPresent();
    return this.previewRows().filter((row) => {
      if (!row.result || row.result.error) {
        return false;
      }
      return !requiresTextMatch || row.result.matchCount > 0;
    }).length;
  });

  readonly previewErrorCount = computed(
    () => this.previewRows().filter((row) => !!row.error).length,
  );

  readonly previewHasErrors = computed(
    () => this.previewError().length > 0 || this.previewErrorCount() > 0,
  );

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      this.hasTargets() &&
      !this.overLimit() &&
      !this.planBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling() &&
      !this.previewLoading() &&
      this.previewReady() &&
      this.previewError().length === 0 &&
      this.eligibleCount() > 0,
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('pdfRedact.action.busy');
    }
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('pdfRedact.action.idle');
    }
    if (count === 1) {
      return this.i18n.t('pdfRedact.action.one');
    }
    return this.i18n.t('pdfRedact.action.many', { count });
  });

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('pdfRedact.helper.addFiles');
    }
    if (this.overLimit()) {
      return this.i18n.t('pdfRedact.helper.overLimit');
    }
    if (!this.hasTargets()) {
      return this.i18n.t('pdfRedact.helper.targets');
    }
    if (this.previewLoading()) {
      return this.i18n.t('pdfRedact.helper.previewLoading');
    }
    if (this.previewError().length > 0) {
      return this.i18n.t('pdfRedact.helper.previewBlocked');
    }
    if (!this.previewReady()) {
      return this.i18n.t('pdfRedact.helper.previewBlocked');
    }
    if (this.eligibleCount() === 0) {
      return this.textTargetsPresent()
        ? this.i18n.t('pdfRedact.helper.noMatches')
        : this.i18n.t('pdfRedact.helper.noEligible');
    }
    return '';
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() || this.i18n.t('pdfRedact.destination.each'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  constructor() {
    effect(() => {
      const job = this.terminalJob();
      if (!job) {
        this.lastAdoptedJob = '';
        this.results.set([]);
        return;
      }
      if (job.jobId === this.lastAdoptedJob) {
        return;
      }
      this.lastAdoptedJob = job.jobId;
      this.results.set(this.adoptResults(job));
    });
  }

  ngOnInit(): void {
    this.applyOptions(this.settings.restore());
    this.job.takePendingDrop(PDF_REDACT_ROUTE);
    this.job.resume();
    this.schedulePreviewRefresh();
  }

  ngOnDestroy(): void {
    this.clearPreviewTimer();
    this.previewToken += 1;
    this.job.dispose();
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.pdfOne'),
      this.i18n.t('common.pdfMany'),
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
    this.resetPreview();
  }

  removeFile(path: string): void {
    this.job.removeFile(path);
    this.schedulePreviewRefresh();
  }

  onTermsInput(event: Event): void {
    const value = (event.target as HTMLTextAreaElement | null)?.value ?? '';
    this.options.update((options) => ({ ...options, terms: value }));
    this.onOptionsChanged();
  }

  onRegionsInput(event: Event): void {
    const value = (event.target as HTMLTextAreaElement | null)?.value ?? '';
    this.options.update((options) => ({ ...options, regions: value }));
    this.onOptionsChanged();
  }

  onPagesInput(event: Event): void {
    const value = (event.target as HTMLInputElement | null)?.value ?? '';
    this.options.update((options) => ({ ...options, pages: value }));
    this.onOptionsChanged();
  }

  onUseRegexChange(event: Event): void {
    const checked = !!(event.target as HTMLInputElement | null)?.checked;
    this.options.update((options) => ({ ...options, useRegex: checked }));
    this.onOptionsChanged();
  }

  onStripHiddenLayersChange(event: Event): void {
    const checked = !!(event.target as HTMLInputElement | null)?.checked;
    this.options.update((options) => ({
      ...options,
      stripHiddenLayers: checked,
    }));
    this.onOptionsChanged();
  }

  onRemoveUnsupportedImagesChange(event: Event): void {
    const checked = !!(event.target as HTMLInputElement | null)?.checked;
    this.options.update((options) => ({
      ...options,
      removeUnsupportedImages: checked,
    }));
    this.onOptionsChanged();
  }

  onRemoveUnsupportedInlineImagesChange(event: Event): void {
    const checked = !!(event.target as HTMLInputElement | null)?.checked;
    this.options.update((options) => ({
      ...options,
      removeUnsupportedInlineImages: checked,
    }));
    this.onOptionsChanged();
  }

  refreshPreview(): void {
    this.clearPreviewTimer();
    void this.loadPreview();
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
    if (!this.canRun()) {
      return;
    }
    await this.requestIrreversibleRun(() => this.job.run());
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
    await this.requestIrreversibleRun(async () => {
      this.job.replacePaths([...new Set(failed)], { notify: false });
      this.job.clearRunOutcome();
      this.clearPreviewTimer();
      await this.loadPreview();
      const planned = await this.job.refreshPlan();
      if (!planned) {
        return;
      }
      await this.job.run();
    });
  }

  reset(): void {
    this.clearPreviewTimer();
    this.previewToken += 1;
    this.resetPreview();
    this.job.reset();
    this.applyOptions(this.settings.restore());
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.applyOptionsFromOptions(event.request.options);
    this.job.adoptRunAgain(event);
    this.schedulePreviewRefresh();
  }

  previewRowSummary(row: PreviewRow): string {
    if (!row.result) {
      return row.loading
        ? this.i18n.t('pdfRedact.preview.loading')
        : this.i18n.t('pdfRedact.preview.waiting');
    }
    if (row.result.error) {
      return row.result.error.code;
    }
    if (row.result.matchCount === 0) {
      return this.i18n.t('pdfRedact.preview.noMatches');
    }
    const pages =
      row.result.pages.length > 0
        ? row.result.pages.join(', ')
        : '—';
    return this.i18n.t('pdfRedact.preview.fileMatches', {
      count: row.result.matchCount,
      pages,
    });
  }

  previewTargetSummary(result: RedactPreviewFile): string {
    return this.i18n.t('pdfRedact.preview.targets', {
      count: result.targetCount,
    });
  }

  shownMatches(result: RedactPreviewFile) {
    return result.matches.slice(0, DISPLAY_MATCHES_LIMIT);
  }

  hiddenMatchCount(result: RedactPreviewFile): number {
    return Math.max(0, result.matches.length - DISPLAY_MATCHES_LIMIT);
  }

  matchMeta(match: { page: number; target: number }): string {
    return this.i18n.t('pdfRedact.preview.matchMeta', {
      page: match.page,
      target: match.target + 1,
    });
  }

  // Irreversible confirmation dialog.

  cancelConfirm(): void {
    this.closeConfirm();
  }

  async confirmRedact(): Promise<void> {
    if (!this.confirmOpen()) {
      return;
    }
    const submit = this.pendingConfirmRun;
    this.closeConfirm();
    if (submit) {
      await submit();
    }
  }

  onConfirmDialogKeydown(event: KeyboardEvent): void {
    if (event.isComposing) {
      return;
    }
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      this.cancelConfirm();
      return;
    }
    if (event.key === 'Tab') {
      this.trapDialogFocus(event, this.confirmDialog?.nativeElement);
    }
  }

  @HostListener('document:keydown', ['$event'])
  onDocumentKeydown(event: KeyboardEvent): void {
    if (event.defaultPrevented || event.isComposing) {
      return;
    }
    if (!this.confirmOpen()) {
      return;
    }
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      this.cancelConfirm();
      return;
    }
    if (event.key === 'Tab') {
      this.trapDialogFocus(event, this.confirmDialog?.nativeElement);
    }
  }

  private async requestIrreversibleRun(
    submit: () => Promise<void>,
  ): Promise<void> {
    if (this.confirmOpen()) {
      return;
    }
    const active = document.activeElement;
    this.confirmFocusOrigin = active instanceof HTMLElement ? active : null;
    this.pendingConfirmRun = submit;
    this.confirmOpen.set(true);
    this.changeDetector.detectChanges();
    this.confirmCancelButton?.nativeElement.focus();
  }

  private closeConfirm(): void {
    if (!this.confirmOpen()) {
      return;
    }
    this.confirmOpen.set(false);
    this.pendingConfirmRun = null;
    const origin = this.confirmFocusOrigin;
    this.confirmFocusOrigin = null;
    this.changeDetector.detectChanges();
    origin?.focus();
  }

  private trapDialogFocus(
    event: KeyboardEvent,
    dialog: HTMLElement | undefined,
  ): void {
    if (!dialog) {
      return;
    }
    const focusable = Array.from(
      dialog.querySelectorAll<HTMLElement>(
        'button:not([disabled]), input:not([disabled]), [tabindex]:not([tabindex="-1"])',
      ),
    ).filter((element) => element.offsetParent !== null);
    if (focusable.length === 0) {
      return;
    }
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    const active = document.activeElement;
    if (event.shiftKey && active === first) {
      event.preventDefault();
      last.focus();
      return;
    }
    if (!event.shiftKey && active === last) {
      event.preventDefault();
      first.focus();
    }
  }

  private onOptionsChanged(): void {
    this.actionMessage.set('');
    if (!this.hasTargets()) {
      this.job.clearPlan();
      this.resetPreview();
      return;
    }
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
    this.schedulePreviewRefresh();
  }

  private schedulePreviewRefresh(): void {
    this.clearPreviewTimer();
    this.previewToken += 1;
    if (this.selectedPaths().length === 0 || !this.hasTargets() || this.overLimit()) {
      this.previewLoading.set(false);
      this.previewByPath.set({});
      this.previewError.set('');
      this.previewIssue.set(null);
      return;
    }
    // Block running while the debounced preview is pending so the gate never
    // relies on matches from previous targets.
    this.previewLoading.set(true);
    this.previewTimer = setTimeout(() => {
      this.previewTimer = null;
      void this.loadPreview();
    }, PREVIEW_DEBOUNCE_MS);
  }

  private clearPreviewTimer(): void {
    if (this.previewTimer) {
      clearTimeout(this.previewTimer);
      this.previewTimer = null;
    }
  }

  private resetPreview(): void {
    this.previewToken += 1;
    this.previewLoading.set(false);
    this.previewError.set('');
    this.previewIssue.set(null);
    this.previewByPath.set({});
  }

  private async loadPreview(): Promise<void> {
    const paths = this.selectedPaths()
      .map((path) => path.trim())
      .filter((path) => path.length > 0);
    if (paths.length === 0 || !this.hasTargets()) {
      this.resetPreview();
      return;
    }
    const token = (this.previewToken += 1);
    this.previewLoading.set(true);
    this.previewError.set('');
    this.previewIssue.set(null);

    const response: RedactPreviewResponse = await this.wailsService
      .previewRedaction(paths, this.buildPreviewOptions())
      .catch(() => ({
        success: false,
        message: this.i18n.t('pdfRedact.error.preview'),
        results: [],
        error: {
          code: 'PDF_REDACT_FAILED',
          message: this.i18n.t('pdfRedact.error.preview'),
        },
      }));
    if (token !== this.previewToken) {
      return;
    }
    this.previewLoading.set(false);

    if (!response.success) {
      const issue = response.error ?? {
        code: 'PDF_REDACT_FAILED',
        message: response.message || this.i18n.t('pdfRedact.error.preview'),
      };
      this.previewByPath.set({});
      this.previewIssue.set(issue);
      this.previewError.set(issue.message);
      return;
    }

    const map: Record<string, RedactPreviewFile> = {};
    const rawResults = Array.isArray(response.results) ? response.results : [];
    rawResults.forEach((raw, index) => {
      const path = (typeof raw.path === 'string' && raw.path) || paths[index] || '';
      if (!path) {
        return;
      }
      map[path] = {
        ...raw,
        path,
        name: raw.name || fileName(path),
        matches: Array.isArray(raw.matches) ? raw.matches : [],
        pages: Array.isArray(raw.pages) ? raw.pages : [],
        warnings: Array.isArray(raw.warnings) ? raw.warnings : [],
        error: raw.error ?? null,
      };
    });
    this.previewByPath.set(map);
  }

  private buildPreviewOptions(): RedactPreviewOptions {
    const options = this.options();
    return {
      terms: options.terms,
      useRegex: options.useRegex,
      regions: options.regions,
      pages: options.pages,
      stripHiddenLayers: options.stripHiddenLayers,
      removeUnsupportedImages: options.removeUnsupportedImages,
      removeUnsupportedInlineImages: options.removeUnsupportedInlineImages,
    };
  }

  private currentOptions(): RedactOptionsState {
    return { ...this.options() };
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    return {
      toolId: PDF_REDACT_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir(),
      options: { ...this.currentOptions() },
    };
  }

  private applyOptions(options: Record<string, unknown>): void {
    this.options.set({
      ...defaultRedactOptions(),
      ...normalizeRedactOptions(options),
    });
  }

  private applyOptionsFromOptions(options: Record<string, unknown>): void {
    if (!options || typeof options !== 'object') {
      return;
    }
    this.applyOptions(options);
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }
    if (typeof info.pageCount === 'number' && info.pageCount > 0) {
      parts.push(
        formatCount(
          info.pageCount,
          this.i18n.t('common.pageOne'),
          this.i18n.t('common.pageMany'),
        ),
      );
    }
    return parts.join(' · ');
  }

  secondaryCheckLabel(check: string): string {
    switch (check) {
      case 'passed':
        return this.i18n.t('pdfRedact.results.secondary.passed');
      case 'skipped':
        return this.i18n.t('pdfRedact.results.secondary.skipped');
      case 'warning':
        return this.i18n.t('pdfRedact.results.secondary.warning');
      case 'failed':
        return this.i18n.t('pdfRedact.results.secondary.failed');
      default:
        return this.i18n.t('pdfRedact.results.secondary.notApplicable');
    }
  }

  private adoptResults(job: {
    items?: Array<{
      success?: boolean;
      inputPath?: string;
      outputPath?: string;
      details?: DetailsRecord | null;
    }> | null;
  }): RedactReportResult[] {
    const adopted: RedactReportResult[] = [];
    for (const item of job.items ?? []) {
      if (!item.success || !isRecord(item.details)) {
        continue;
      }
      const details = item.details;
      const verification = isRecord(details['verification'])
        ? details['verification']
        : {};
      adopted.push({
        inputPath: item.inputPath ?? '',
        outputPath:
          detailString(details['outputPath']) || item.outputPath || '',
        pages: detailCount(details['pages']),
        targets: detailCount(details['targets']),
        matched: detailCount(details['matched']),
        glyphsRemoved: detailCount(details['glyphsRemoved']),
        textOpsRewritten: detailCount(details['textOpsRewritten']),
        pathsNeutralized: detailCount(details['pathsNeutralized']),
        shadingsNeutralized: detailCount(details['shadingsNeutralized']),
        imagesRemoved: detailCount(details['imagesRemoved']),
        imagesBlanked: detailCount(details['imagesBlanked']),
        formsRedacted: detailCount(details['formsRedacted']),
        removedAnnotations: detailCount(details['removedAnnotations']),
        removedAttachments: detailCount(details['removedAttachments']),
        removedFormFields: detailCount(details['removedFormFields']),
        removedJavaScript: detailCount(details['removedJavaScript']),
        removedThumbnails: detailCount(details['removedThumbnails']),
        verified: detailBool(details['verified']),
        verificationPassed: detailBool(verification['passed']),
        secondaryTextCheck:
          detailString(details['secondaryTextCheck']) || 'not-applicable',
        warnings: detailStringList(details['warnings']),
      });
    }
    return adopted;
  }
}
