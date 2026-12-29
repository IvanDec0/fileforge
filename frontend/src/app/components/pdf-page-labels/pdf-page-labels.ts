import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  effect,
  inject,
  signal,
} from '@angular/core';
import {
  LucideDynamicIcon,
  LucideFolderOpen as FolderOpen,
  LucideListOrdered as ListOrdered,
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
import { FileInfo, JobRequest, Wails } from '../../services/wails';
import {
  fileExtension,
  fileName,
  formatBytes,
  formatCount,
} from '../../utils/format';
import { createToolOptions } from '../../utils/tool-options';
import { ToolRunController } from '../../utils/tool-run-controller';

const PDF_PAGE_LABELS_TOOL_ID = 'tool.pdf.page_labels';
const PDF_PAGE_LABELS_ROUTE = '/pdf-page-labels';
const OPTIONS_SCHEMA_VERSION = 1;
const PLAN_DEBOUNCE_MS = 200;
const MAX_RANGES = 100;

export type PageLabelsMode = 'set' | 'clear';
export type PageLabelStyle = '' | 'D' | 'R' | 'r' | 'A' | 'a';
export type PageLabelRowField =
  | 'startPage'
  | 'style'
  | 'prefix'
  | 'startNumber';

export interface PageLabelRow {
  id: number;
  startPage: string;
  style: PageLabelStyle;
  prefix: string;
  startNumber: string;
}

export interface PageLabelStoredRow {
  startPage: string;
  style: PageLabelStyle;
  prefix: string;
  startNumber: string;
}

export type PageLabelsOptionsState = {
  mode: PageLabelsMode;
  rows: PageLabelStoredRow[];
};

export interface PageLabelsAppliedRange {
  startPage: number;
  style: string;
  prefix: string;
  startNumber: number;
}

export interface PageLabelsResult {
  inputPath: string;
  outputPath: string;
  mode: PageLabelsMode;
  pageCount: number;
  rangeCount: number;
  ranges: PageLabelsAppliedRange[];
}

export const PAGE_LABEL_STYLES: readonly PageLabelStyle[] = [
  '',
  'D',
  'R',
  'r',
  'A',
  'a',
];

type DetailsRecord = Record<string, unknown>;
type RowIssue =
  | ''
  | 'empty'
  | 'startPage'
  | 'outOfBounds'
  | 'styleOrPrefix'
  | 'startNumber'
  | 'order';

function isPageLabelStyle(value: unknown): value is PageLabelStyle {
  return (
    typeof value === 'string' &&
    (PAGE_LABEL_STYLES as readonly string[]).includes(value)
  );
}

function isMode(value: unknown): value is PageLabelsMode {
  return value === 'set' || value === 'clear';
}

function parseWholeNumber(raw: string): number | null {
  const trimmed = raw.trim();
  if (!/^\d+$/.test(trimmed)) {
    return null;
  }
  const value = Number(trimmed);
  return Number.isFinite(value) ? value : null;
}

function isRecord(raw: unknown): raw is DetailsRecord {
  return !!raw && typeof raw === 'object' && !Array.isArray(raw);
}

function detailString(raw: unknown): string {
  return typeof raw === 'string' ? raw : '';
}

function detailNumber(raw: unknown, fallback = 0): number {
  return typeof raw === 'number' && Number.isFinite(raw) ? raw : fallback;
}

function detailCount(raw: unknown): number {
  return Math.max(0, Math.trunc(detailNumber(raw, 0)));
}

function numberLikeString(raw: unknown): string {
  if (typeof raw === 'string') {
    return raw;
  }
  if (typeof raw === 'number' && Number.isFinite(raw)) {
    return String(raw);
  }
  return '';
}

function defaultPageLabelsOptions(): PageLabelsOptionsState {
  return {
    mode: 'set',
    rows: [{ startPage: '1', style: 'D', prefix: '', startNumber: '1' }],
  };
}

function normalizeStoredRow(raw: unknown): PageLabelStoredRow | null {
  if (!isRecord(raw)) {
    return null;
  }
  const style = isPageLabelStyle(raw['style']) ? raw['style'] : 'D';
  return {
    startPage: numberLikeString(raw['startPage']),
    style,
    prefix: typeof raw['prefix'] === 'string' ? raw['prefix'] : '',
    startNumber: numberLikeString(raw['startNumber']),
  };
}

function normalizePageLabelsOptions(
  stored: Record<string, unknown>,
): Partial<PageLabelsOptionsState> {
  const result: Partial<PageLabelsOptionsState> = {};
  if (isMode(stored['mode'])) {
    result.mode = stored['mode'];
  }
  if (Array.isArray(stored['rows'])) {
    const rows = stored['rows']
      .map((entry) => normalizeStoredRow(entry))
      .filter((entry): entry is PageLabelStoredRow => entry !== null);
    if (rows.length > 0) {
      result.rows = rows;
    }
  }
  return result;
}

function coerceAppliedRange(raw: unknown): PageLabelsAppliedRange | null {
  if (!isRecord(raw)) {
    return null;
  }
  return {
    startPage: detailCount(raw['startPage']),
    style: detailString(raw['style']),
    prefix: detailString(raw['prefix']),
    startNumber: detailCount(raw['startNumber']),
  };
}

/**
 * PDF page labels page. It sets or clears the catalog /PageLabels number tree
 * with a range builder, runs the shared plan/run controller and reads the
 * verified applied ranges from job details.
 */
@Component({
  selector: 'app-pdf-page-labels',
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
  templateUrl: './pdf-page-labels.html',
  styleUrls: ['./pdf-page-labels.css', '../pdf-page-ops/pdf-page-ops.css'],
})
export class PdfPageLabels implements OnInit, OnDestroy {
  private readonly preferences = inject(PreferencesService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private nextRowKey = 1;

  private readonly settings = createToolOptions<PageLabelsOptionsState>(
    this.preferences,
    {
      toolId: PDF_PAGE_LABELS_TOOL_ID,
      schemaVersion: OPTIONS_SCHEMA_VERSION,
      defaults: defaultPageLabelsOptions,
      normalize: normalizePageLabelsOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: PDF_PAGE_LABELS_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: inject(LastRequestService),
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) => fileExtension(path).toLowerCase() === 'pdf',
    canPlan: () =>
      this.selectedPaths().length === 1 && !this.optionsBlocked(),
    canRun: () => this.canRun(),
    loadThumbnails: false,
    fileDialog: 'single',
    describeFileInfo: (info) => this.describeFileInfo(info),
    onFilesInspected: (infos) => this.onFilesInspected(infos),
    messages: {
      start: 'pdfPageLabels.error.start',
      planFailed: 'pdfPageLabels.error.plan',
      waiting: 'pdfPageLabels.status.waiting',
      inspectFailed: 'pdfPageLabels.error.inspect',
      statusMissing: 'pdfPageLabels.error.status',
      cancelFailed: 'pdfPageLabels.error.cancel',
      openFileFailed: 'pdfPageLabels.error.openFile',
      revealFailed: 'pdfPageLabels.error.openFolder',
    },
    notice: {
      rejectedOne: 'pdfPageLabels.notice.rejectedOne',
      rejectedMany: 'pdfPageLabels.notice.rejectedMany',
      duplicateOne: 'pdfPageLabels.notice.duplicateOne',
      duplicateMany: 'pdfPageLabels.notice.duplicateMany',
      rejectedManyFormat: 'names',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptionsState());
    },
    onRunAgainAdopted: (request) => {
      this.applyOptionsFromOptions(request.options);
    },
  });

  readonly listIcon = ListOrdered;
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly acceptAttribute = '.pdf,application/pdf';
  readonly modes: readonly PageLabelsMode[] = ['set', 'clear'];
  readonly styles = PAGE_LABEL_STYLES;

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

  readonly mode = signal<PageLabelsMode>('set');
  readonly rows = signal<PageLabelRow[]>([]);
  readonly inspectedPageCount = signal<number | null>(null);
  readonly results = signal<PageLabelsResult[]>([]);

  readonly rowsIssue = computed<RowIssue>(() => {
    if (this.mode() === 'clear') {
      return '';
    }
    const rows = this.rows();
    if (rows.length === 0) {
      return 'empty';
    }
    const pageCount = this.inspectedPageCount();
    let previousStart = 0;
    for (const row of rows) {
      const start = parseWholeNumber(row.startPage);
      if (start === null || start < 1) {
        return 'startPage';
      }
      if (pageCount !== null && start > pageCount) {
        return 'outOfBounds';
      }
      if (start <= previousStart) {
        return 'order';
      }
      previousStart = start;
      if (row.style === '' && row.prefix === '') {
        return 'styleOrPrefix';
      }
      const startNumber = row.startNumber.trim();
      if (startNumber !== '' && parseWholeNumber(startNumber) === null) {
        return 'startNumber';
      }
    }
    return '';
  });

  readonly optionsBlocked = computed(() => this.rowsIssue() !== '');

  readonly canRun = computed(
    () =>
      this.selectedPaths().length === 1 &&
      !this.optionsBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('pdfPageLabels.action.busy');
    }
    return this.i18n.t('pdfPageLabels.action.label');
  });

  readonly rowsError = computed(() => {
    const issue = this.rowsIssue();
    switch (issue) {
      case 'empty':
        return this.i18n.t('pdfPageLabels.error.empty');
      case 'startPage':
        return this.i18n.t('pdfPageLabels.error.startPage');
      case 'outOfBounds':
        return this.i18n.t('pdfPageLabels.error.startPageBounds', {
          count: this.inspectedPageCount() ?? 0,
        });
      case 'styleOrPrefix':
        return this.i18n.t('pdfPageLabels.error.styleOrPrefix');
      case 'startNumber':
        return this.i18n.t('pdfPageLabels.error.startNumber');
      case 'order':
        return this.i18n.t('pdfPageLabels.error.order');
      default:
        return '';
    }
  });

  readonly actionHelper = computed(() => {
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('pdfPageLabels.helper.addOne');
    }
    if (count > 1) {
      return this.i18n.t('pdfPageLabels.helper.tooMany');
    }
    if (this.optionsBlocked()) {
      return this.rowsError();
    }
    return '';
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() ||
      this.i18n.t('pdfPageLabels.destination.default'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly outputBadge = computed(() => {
    if (this.mode() === 'clear') {
      return this.i18n.t('pdfPageLabels.badge.clear');
    }
    return this.i18n.t('pdfPageLabels.badge.set', {
      count: this.rows().length,
    });
  });

  private lastAdoptedJob = '';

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
    this.job.takePendingDrop(PDF_PAGE_LABELS_ROUTE);
    this.job.resume();
  }

  ngOnDestroy(): void {
    this.job.dispose();
  }

  fileCountLabel(): string {
    return formatCount(
      this.selectedPaths().length,
      this.i18n.t('common.pdfOne'),
      this.i18n.t('common.pdfMany'),
    );
  }

  modeLabel(mode: PageLabelsMode): string {
    return this.i18n.t(`pdfPageLabels.mode.${mode}`);
  }

  modeHelp(mode: PageLabelsMode): string {
    return this.i18n.t(`pdfPageLabels.mode.help.${mode}`);
  }

  styleLabel(style: string): string {
    switch (style) {
      case 'D':
        return this.i18n.t('pdfPageLabels.style.D');
      case 'R':
        return this.i18n.t('pdfPageLabels.style.R');
      case 'r':
        return this.i18n.t('pdfPageLabels.style.r');
      case 'A':
        return this.i18n.t('pdfPageLabels.style.A');
      case 'a':
        return this.i18n.t('pdfPageLabels.style.a');
      default:
        return this.i18n.t('pdfPageLabels.style.empty');
    }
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

  selectMode(mode: PageLabelsMode): void {
    if (this.mode() === mode) {
      return;
    }
    this.mode.set(mode);
    if (mode === 'set' && this.rows().length === 0) {
      this.rows.set([this.createRow()]);
    }
    this.onOptionsChanged();
  }

  addRow(): void {
    const rows = this.rows();
    if (rows.length >= MAX_RANGES) {
      return;
    }
    const last = rows[rows.length - 1];
    const lastStart = last ? parseWholeNumber(last.startPage) : null;
    const nextStart =
      lastStart !== null ? String(lastStart + 1) : String(rows.length + 1);
    this.rows.set([...rows, this.createRow(nextStart, 'D', '', '1')]);
    this.onOptionsChanged();
  }

  removeRow(id: number): void {
    this.rows.set(this.rows().filter((row) => row.id !== id));
    this.onOptionsChanged();
  }

  updateRow(id: number, field: PageLabelRowField, value: string): void {
    this.rows.set(
      this.rows().map((row) => {
        if (row.id !== id) {
          return row;
        }
        if (field === 'style') {
          return {
            ...row,
            style: isPageLabelStyle(value) ? value : row.style,
          };
        }
        return { ...row, [field]: value };
      }),
    );
    this.onOptionsChanged();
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

  useOriginalFolder(): void {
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

  async retry(): Promise<void> {
    if (!this.canRun()) {
      return;
    }
    this.job.clearRunOutcome();
    const planned = await this.job.refreshPlan();
    if (!planned) {
      return;
    }
    await this.job.run();
  }

  reset(): void {
    this.job.reset();
    this.applyOptions(this.settings.restore());
  }

  resultTitle(result: PageLabelsResult): string {
    const input = fileName(result.inputPath) || 'PDF';
    const output = fileName(result.outputPath);
    return output ? `${input} → ${output}` : input;
  }

  resultMeta(result: PageLabelsResult): string {
    if (result.mode === 'clear') {
      return this.i18n.t('pdfPageLabels.results.meta.clear', {
        pages: result.pageCount,
      });
    }
    return this.i18n.t('pdfPageLabels.results.meta.set', {
      ranges: result.rangeCount,
      pages: result.pageCount,
    });
  }

  verdictLabel(result: PageLabelsResult): string {
    return this.i18n.t(
      result.mode === 'clear'
        ? 'pdfPageLabels.results.verdict.clear'
        : 'pdfPageLabels.results.verdict.set',
    );
  }

  rangeSummary(range: PageLabelsAppliedRange): string {
    if (range.prefix) {
      return this.i18n.t('pdfPageLabels.results.rangeRow', {
        startPage: range.startPage,
        style: this.styleLabel(range.style),
        prefix: range.prefix,
        startNumber: range.startNumber,
      });
    }
    return this.i18n.t('pdfPageLabels.results.rangeRowNoPrefix', {
      startPage: range.startPage,
      style: this.styleLabel(range.style),
      startNumber: range.startNumber,
    });
  }

  protected currentOptionsState(): PageLabelsOptionsState {
    return {
      mode: this.mode(),
      rows: this.rows().map((row) => ({
        startPage: row.startPage,
        style: row.style,
        prefix: row.prefix,
        startNumber: row.startNumber,
      })),
    };
  }

  private createRow(
    startPage = '1',
    style: PageLabelStyle = 'D',
    prefix = '',
    startNumber = '1',
  ): PageLabelRow {
    const id = this.nextRowKey;
    this.nextRowKey += 1;
    return { id, startPage, style, prefix, startNumber };
  }

  private onOptionsChanged(): void {
    this.actionMessage.set('');
    if (this.optionsBlocked()) {
      this.job.clearPlan();
      return;
    }
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  private onFilesInspected(infos: FileInfo[]): void {
    const wasBlocked = this.optionsBlocked();
    const info = infos.find(
      (entry) =>
        entry.path === this.selectedPaths()[0] &&
        typeof entry.pageCount === 'number' &&
        entry.pageCount > 0,
    );
    this.inspectedPageCount.set(info?.pageCount ?? null);
    const isBlocked = this.optionsBlocked();
    if (isBlocked && !wasBlocked) {
      this.job.clearPlan();
    } else if (!isBlocked && wasBlocked) {
      this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
    }
  }

  private buildOptions(): Record<string, unknown> {
    if (this.mode() === 'clear') {
      return { mode: 'clear', ranges: '[]' };
    }
    const ranges = this.rows().map((row) => ({
      startPage: Number(row.startPage.trim()),
      style: row.style,
      prefix: row.prefix,
      startNumber:
        row.startNumber.trim() === '' ? 0 : Number(row.startNumber.trim()),
    }));
    return { mode: 'set', ranges: JSON.stringify(ranges) };
  }

  private buildRequest(): JobRequest {
    return {
      toolId: PDF_PAGE_LABELS_TOOL_ID,
      mode: 'single',
      inputPaths: [...this.selectedPaths()],
      outputDir: this.outputDir(),
      options: this.buildOptions(),
    };
  }

  private applyOptions(options: Record<string, unknown>): void {
    const mode: PageLabelsMode = isMode(options['mode'])
      ? options['mode']
      : 'set';
    this.mode.set(mode);

    if (Array.isArray(options['rows'])) {
      const storedRows = options['rows']
        .map((entry) => normalizeStoredRow(entry))
        .filter((entry): entry is PageLabelStoredRow => entry !== null);
      this.rows.set(
        storedRows.length > 0
          ? storedRows.map((row) =>
              this.createRow(
                row.startPage,
                row.style,
                row.prefix,
                row.startNumber,
              ),
            )
          : mode === 'set'
            ? [this.createRow()]
            : [],
      );
      return;
    }

    if (typeof options['ranges'] === 'string') {
      const parsed = this.parseRequestRanges(options['ranges']);
      this.rows.set(
        parsed.length > 0
          ? parsed.map((row) =>
              this.createRow(
                row.startPage,
                row.style,
                row.prefix,
                row.startNumber,
              ),
            )
          : mode === 'set'
            ? [this.createRow()]
            : [],
      );
      return;
    }

    if (mode === 'set' && this.rows().length === 0) {
      this.rows.set([this.createRow()]);
    }
  }

  private applyOptionsFromOptions(options: Record<string, unknown>): void {
    if (!options || typeof options !== 'object') {
      return;
    }
    this.applyOptions(options);
  }

  private parseRequestRanges(raw: string): PageLabelStoredRow[] {
    let parsed: unknown;
    try {
      parsed = JSON.parse(raw);
    } catch {
      return [];
    }
    if (!Array.isArray(parsed)) {
      return [];
    }
    const rows: PageLabelStoredRow[] = [];
    for (const entry of parsed) {
      if (!isRecord(entry)) {
        continue;
      }
      rows.push({
        startPage: numberLikeString(entry['startPage']),
        style: isPageLabelStyle(entry['style']) ? entry['style'] : 'D',
        prefix: typeof entry['prefix'] === 'string' ? entry['prefix'] : '',
        startNumber: numberLikeString(entry['startNumber']),
      });
    }
    return rows;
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

  private adoptResults(job: {
    items?: Array<{
      success?: boolean;
      inputPath?: string;
      details?: DetailsRecord | null;
    }> | null;
  }): PageLabelsResult[] {
    const adopted: PageLabelsResult[] = [];
    for (const item of job.items ?? []) {
      if (!item.success || !isRecord(item.details)) {
        continue;
      }
      const details = item.details;
      const mode = details['mode'];
      if (!isMode(mode)) {
        continue;
      }
      const ranges = Array.isArray(details['ranges'])
        ? details['ranges']
            .map((entry) => coerceAppliedRange(entry))
            .filter((entry): entry is PageLabelsAppliedRange => entry !== null)
        : [];
      adopted.push({
        inputPath: item.inputPath ?? '',
        outputPath: detailString(details['outputPath']),
        mode,
        pageCount: detailCount(details['pageCount']),
        rangeCount: detailCount(details['rangeCount']),
        ranges,
      });
    }
    return adopted;
  }
}
