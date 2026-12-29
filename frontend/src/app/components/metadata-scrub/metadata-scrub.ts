import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  LucideDynamicIcon,
  LucideFolderOpen as FolderOpen,
  LucideShieldCheck as ShieldCheck,
  LucideTriangleAlert as TriangleAlert,
  LucideX as X,
} from '../../ui/icons';

import type { TranslationKey } from '../../i18n';
import { ActivityService } from '../../services/activity.service';
import { DropIntakeService } from '../../services/drop-intake.service';
import { I18nService } from '../../services/i18n.service';
import { LastRequestService } from '../../services/last-request.service';
import { PreferencesService } from '../../services/preferences.service';
import {
  FileInfo,
  JobRequest,
  MetadataCategory,
  MetadataInspectResult,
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
import { FileDrop } from '../file-drop/file-drop';
import { JobCard } from '../job-card/job-card';
import { OpenWindowAction } from '../open-window-action/open-window-action';
import { FileQueue } from '../tool-flow/file-queue';
import { OutputPlanCard } from '../tool-flow/output-plan-card';
import { ResultCard, RunAgainStartedEvent } from '../tool-flow/result-card';

const METADATA_SCRUB_TOOL_ID = 'tool.metadata.scrub';
const METADATA_SCRUB_ROUTE = '/metadata-scrub';
const OPTIONS_SCHEMA_VERSION = 1;
const MAX_INPUTS = 100;
const PLAN_DEBOUNCE_MS = 200;
const DISPLAY_ITEMS_LIMIT = 8;

const SUPPORTED_EXTENSIONS: ReadonlySet<string> = new Set([
  'jpg',
  'jpeg',
  'png',
  'webp',
  'pdf',
  'docx',
]);

const ACCEPT_ATTRIBUTE =
  '.jpg,.jpeg,.png,.webp,.pdf,.docx,image/jpeg,image/png,image/webp,application/pdf';

export type ScrubOptionKey =
  | 'keepEXIF'
  | 'keepXMP'
  | 'keepIPTC'
  | 'keepComments'
  | 'stripICC'
  | 'dropOrientation'
  | 'keepAnnotations'
  | 'keepAttachments'
  | 'keepCoreProperties'
  | 'keepExtendedProperties'
  | 'keepCustomProperties'
  | 'keepRevisions'
  | 'keepHiddenText'
  | 'keepCustomXML'
  | 'keepThumbnail';

export type ScrubOptionsState = Record<ScrubOptionKey, boolean>;

type OptionGroup = 'shared' | 'image' | 'pdf' | 'docx';

interface ScrubOptionDefinition {
  readonly key: ScrubOptionKey;
  readonly group: OptionGroup;
  readonly label: TranslationKey;
  readonly help: TranslationKey;
}

const SCRUB_OPTION_KEYS: readonly ScrubOptionKey[] = [
  'keepEXIF',
  'keepXMP',
  'keepIPTC',
  'keepComments',
  'stripICC',
  'dropOrientation',
  'keepAnnotations',
  'keepAttachments',
  'keepCoreProperties',
  'keepExtendedProperties',
  'keepCustomProperties',
  'keepRevisions',
  'keepHiddenText',
  'keepCustomXML',
  'keepThumbnail',
];

const SCRUB_OPTIONS: readonly ScrubOptionDefinition[] = [
  {
    key: 'keepComments',
    group: 'shared',
    label: 'metadataScrub.options.keepComments.label',
    help: 'metadataScrub.options.keepComments.help',
  },
  {
    key: 'keepEXIF',
    group: 'image',
    label: 'metadataScrub.options.keepEXIF.label',
    help: 'metadataScrub.options.keepEXIF.help',
  },
  {
    key: 'keepXMP',
    group: 'image',
    label: 'metadataScrub.options.keepXMP.label',
    help: 'metadataScrub.options.keepXMP.help',
  },
  {
    key: 'keepIPTC',
    group: 'image',
    label: 'metadataScrub.options.keepIPTC.label',
    help: 'metadataScrub.options.keepIPTC.help',
  },
  {
    key: 'stripICC',
    group: 'image',
    label: 'metadataScrub.options.stripICC.label',
    help: 'metadataScrub.options.stripICC.help',
  },
  {
    key: 'dropOrientation',
    group: 'image',
    label: 'metadataScrub.options.dropOrientation.label',
    help: 'metadataScrub.options.dropOrientation.help',
  },
  {
    key: 'keepAnnotations',
    group: 'pdf',
    label: 'metadataScrub.options.keepAnnotations.label',
    help: 'metadataScrub.options.keepAnnotations.help',
  },
  {
    key: 'keepAttachments',
    group: 'pdf',
    label: 'metadataScrub.options.keepAttachments.label',
    help: 'metadataScrub.options.keepAttachments.help',
  },
  {
    key: 'keepCoreProperties',
    group: 'docx',
    label: 'metadataScrub.options.keepCoreProperties.label',
    help: 'metadataScrub.options.keepCoreProperties.help',
  },
  {
    key: 'keepExtendedProperties',
    group: 'docx',
    label: 'metadataScrub.options.keepExtendedProperties.label',
    help: 'metadataScrub.options.keepExtendedProperties.help',
  },
  {
    key: 'keepCustomProperties',
    group: 'docx',
    label: 'metadataScrub.options.keepCustomProperties.label',
    help: 'metadataScrub.options.keepCustomProperties.help',
  },
  {
    key: 'keepRevisions',
    group: 'docx',
    label: 'metadataScrub.options.keepRevisions.label',
    help: 'metadataScrub.options.keepRevisions.help',
  },
  {
    key: 'keepHiddenText',
    group: 'docx',
    label: 'metadataScrub.options.keepHiddenText.label',
    help: 'metadataScrub.options.keepHiddenText.help',
  },
  {
    key: 'keepCustomXML',
    group: 'docx',
    label: 'metadataScrub.options.keepCustomXML.label',
    help: 'metadataScrub.options.keepCustomXML.help',
  },
  {
    key: 'keepThumbnail',
    group: 'docx',
    label: 'metadataScrub.options.keepThumbnail.label',
    help: 'metadataScrub.options.keepThumbnail.help',
  },
];

const SHARED_OPTIONS = SCRUB_OPTIONS.filter((option) => option.group === 'shared');
const IMAGE_OPTIONS = SCRUB_OPTIONS.filter((option) => option.group === 'image');
const PDF_OPTIONS = SCRUB_OPTIONS.filter((option) => option.group === 'pdf');
const DOCX_OPTIONS = SCRUB_OPTIONS.filter((option) => option.group === 'docx');

const CATEGORY_LABEL_KEYS: Readonly<Record<string, TranslationKey>> = {
  'image.exif': 'metadataScrub.category.image.exif',
  'image.gps': 'metadataScrub.category.image.gps',
  'image.xmp': 'metadataScrub.category.image.xmp',
  'image.iptc': 'metadataScrub.category.image.iptc',
  'image.icc': 'metadataScrub.category.image.icc',
  'image.comments': 'metadataScrub.category.image.comments',
  'image.text': 'metadataScrub.category.image.text',
  'pdf.info': 'metadataScrub.category.pdf.info',
  'pdf.xmp': 'metadataScrub.category.pdf.xmp',
  'pdf.annotations': 'metadataScrub.category.pdf.annotations',
  'pdf.attachments': 'metadataScrub.category.pdf.attachments',
  'pdf.javascript': 'metadataScrub.category.pdf.javascript',
  'pdf.forms': 'metadataScrub.category.pdf.forms',
  'pdf.thumbnails': 'metadataScrub.category.pdf.thumbnails',
  'pdf.output-intents': 'metadataScrub.category.pdf.output-intents',
  'pdf.page-labels': 'metadataScrub.category.pdf.page-labels',
  'pdf.encryption': 'metadataScrub.category.pdf.encryption',
  'docx.core': 'metadataScrub.category.docx.core',
  'docx.extended': 'metadataScrub.category.docx.extended',
  'docx.custom': 'metadataScrub.category.docx.custom',
  'docx.comments': 'metadataScrub.category.docx.comments',
  'docx.revisions': 'metadataScrub.category.docx.revisions',
  'docx.hidden': 'metadataScrub.category.docx.hidden',
  'docx.rsid': 'metadataScrub.category.docx.rsid',
  'docx.customXml': 'metadataScrub.category.docx.customXml',
  'docx.template': 'metadataScrub.category.docx.template',
  'docx.protection': 'metadataScrub.category.docx.protection',
  'docx.thumbnail': 'metadataScrub.category.docx.thumbnail',
  'docx.other': 'metadataScrub.category.docx.other',
};

function defaultScrubOptions(): ScrubOptionsState {
  return {
    keepEXIF: false,
    keepXMP: false,
    keepIPTC: false,
    keepComments: false,
    stripICC: false,
    dropOrientation: false,
    keepAnnotations: false,
    keepAttachments: false,
    keepCoreProperties: false,
    keepExtendedProperties: false,
    keepCustomProperties: false,
    keepRevisions: false,
    keepHiddenText: false,
    keepCustomXML: false,
    keepThumbnail: false,
  };
}

function normalizeScrubOptions(
  stored: Record<string, unknown>,
): Partial<ScrubOptionsState> {
  const result: Partial<ScrubOptionsState> = {};
  for (const key of SCRUB_OPTION_KEYS) {
    if (typeof stored[key] === 'boolean') {
      result[key] = stored[key] as boolean;
    }
  }
  return result;
}

interface InspectorRow {
  readonly path: string;
  readonly name: string;
  readonly loading: boolean;
  readonly result: MetadataInspectResult | null;
}

/**
 * Metadata inspector and scrubber page. It inspects every queued file through
 * MetadataService before scrubbing, shows bounded category findings, exposes
 * privacy-max defaults with advanced keep toggles, and delegates plan, run,
 * verify and undo to the shared ToolRunController.
 */
@Component({
  selector: 'app-metadata-scrub',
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
  templateUrl: './metadata-scrub.html',
  styleUrl: './metadata-scrub.css',
})
export class MetadataScrub implements OnInit, OnDestroy {
  private readonly preferences = inject(PreferencesService);
  private readonly dropIntake = inject(DropIntakeService);
  private readonly wailsService = inject(Wails);
  readonly i18n = inject(I18nService);

  private readonly settings = createToolOptions<ScrubOptionsState>(
    this.preferences,
    {
      toolId: METADATA_SCRUB_TOOL_ID,
      schemaVersion: OPTIONS_SCHEMA_VERSION,
      defaults: defaultScrubOptions,
      normalize: normalizeScrubOptions,
    },
  );

  private readonly job: ToolRunController = new ToolRunController({
    toolId: METADATA_SCRUB_TOOL_ID,
    wails: this.wailsService,
    i18n: this.i18n,
    activity: inject(ActivityService),
    dropIntake: this.dropIntake,
    lastRequests: inject(LastRequestService),
    initialOutputDir: this.preferences.defaultOutputDir(),
    buildRequest: () => this.buildRequest(),
    acceptsPath: (path) =>
      SUPPORTED_EXTENSIONS.has(fileExtension(path).toLowerCase()),
    canPlan: () => this.selectedPaths().length > 0 && !this.overLimit(),
    canRun: () => this.canRun(),
    loadThumbnails: false,
    describeFileInfo: (info) => this.describeFileInfo(info),
    afterPathsChanged: (_previous, paths) => {
      void this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
      void this.loadInspections(paths);
    },
    messages: {
      start: 'metadataScrub.error.start',
      planFailed: 'metadataScrub.error.plan',
      waiting: 'metadataScrub.status.waiting',
      inspectFailed: 'metadataScrub.error.inspect',
      statusMissing: 'metadataScrub.error.status',
      cancelFailed: 'metadataScrub.error.cancel',
      openFileFailed: 'metadataScrub.error.openFile',
      revealFailed: 'metadataScrub.error.openFolder',
    },
    notice: {
      rejectedOne: 'metadataScrub.notice.rejectedOne',
      rejectedMany: 'metadataScrub.notice.rejectedMany',
      duplicateOne: 'metadataScrub.notice.duplicateOne',
      duplicateMany: 'metadataScrub.notice.duplicateMany',
      rejectedManyFormat: 'names',
    },
    onRunAccepted: () => {
      this.settings.save(this.currentOptions());
    },
  });

  readonly acceptAttribute = ACCEPT_ATTRIBUTE;
  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly closeIcon = X;
  readonly alertIcon = TriangleAlert;

  readonly sharedOptions = SHARED_OPTIONS;
  readonly imageOptions = IMAGE_OPTIONS;
  readonly pdfOptions = PDF_OPTIONS;
  readonly docxOptions = DOCX_OPTIONS;

  readonly optionValues = signal<ScrubOptionsState>(defaultScrubOptions());
  readonly inspections = signal<Record<string, MetadataInspectResult>>({});
  readonly inspectLoading = signal(false);
  readonly inspectError = signal('');

  private inspectToken = 0;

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

  readonly overLimit = computed(
    () => this.selectedPaths().length > MAX_INPUTS,
  );

  readonly planBlocked = computed(() => this.plan()?.success === false);

  readonly activeOptionCount = computed(
    () => SCRUB_OPTION_KEYS.filter((key) => this.optionValues()[key]).length,
  );

  readonly outputBadge = computed(() => {
    const count = this.activeOptionCount();
    return count === 0
      ? this.i18n.t('metadataScrub.badge.privacyMax')
      : this.i18n.t('metadataScrub.badge.custom', { count });
  });

  readonly canRun = computed(
    () =>
      this.selectedPaths().length > 0 &&
      !this.overLimit() &&
      !this.planBlocked() &&
      !this.isSubmitting() &&
      !this.isPolling(),
  );

  readonly primaryLabel = computed(() => {
    if (this.isSubmitting() || this.isPolling()) {
      return this.i18n.t('metadataScrub.action.busy');
    }
    const count = this.selectedPaths().length;
    if (count === 0) {
      return this.i18n.t('metadataScrub.action.idle');
    }
    if (count === 1) {
      return this.i18n.t('metadataScrub.action.one');
    }
    return this.i18n.t('metadataScrub.action.many', { count });
  });

  readonly destinationLabel = computed(
    () =>
      this.outputDir().trim() || this.i18n.t('metadataScrub.destination.each'),
  );

  readonly isDefaultDestination = computed(
    () => this.outputDir().trim().length === 0,
  );

  readonly helperText = computed(() => {
    if (this.selectedPaths().length === 0) {
      return this.i18n.t('metadataScrub.helper.addOne');
    }
    if (this.overLimit()) {
      return this.i18n.t('metadataScrub.helper.overLimit');
    }
    return '';
  });

  readonly inspectorRows = computed<InspectorRow[]>(() => {
    const paths = this.selectedPaths();
    const map = this.inspections();
    const loading = this.inspectLoading();
    return paths.map((path) => {
      const result = map[path] ?? null;
      return {
        path,
        name: fileName(path),
        loading: loading && !result,
        result,
      };
    });
  });

  ngOnInit(): void {
    this.applyOptions(this.settings.restore());
    this.job.takePendingDrop(METADATA_SCRUB_ROUTE);
    this.job.resume();
    void this.loadInspections(this.selectedPaths());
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

  optionLabel(option: ScrubOptionDefinition): string {
    return this.i18n.t(option.label);
  }

  optionHelp(option: ScrubOptionDefinition): string {
    return this.i18n.t(option.help);
  }

  isOptionEnabled(key: ScrubOptionKey): boolean {
    return this.optionValues()[key];
  }

  onOptionToggle(key: ScrubOptionKey, event: Event): void {
    const checked = !!(event.target as HTMLInputElement | null)?.checked;
    this.optionValues.set({ ...this.optionValues(), [key]: checked });
    this.actionMessage.set('');
    this.job.schedulePlanRefresh(PLAN_DEBOUNCE_MS);
  }

  categoryLabel(category: MetadataCategory): string {
    const key = CATEGORY_LABEL_KEYS[category.id];
    return key ? this.i18n.t(key) : category.id;
  }

  shownItems(category: MetadataCategory) {
    return (category.items ?? []).slice(0, DISPLAY_ITEMS_LIMIT);
  }

  hiddenItemsCount(category: MetadataCategory): number {
    return Math.max(
      0,
      (category.items?.length ?? 0) - DISPLAY_ITEMS_LIMIT,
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
    const planned = await this.job.refreshPlan();
    if (!planned) {
      return;
    }
    await this.job.run();
  }

  reset(): void {
    this.job.reset();
    this.inspectToken += 1;
    this.inspections.set({});
    this.inspectError.set('');
    this.inspectLoading.set(false);
    this.applyOptions(this.settings.restore());
  }

  onRunAgainStarted(event: RunAgainStartedEvent): void {
    this.applyOptionsFromOptions(event.request.options);
    this.job.adoptRunAgain(event);
    void this.loadInspections(event.request.inputPaths);
  }

  private applyOptions(options: Record<string, unknown>): void {
    this.optionValues.set({
      ...defaultScrubOptions(),
      ...normalizeScrubOptions(options),
    });
  }

  private applyOptionsFromOptions(options: Record<string, unknown>): void {
    if (!options || typeof options !== 'object') {
      return;
    }
    const next = defaultScrubOptions();
    const normalized = normalizeScrubOptions(options);
    for (const key of SCRUB_OPTION_KEYS) {
      if (typeof normalized[key] === 'boolean') {
        next[key] = normalized[key] as boolean;
      }
    }
    this.optionValues.set(next);
  }

  private currentOptions(): ScrubOptionsState {
    return { ...this.optionValues() };
  }

  private buildRequest(): JobRequest {
    const paths = this.selectedPaths();
    return {
      toolId: METADATA_SCRUB_TOOL_ID,
      mode: paths.length > 1 ? 'batch' : 'single',
      inputPaths: [...paths],
      outputDir: this.outputDir(),
      options: this.currentOptions(),
    };
  }

  private describeFileInfo(info: FileInfo): string {
    const parts: string[] = [];
    if (typeof info.sizeBytes === 'number' && info.sizeBytes >= 0) {
      parts.push(formatBytes(info.sizeBytes));
    }
    if (info.extension) {
      parts.push(info.extension.toUpperCase());
    }
    return parts.join(' · ');
  }

  private async loadInspections(paths: readonly string[]): Promise<void> {
    const unique = [...new Set(paths.map((path) => path.trim()).filter(Boolean))];
    const token = (this.inspectToken += 1);
    if (unique.length === 0) {
      this.inspections.set({});
      this.inspectError.set('');
      this.inspectLoading.set(false);
      return;
    }
    this.inspectLoading.set(true);
    this.inspectError.set('');

    try {
      const response = await this.wailsService.inspectMetadata(unique);
      if (token !== this.inspectToken) {
        return;
      }
      const resultMap: Record<string, MetadataInspectResult> = {};
      const rawResults = Array.isArray(response.results)
        ? response.results
        : [];
      rawResults.forEach((raw, index) => {
        const normalized = this.normalizeInspection(raw, unique[index] ?? '');
        if (normalized.path) {
          resultMap[normalized.path] = normalized;
        }
      });
      this.inspections.set(resultMap);
      if (!response.success) {
        this.inspectError.set(
          response.message || this.i18n.t('metadataScrub.inspect.failed'),
        );
      }
    } catch {
      if (token !== this.inspectToken) {
        return;
      }
      this.inspections.set({});
      this.inspectError.set(this.i18n.t('metadataScrub.inspect.failed'));
    } finally {
      if (token === this.inspectToken) {
        this.inspectLoading.set(false);
      }
    }
  }

  private normalizeInspection(
    raw: MetadataInspectResult | null | undefined,
    fallbackPath: string,
  ): MetadataInspectResult {
    const path = typeof raw?.path === 'string' && raw.path ? raw.path : fallbackPath;
    const rawCategories: MetadataCategory[] = Array.isArray(raw?.categories)
      ? raw!.categories
      : [];
    const categories: MetadataCategory[] = rawCategories
      .filter((category) => !!category && typeof category.id === 'string')
      .map((category) => ({
        ...category,
        count:
          typeof category.count === 'number' && Number.isFinite(category.count)
            ? Math.max(0, Math.trunc(category.count))
            : 0,
        items: Array.isArray(category.items) ? category.items : [],
        risk: category.risk === true,
        retained: category.retained === true,
      }));
    const warnings = Array.isArray(raw?.warnings)
      ? raw!.warnings.filter(
          (warning): warning is string => typeof warning === 'string',
        )
      : [];
    const issue =
      raw?.error && typeof raw.error.code === 'string'
        ? {
            code: raw.error.code,
            message:
              typeof raw.error.message === 'string' ? raw.error.message : '',
          }
        : undefined;
    return {
      path,
      name:
        typeof raw?.name === 'string' && raw.name
          ? raw.name
          : fileName(path || fallbackPath),
      format: typeof raw?.format === 'string' ? raw.format : 'unknown',
      supported: raw?.supported === true,
      scrubSupported: raw?.scrubSupported === true,
      clean: raw?.clean === true,
      categories,
      warnings,
      error: issue,
    };
  }
}
