import {
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  LucideArrowDown as ArrowDown,
  LucideArrowRight as ArrowRight,
  LucideArrowUp as ArrowUp,
  LucideFolderOpen as FolderOpen,
  LucideListChecks as ListChecks,
  LucideDynamicIcon,
  LucidePencil as Pencil,
  LucidePlus as Plus,
  LucideShieldCheck as ShieldCheck,
  LucideSparkles as Sparkles,
  LucideTrash2 as Trash2,
  LucideTriangleAlert as TriangleAlert,
  LucideWorkflow as Workflow,
  LucideX as X,
} from '../../ui/icons';
import { Subject, takeUntil } from 'rxjs';

import type { TranslationKey, TranslationParams } from '../../i18n';
import {
  RecipeOptionFields,
  type RecipeOptionChange,
} from '../recipe-options/recipe-option-fields';
import {
  optionInitialValues,
  optionRequestValues,
  type RecipeOptionValue,
} from '../recipe-options/recipe-option-values';
import {
  AutomationOrganizePreviewResponse,
  AutomationPreviewStep,
  AutomationRule,
  AutomationRunEvent,
  AutomationRunRecord,
  AutomationStatusResponse,
  AutomationStep,
  AutomationStepResult,
  AutomationTemplate,
  AutomationTemplateRule,
  InstallAutomationTemplateResponse,
  ListAutomationRunsResponse,
  ListAutomationRulesResponse,
  ListAutomationTemplatesResponse,
  OrganizePlannedMove,
  PreviewAutomationTemplateResponse,
  Recipe,
  RecipeOptionField,
  Wails,
} from '../../services/wails';
import { I18nService } from '../../services/i18n.service';
import { ToolRegistryService } from '../../services/tool-registry.service';
import {
  fileName,
  formatBytes,
  formatCount,
  formatRelativeTime,
} from '../../utils/format';

type ActionTone = 'success' | 'warning' | 'danger';

interface ActionMessage {
  tone: ActionTone;
  text: string;
}

interface LastRunSummary {
  at: number;
  status: string;
  message: string;
}

/** One inline template problem, resolved to copy only when it is rendered. */
interface TemplateIssue {
  key: TranslationKey;
  params?: TranslationParams;
}

type StepKind = 'recipe' | 'organize';
type CollisionPolicy = 'skip' | 'suffix';
type SizeUnit = 'kib' | 'mib';
type TemplateField = 'folder' | 'name';

/**
 * Editable state of one step in the rule builder. All fields are present so
 * the template can bind them without narrowing; only the fields relevant to
 * the step kind are sent in the payload.
 */
interface FormStep {
  kind: StepKind;
  recipeId: string;
  optionValues: Record<string, RecipeOptionValue>;
  extraOptions: Record<string, unknown>;
  targetDir: string;
  folderTemplate: string;
  nameTemplate: string;
  collisionPolicy: CollisionPolicy;
}

interface VisiblePreviewStep {
  step: AutomationPreviewStep;
  moves: OrganizePlannedMove[];
}

const OUTPUT_PREVIEW_LIMIT = 3;
const RUN_HISTORY_LIMIT = 20;

/** Mirrored from internal/automation/content.go and models; backend is the authority. */
const MAX_CONTENT_CONDITIONS = 3;
const MAX_CONTENT_CONDITION_LENGTH = 2000;
const MAX_STEPS = 10;
const SIZE_UNIT_BYTES: Readonly<Record<SizeUnit, number>> = {
  kib: 1024,
  mib: 1024 * 1024,
};

/** Preview rows rendered before the "show all" control. */
const PREVIEW_VISIBLE_MOVES = 20;

const RECIPE_STEP: StepKind = 'recipe';
const ORGANIZE_STEP: StepKind = 'organize';
const COLLISION_SKIP: CollisionPolicy = 'skip';
const COLLISION_SUFFIX: CollisionPolicy = 'suffix';

/**
 * Synthetic id the undo history uses for organize moves. It is not a tool and
 * not a recipe, so a history row that carries it must never be shown raw.
 */
const ORGANIZE_HISTORY_TOOL_ID = 'automation.organize';

/**
 * Built-in recipes that need the local tesseract pipeline. Mirrored here so a
 * rule using one is visibly gated when OCR is not installed; the backend is the
 * authority and returns the same typed dependency error.
 */
const OCR_RECIPE_IDS = new Set(['recipe.clean_scan', 'recipe.scan_to_pdf']);

/**
 * Tokens the backend accepts, mirrored from internal/automation/template.go.
 * The list also feeds the inline error, so a user always sees what exists.
 */
const ORGANIZE_TOKENS = [
  'name',
  'ext',
  'year',
  'month',
  'date',
  'title',
  'docTitle',
  'docDate',
  'firstLine',
] as const;

type OrganizeToken = (typeof ORGANIZE_TOKENS)[number];

const CONTENT_TOKENS = new Set<OrganizeToken>([
  'docTitle',
  'docDate',
  'firstLine',
]);

const ORGANIZE_TOKEN_HELP: Readonly<Record<OrganizeToken, TranslationKey>> = {
  name: 'automations.organize.token.name',
  ext: 'automations.organize.token.ext',
  year: 'automations.organize.token.year',
  month: 'automations.organize.token.month',
  date: 'automations.organize.token.date',
  title: 'automations.organize.token.title',
  docTitle: 'automations.organize.token.docTitle',
  docDate: 'automations.organize.token.docDate',
  firstLine: 'automations.organize.token.firstLine',
};

/** Only terminal runs are kept: a `running` event is progress, not history. */
const TERMINAL_RUN_STATUSES = new Set([
  'success',
  'partial_success',
  'failed',
  'cancelled',
  'interrupted',
]);

@Component({
  selector: 'app-automations',
  standalone: true,
  imports: [LucideDynamicIcon, RecipeOptionFields],
  templateUrl: './automations.html',
  styleUrl: './automations.css',
})
export class Automations implements OnInit, OnDestroy {
  private readonly wailsService = inject(Wails);
  private readonly registry = inject(ToolRegistryService);

  readonly i18n = inject(I18nService);

  readonly shieldIcon = ShieldCheck;
  readonly folderIcon = FolderOpen;
  readonly plusIcon = Plus;
  readonly editIcon = Pencil;
  readonly trashIcon = Trash2;
  readonly alertIcon = TriangleAlert;
  readonly workflowIcon = Workflow;
  readonly previewIcon = ListChecks;
  readonly arrowIcon = ArrowRight;
  readonly arrowUpIcon = ArrowUp;
  readonly arrowDownIcon = ArrowDown;
  readonly closeIcon = X;
  readonly templateIcon = Sparkles;

  readonly organizeTokens = ORGANIZE_TOKENS;
  readonly maxSteps = MAX_STEPS;

  readonly rules = signal<AutomationRule[]>([]);
  readonly recipes = signal<Recipe[]>([]);
  readonly status = signal<AutomationStatusResponse | null>(null);
  readonly runs = signal<AutomationRunRecord[]>([]);

  readonly templates = signal<AutomationTemplate[]>([]);
  readonly activeTemplateId = signal('');
  readonly templateFolder = signal('');
  readonly templateRules = signal<AutomationRule[]>([]);
  readonly templateWarnings = signal<string[]>([]);
  readonly templatePreviewLoading = signal(false);
  readonly templateInstalling = signal(false);
  readonly templateError = signal('');

  readonly loading = signal(true);
  readonly saving = signal(false);
  readonly errorMessage = signal('');
  readonly actionMessage = signal<ActionMessage | null>(null);

  readonly runsLoading = signal(false);
  readonly confirmClearRuns = signal(false);

  readonly formOpen = signal(false);
  readonly editingRule = signal<AutomationRule | null>(null);
  readonly editingId = computed(() => this.editingRule()?.id ?? '');

  readonly formName = signal('');
  readonly formWatchDir = signal('');
  readonly formSteps = signal<FormStep[]>([]);
  readonly formExtensionsText = signal('');
  readonly formRecursive = signal(false);
  readonly formPatternsText = signal('');
  readonly formOutputDir = signal('');
  readonly formDeleteSource = signal(false);
  readonly formEnabled = signal(true);

  readonly formDocumentText = signal<string[]>([]);
  readonly formDocumentDraft = signal('');
  readonly formOcrText = signal<string[]>([]);
  readonly formOcrDraft = signal('');
  readonly formMinSizeText = signal('');
  readonly formMinSizeUnit = signal<SizeUnit>('kib');
  readonly formMaxSizeText = signal('');
  readonly formMaxSizeUnit = signal<SizeUnit>('kib');
  readonly contentEntryError = signal('');

  /** Capability state for the content conditions and tokens; unknown keeps defaults. */
  readonly documentTextAvailable = signal(true);
  readonly ocrAvailable = signal(true);
  readonly tesseractAvailable = signal(true);
  readonly pdftoppmAvailable = signal(true);

  readonly previewLoading = signal(false);
  readonly previewMoves = signal<OrganizePlannedMove[]>([]);
  readonly previewSteps = signal<AutomationPreviewStep[]>([]);
  readonly previewWarnings = signal<string[]>([]);
  readonly previewContentConditionsDeferred = signal(false);
  readonly previewContentTokensDeferred = signal(false);
  readonly previewStored = signal(false);
  readonly previewError = signal('');
  readonly previewExpanded = signal(false);

  /**
   * Configuration key of the last successful preview, and of the preview the
   * server stored on the saved rule. Both mirror previewConfigHash: the same
   * fields, normalized, so a relevant edit always breaks the comparison and no
   * unrelated one does.
   */
  private readonly lastPreviewKey = signal('');
  private readonly storedPreviewKey = signal('');

  readonly formError = signal('');
  readonly formAttempted = signal(false);

  readonly confirmDeleteId = signal('');

  readonly hasRecipeStep = computed(() =>
    this.formSteps().some((step) => step.kind === RECIPE_STEP),
  );

  readonly hasOrganizeStep = computed(() =>
    this.formSteps().some((step) => step.kind === ORGANIZE_STEP),
  );

  readonly stepLimitReached = computed(
    () => this.formSteps().length >= MAX_STEPS,
  );

  readonly firstRecipe = computed<Recipe | null>(() => {
    const step = this.formSteps().find((candidate) => candidate.kind === RECIPE_STEP);
    if (!step) {
      return null;
    }
    return this.recipes().find((recipe) => recipe.id === step.recipeId) ?? null;
  });

  readonly acceptedExtensionsHelp = computed(() => {
    const extensions = this.firstRecipe()?.acceptExtensions ?? [];
    return extensions.map((extension) => `.${extension}`).join(', ');
  });

  readonly extensionsPlaceholder = computed(() =>
    (this.firstRecipe()?.acceptExtensions ?? []).join(', '),
  );

  readonly extensionsHelpKey = computed<TranslationKey>(() =>
    this.hasRecipeStep()
      ? 'automations.form.extensionsHelp'
      : 'automations.form.extensionsHelpOrganize',
  );

  readonly extensionsPlaceholderText = computed(() => {
    if (!this.hasRecipeStep()) {
      return this.i18n.t('automations.form.extensionsPlaceholderOrganize');
    }
    return this.extensionsPlaceholder();
  });

  readonly nameInvalid = computed(
    () => this.formAttempted() && this.formName().trim().length === 0,
  );

  readonly watchDirInvalid = computed(
    () => this.formAttempted() && this.formWatchDir().trim().length === 0,
  );

  readonly hasContentConditions = computed(
    () =>
      this.formDocumentText().length > 0 ||
      this.formOcrText().length > 0 ||
      this.formMinSizeText().trim().length > 0 ||
      this.formMaxSizeText().trim().length > 0,
  );

  readonly documentTextDependencyMissing = computed(
    () =>
      this.formDocumentText().length > 0 && !this.documentTextAvailable(),
  );

  readonly ocrDependencyMissing = computed(
    () => this.formOcrText().length > 0 && !this.ocrAvailable(),
  );

  readonly formUsesContentTokens = computed(() =>
    this.formSteps().some(
      (step) =>
        step.kind === ORGANIZE_STEP &&
        (this.templateUsesContentTokens(step.folderTemplate ?? '') ||
          this.templateUsesContentTokens(step.nameTemplate ?? '')),
    ),
  );

  readonly formMayReceivePdf = computed(() => {
    const extensions = this.parseExtensions(this.formExtensionsText());
    const effective =
      extensions.length > 0
        ? extensions
        : (this.firstRecipe()?.acceptExtensions ?? []);
    if (effective.length === 0) {
      return !this.hasRecipeStep();
    }
    return effective.includes('pdf');
  });

  readonly formTokensMayReceivePdf = computed(() => {
    const steps = this.formSteps();
    for (let index = 0; index < steps.length; index += 1) {
      if (steps[index].kind !== ORGANIZE_STEP) {
        continue;
      }
      if (steps.slice(0, index).some((step) => step.kind === RECIPE_STEP)) {
        return true;
      }
      if (this.formMayReceivePdf()) {
        return true;
      }
    }
    return false;
  });

  readonly tokensDependencyMissing = computed(() => {
    if (!this.formUsesContentTokens()) {
      return false;
    }
    if (!this.tesseractAvailable()) {
      return true;
    }
    return (
      this.formTokensMayReceivePdf() &&
      (!this.documentTextAvailable() || !this.pdftoppmAvailable())
    );
  });

  readonly recipeDependencyMissing = computed(
    () =>
      this.formSteps().some(
        (step) =>
          step.kind === RECIPE_STEP && OCR_RECIPE_IDS.has(step.recipeId),
      ) && !this.ocrAvailable(),
  );

  readonly contentDependencyMessage = computed(() => {
    if (this.documentTextDependencyMissing()) {
      return this.i18n.t('automations.validation.documentDependency');
    }
    if (this.ocrDependencyMissing()) {
      return this.i18n.t('automations.validation.ocrDependency');
    }
    if (this.tokensDependencyMissing()) {
      return this.i18n.t('automations.validation.tokenDependency');
    }
    if (this.recipeDependencyMissing()) {
      return this.i18n.t('automations.validation.recipeDependency');
    }
    return '';
  });

  readonly tokensDependencyMessage = computed(() =>
    this.tokensDependencyMissing()
      ? this.i18n.t('automations.validation.tokenDependency')
      : '',
  );

  readonly contentCapsError = computed(() => {
    if (
      this.formDocumentText().length > MAX_CONTENT_CONDITIONS ||
      this.formOcrText().length > MAX_CONTENT_CONDITIONS
    ) {
      return this.i18n.t('automations.validation.conditionLimit');
    }
    const conditions = [...this.formDocumentText(), ...this.formOcrText()];
    if (
      conditions.some(
        (condition) => condition.length > MAX_CONTENT_CONDITION_LENGTH,
      )
    ) {
      return this.i18n.t('automations.validation.conditionTooLong');
    }
    return '';
  });

  readonly sizeError = computed(() => {
    const min = this.sizeBytes(this.formMinSizeText(), this.formMinSizeUnit());
    const max = this.sizeBytes(this.formMaxSizeText(), this.formMaxSizeUnit());
    if (min === null || max === null) {
      return this.i18n.t('automations.validation.sizeInvalid');
    }
    if (min > 0 && max > 0 && min > max) {
      return this.i18n.t('automations.validation.sizeOrder');
    }
    return '';
  });

  readonly contentError = computed(() => this.contentCapsError() || this.sizeError());

  /**
   * Patterns are matched against the file name only, so a folder separator or
   * a "**" can never work. The backend is the source of truth; this catches the
   * obvious cases before a round trip and keeps the message next to the field.
   */
  readonly patternsError = computed(() => {
    for (const pattern of this.parsePatterns(this.formPatternsText())) {
      if (/[\\/]/.test(pattern) || pattern.includes('**')) {
        return this.i18n.t('automations.validation.patternsScope');
      }
      if (this.unclosedCharacterClass(pattern)) {
        return this.i18n.t('automations.validation.patternInvalid', {
          pattern,
        });
      }
    }

    return '';
  });

  readonly patternsInvalid = computed(
    () =>
      this.patternsError().length > 0 &&
      (this.formAttempted() || this.formPatternsText().trim().length > 0),
  );

  /** One-line meaning for every token the templates accept. */
  readonly tokenHelp = computed(() =>
    ORGANIZE_TOKENS.map((token) => ({
      token: `{${token}}`,
      help: this.i18n.t(ORGANIZE_TOKEN_HELP[token]),
    })),
  );

  /** Configuration key of the fields the server hashes for the enable gate. */
  readonly formConfigKey = computed(() =>
    this.configKeyFromPayloadSteps(
      this.formSteps().map((step) => this.stepPayload(step)),
      {
        watchDir: this.formWatchDir(),
        extensions: this.parseExtensions(this.formExtensionsText()),
        recursive: this.formRecursive(),
        patterns: this.parsePatterns(this.formPatternsText()),
        outputDir: this.formOutputDir(),
        deleteSource: this.formDeleteSource(),
        documentTextContains: [...this.formDocumentText()],
        ocrTextContains: [...this.formOcrText()],
        minSizeBytes:
          this.sizeBytes(this.formMinSizeText(), this.formMinSizeUnit()) ?? 0,
        maxSizeBytes:
          this.sizeBytes(this.formMaxSizeText(), this.formMaxSizeUnit()) ?? 0,
      },
    ),
  );

  /**
   * True when the saved rule carries a preview of exactly these settings.
   * A preview of unsaved edits never opens the gate, because the server still
   * refuses to enable a rule whose stored hash does not match.
   */
  readonly previewCurrent = computed(
    () =>
      !this.hasOrganizeStep() ||
      this.storedPreviewKey() === this.formConfigKey(),
  );

  /** A preview ran, but the settings changed afterwards. */
  readonly previewStale = computed(() => {
    const last = this.lastPreviewKey();
    return (
      this.hasOrganizeStep() &&
      last.length > 0 &&
      last !== this.formConfigKey()
    );
  });

  /** The rendered plan belongs to the current settings. */
  readonly previewVisible = computed(() => {
    const last = this.lastPreviewKey();
    return (
      this.hasOrganizeStep() &&
      last.length > 0 &&
      last === this.formConfigKey()
    );
  });

  readonly enableGateActive = computed(
    () =>
      this.contentDependencyMessage().length > 0 ||
      (this.hasOrganizeStep() && !this.previewCurrent()),
  );

  readonly enableGateHint = computed(() =>
    this.contentDependencyMessage().length > 0
      ? this.contentDependencyMessage()
      : this.i18n.t(this.enableGateHintKey()),
  );

  readonly previewTotals = computed(() => {
    let planned = 0;
    let skipped = 0;
    let bytes = 0;
    for (const move of this.previewMoves()) {
      if (move.action === 'move') {
        planned += 1;
        bytes += move.sizeBytes ?? 0;
      } else {
        skipped += 1;
      }
    }

    return { planned, skipped, bytes };
  });

  readonly previewSizeLabel = computed(() =>
    formatBytes(this.previewTotals().bytes),
  );

  readonly visiblePreviewSteps = computed<VisiblePreviewStep[]>(() => {
    const steps = this.previewSteps();
    let remaining = this.previewExpanded()
      ? Number.MAX_SAFE_INTEGER
      : PREVIEW_VISIBLE_MOVES;
    return steps.map((step) => {
      const moves = remaining > 0 ? step.moves.slice(0, remaining) : [];
      remaining -= moves.length;
      return { step, moves };
    });
  });

  readonly hasMorePreviewMoves = computed(
    () => this.previewMoves().length > PREVIEW_VISIBLE_MOVES,
  );

  readonly totalRuleCount = computed(
    () => this.status()?.totalRules ?? this.rules().length,
  );

  readonly activeRuleCount = computed(() => {
    const status = this.status();
    if (status) {
      return status.activeRules;
    }
    return this.rules().filter((rule) => rule.enabled).length;
  });

  /** Most recent run: the summary first, then the rules as a local fallback. */
  readonly lastRun = computed<LastRunSummary | null>(() => {
    const status = this.status();
    if (status && (status.lastRunAt ?? 0) > 0) {
      return {
        at: status.lastRunAt ?? 0,
        status: status.lastStatus ?? '',
        message: status.lastMessage ?? '',
      };
    }

    const latest = this.rules()
      .filter((rule) => (rule.lastRunAt ?? 0) > 0)
      .sort((left, right) => (right.lastRunAt ?? 0) - (left.lastRunAt ?? 0))[0];

    return latest
      ? {
          at: latest.lastRunAt ?? 0,
          status: latest.lastStatus ?? '',
          message: latest.lastMessage ?? '',
        }
      : null;
  });

  private readonly destroy$ = new Subject<void>();

  constructor() {
    this.wailsService.automationRun$
      ?.pipe(takeUntil(this.destroy$))
      .subscribe((event) => {
        this.applyRunEvent(event);
      });
  }

  async ngOnInit(): Promise<void> {
    this.loading.set(true);
    this.runsLoading.set(true);
    try {
      const [
        recipesResponse,
        rulesResponse,
        statusResponse,
        runsResponse,
        capabilitiesResponse,
        templatesResponse,
      ] = await Promise.all([
        this.wailsService.listRecipes().catch(() => ({
          success: false,
          message: this.i18n.t('automations.error.recipes'),
          recipes: [] as Recipe[],
        })),
        this.wailsService.listAutomationRules().catch(() => ({
          success: false,
          message: this.i18n.t('automations.error.rules'),
          rules: [] as AutomationRule[],
        })),
        this.wailsService.getAutomationStatus().catch(() => ({
          success: false,
          message: this.i18n.t('automations.error.status'),
          totalRules: 0,
          activeRules: 0,
        })),
        this.wailsService.listAutomationRuns(RUN_HISTORY_LIMIT).catch(() => ({
          success: false,
          message: this.i18n.t('automations.error.runs'),
          runs: [] as AutomationRunRecord[],
        })),
        this.wailsService.getLocalCapabilities().catch(() => null),
        this.wailsService.listAutomationTemplates().catch(() => ({
          success: false,
          message: this.i18n.t('automations.error.templates'),
          templates: [] as AutomationTemplate[],
        })),
      ]);

      if (recipesResponse.success) {
        this.recipes.set(recipesResponse.recipes ?? []);
      } else {
        this.recipes.set([]);
        this.setError(recipesResponse.message);
      }

      this.applyRulesResponse(rulesResponse);
      this.applyStatusResponse(statusResponse);
      this.applyRunsResponse(runsResponse);
      this.applyCapabilities(capabilitiesResponse);
      this.applyTemplatesResponse(templatesResponse);
    } finally {
      this.loading.set(false);
      this.runsLoading.set(false);
    }
  }

  ngOnDestroy(): void {
    this.destroy$.next();
    this.destroy$.complete();
  }

  recipeLabel(recipe: Recipe): string {
    const definition = this.registry.recipes.find(
      (candidate) => candidate.id === recipe.id,
    );
    return definition
      ? this.registry.recipeName(definition)
      : this.i18n.tOr(`tools.${recipe.id}.name`, recipe.name);
  }

  recipeNameById(recipeId: string | undefined): string {
    const trimmed = (recipeId ?? '').trim();
    if (!trimmed) {
      return '';
    }
    const recipe = this.recipes().find((candidate) => candidate.id === trimmed);
    return recipe ? this.recipeLabel(recipe) : trimmed;
  }

  recipeNameFromSteps(rule: Pick<AutomationRule, 'steps'>): string {
    const recipeStep = (rule.steps ?? []).find(
      (step) => step.type === RECIPE_STEP,
    );
    if (!recipeStep) {
      return this.i18n.t('automations.rule.organizeOnly');
    }
    return this.recipeNameById(recipeStep.recipeId);
  }

  stepRecipeFields(step: AutomationStep): RecipeOptionField[] {
    const recipeId = (step.recipeId ?? '').trim();
    return (
      this.recipes().find((candidate) => candidate.id === recipeId)?.optionSchema ??
      []
    );
  }

  formStepOptionFields(step: FormStep): RecipeOptionField[] {
    if (step.kind !== RECIPE_STEP) {
      return [];
    }
    return (
      this.recipes().find((candidate) => candidate.id === step.recipeId)
        ?.optionSchema ?? []
    );
  }

  acceptedExtensionsForStep(step: AutomationStep): string {
    if (step.type !== RECIPE_STEP) {
      return '';
    }
    const recipe = this.recipes().find(
      (candidate) => candidate.id === (step.recipeId ?? ''),
    );
    return (recipe?.acceptExtensions ?? [])
      .map((extension) => `.${extension}`)
      .join(', ');
  }

  ruleHasRecipeStep(rule: Pick<AutomationRule, 'steps'>): boolean {
    return (rule.steps ?? []).some((step) => step.type === RECIPE_STEP);
  }

  ruleHasOrganizeStep(rule: Pick<AutomationRule, 'steps'>): boolean {
    return (rule.steps ?? []).some((step) => step.type === ORGANIZE_STEP);
  }

  stepTypeLabel(type: string): string {
    return type === ORGANIZE_STEP
      ? this.i18n.t('automations.step.organize')
      : this.i18n.t('automations.step.recipe');
  }

  stepCountLabel(rule: Pick<AutomationRule, 'steps'>): string {
    const count = rule.steps?.length ?? 0;
    return count === 1
      ? this.i18n.t('automations.rule.oneStep')
      : this.i18n.t('automations.rule.stepCount', { count });
  }

  ruleStepTarget(step: AutomationStep): string {
    return (
      step.targetDir?.trim() || this.i18n.t('automations.form.noFolder')
    );
  }

  extensionsLabel(rule: AutomationRule): string {
    const extensions = rule.extensions ?? [];
    return extensions.length > 0
      ? extensions.map((extension) => extension.toUpperCase()).join(' · ')
      : this.i18n.t('automations.rule.recipeDefaults');
  }

  extensionsLabelFor(rule: AutomationRule): string {
    if (!this.ruleHasRecipeStep(rule) && (rule.extensions ?? []).length === 0) {
      return this.i18n.t('automations.organize.allFiles');
    }

    return this.extensionsLabel(rule);
  }

  patternsLabel(rule: AutomationRule): string {
    return (rule.patterns ?? []).join(' · ');
  }

  outputFolderLabel(rule: AutomationRule): string {
    return (
      rule.outputDir?.trim() || this.i18n.t('automations.form.nextToSource')
    );
  }

  folderTemplateLabel(template: string | undefined): string {
    return (
      template?.trim() || this.i18n.t('automations.organize.noFolderTemplate')
    );
  }

  nameTemplateLabel(template: string | undefined): string {
    return template?.trim() || this.i18n.t('automations.organize.keepName');
  }

  collisionLabel(policy: string | undefined): string {
    return policy === COLLISION_SUFFIX
      ? this.i18n.t('automations.organize.collisionSuffix')
      : this.i18n.t('automations.organize.collisionSkip');
  }

  /** The server refuses to enable a rule containing organize steps without a stored preview. */
  ruleNeedsPreview(rule: AutomationRule): boolean {
    return (
      this.ruleHasOrganizeStep(rule) &&
      (rule.previewHash ?? '').trim().length === 0
    );
  }

  private ruleUsesContentTokens(rule: AutomationRule): boolean {
    return (rule.steps ?? []).some(
      (step) =>
        step.type === ORGANIZE_STEP &&
        (this.templateUsesContentTokens(step.folderTemplate ?? '') ||
          this.templateUsesContentTokens(step.nameTemplate ?? '')),
    );
  }

  private ruleMayReceivePdf(rule: AutomationRule): boolean {
    const extensions = rule.extensions ?? [];
    if (extensions.length === 0) {
      return !this.ruleHasRecipeStep(rule);
    }
    return extensions.some((extension) => extension.toLowerCase() === 'pdf');
  }

  private ruleTokensMayReceivePdf(rule: AutomationRule): boolean {
    const steps = rule.steps ?? [];
    for (let index = 0; index < steps.length; index += 1) {
      if (steps[index].type !== ORGANIZE_STEP) {
        continue;
      }
      if (
        steps
          .slice(0, index)
          .some((candidate) => candidate.type === RECIPE_STEP)
      ) {
        return true;
      }
      if (this.ruleMayReceivePdf(rule)) {
        return true;
      }
    }
    return false;
  }

  /** True when a rule's content conditions, recipe or tokens reference a missing binary. */
  ruleNeedsDependency(rule: AutomationRule): boolean {
    const needsDocument =
      (rule.documentTextContains ?? []).length > 0 &&
      !this.documentTextAvailable();
    const needsOCR =
      (rule.ocrTextContains ?? []).length > 0 && !this.ocrAvailable();
    const needsOCRPipeline =
      (rule.steps ?? []).some(
        (step) =>
          step.type === RECIPE_STEP &&
          OCR_RECIPE_IDS.has(step.recipeId ?? ''),
      ) && !this.ocrAvailable();
    const needsTokens =
      this.ruleUsesContentTokens(rule) &&
      (!this.tesseractAvailable() ||
        (this.ruleTokensMayReceivePdf(rule) &&
          (!this.documentTextAvailable() || !this.pdftoppmAvailable())));

    return needsDocument || needsOCR || needsOCRPipeline || needsTokens;
  }

  /** Copy that explains why a rule cannot be enabled yet. */
  ruleGateMessage(rule: AutomationRule): string {
    if (this.ruleNeedsPreview(rule)) {
      return this.i18n.t('automations.organize.gateCard');
    }
    if (
      (rule.documentTextContains ?? []).length > 0 &&
      !this.documentTextAvailable()
    ) {
      return this.i18n.t('automations.validation.documentDependency');
    }
    if (
      (rule.ocrTextContains ?? []).length > 0 &&
      !this.ocrAvailable()
    ) {
      return this.i18n.t('automations.validation.ocrDependency');
    }
    if (
      this.ruleUsesContentTokens(rule) &&
      (!this.tesseractAvailable() ||
        (this.ruleTokensMayReceivePdf(rule) &&
          (!this.documentTextAvailable() || !this.pdftoppmAvailable())))
    ) {
      return this.i18n.t('automations.validation.tokenDependency');
    }
    return this.i18n.t('automations.validation.recipeDependency');
  }

  /** An enabled rule is always stoppable; only enabling is gated. */
  toggleBlocked(rule: AutomationRule): boolean {
    return (
      !rule.enabled &&
      (this.ruleNeedsPreview(rule) || this.ruleNeedsDependency(rule))
    );
  }

  runtimeLabel(rule: AutomationRule): string {
    switch (rule.runtimeStatus) {
      case 'watching':
        return this.i18n.t('automations.runtime.watching');
      case 'degraded':
        return this.i18n.t('automations.runtime.degraded');
      default:
        return this.i18n.t('automations.runtime.stopped');
    }
  }

  runtimeBadgeClass(rule: AutomationRule): string {
    switch (rule.runtimeStatus) {
      case 'watching':
        return 'badge badge-success';
      case 'degraded':
        return 'badge badge-danger';
      default:
        return 'badge badge-neutral';
    }
  }

  runtimeDotState(rule: AutomationRule): string {
    switch (rule.runtimeStatus) {
      case 'watching':
        return 'success';
      case 'degraded':
        return 'danger';
      default:
        return 'idle';
    }
  }

  statusLabel(status: string | undefined): string {
    switch (status) {
      case 'success':
        return this.i18n.t('home.status.success');
      case 'partial_success':
        return this.i18n.t('home.status.partial');
      case 'failed':
        return this.i18n.t('home.status.failed');
      case 'cancelled':
        return this.i18n.t('home.status.cancelled');
      case 'interrupted':
        return this.i18n.t('home.status.interrupted');
      case 'running':
        return this.i18n.t('activity.status.running');
      case 'queued':
        return this.i18n.t('activity.status.queued');
      default:
        return status?.trim() || this.i18n.t('automations.status.notRun');
    }
  }

  statusBadgeClass(status: string | undefined): string {
    switch (status) {
      case 'success':
        return 'badge badge-success';
      case 'partial_success':
      case 'interrupted':
        return 'badge badge-warning';
      case 'failed':
        return 'badge badge-danger';
      case 'running':
      case 'queued':
        return 'badge badge-info';
      default:
        return 'badge badge-neutral';
    }
  }

  outputNames(rule: AutomationRule): string[] {
    return (rule.lastOutputs ?? [])
      .slice(0, OUTPUT_PREVIEW_LIMIT)
      .map((path) => fileName(path));
  }

  runOutputsLabel(run: AutomationRunRecord): string {
    const count = run.outputs?.length ?? 0;
    if (count === 0) {
      return this.i18n.t('home.output.none');
    }
    return formatCount(
      count,
      this.i18n.t('common.fileOne'),
      this.i18n.t('common.fileMany'),
    );
  }

  runStepLabel(step: AutomationStepResult): string {
    if (step.type === ORGANIZE_STEP) {
      return this.i18n.t('automations.step.organize');
    }
    const name = (step.name ?? '').trim();
    return name.length > 0 ? name : this.i18n.t('automations.step.recipe');
  }

  runStepDetail(step: AutomationStepResult): string {
    return (step.error || step.message || step.errorCode || '').trim();
  }

  runStepOutputNames(step: AutomationStepResult): string[] {
    return (step.outputs ?? [])
      .slice(0, OUTPUT_PREVIEW_LIMIT)
      .map((path) => fileName(path));
  }

  /**
   * Run rows can carry the synthetic organize tool id, a missing rule name or
   * neither. The label never falls back to a raw synthetic id.
   */
  runRuleLabel(run: AutomationRunRecord): string {
    const name = (run.ruleName ?? '').trim();
    const id = (run.ruleId ?? '').trim();
    if (name.length > 0 && name !== ORGANIZE_HISTORY_TOOL_ID) {
      return name;
    }
    if (id.length > 0 && id !== ORGANIZE_HISTORY_TOOL_ID) {
      return id;
    }

    return this.i18n.t('automations.runs.organizeRule');
  }

  runFileName(run: AutomationRunRecord): string {
    return fileName(run.filePath) || this.i18n.t('automations.runs.unknownFile');
  }

  relativeTime(timestamp: number | undefined): string {
    return formatRelativeTime(
      timestamp ?? 0,
      this.i18n.locale(),
      (key, params) => this.i18n.t(key, params),
    );
  }

  previewActionLabel(move: OrganizePlannedMove, stepIndex?: number): string {
    if (move.action !== 'move') {
      return this.i18n.t('automations.organize.actionSkip');
    }
    if (this.previewUsesSuffix(move, stepIndex)) {
      return this.i18n.t('automations.organize.actionSuffix');
    }

    return this.i18n.t('automations.organize.actionMove');
  }

  previewActionClass(move: OrganizePlannedMove, stepIndex?: number): string {
    if (move.action !== 'move') {
      return 'badge badge-neutral';
    }
    if (this.previewUsesSuffix(move, stepIndex)) {
      return 'badge badge-warning';
    }

    return 'badge badge-success';
  }

  openCreateForm(): void {
    this.editingRule.set(null);
    this.formName.set('');
    this.formWatchDir.set('');
    const firstRecipe = this.recipes()[0];
    this.formSteps.set([
      this.makeRecipeStep(firstRecipe?.id ?? '', undefined),
    ]);
    this.formExtensionsText.set('');
    this.formRecursive.set(false);
    this.formPatternsText.set('');
    this.formOutputDir.set('');
    this.formDeleteSource.set(false);
    this.formEnabled.set(true);
    this.resetContentForm();
    this.resetPreview();
    this.formError.set('');
    this.formAttempted.set(false);
    this.confirmDeleteId.set('');
    this.formOpen.set(true);
  }

  openEditForm(rule: AutomationRule): void {
    this.editingRule.set(rule);
    this.formName.set(rule.name);
    this.formWatchDir.set(rule.watchDir);
    this.formSteps.set((rule.steps ?? []).map((step) => this.stepToForm(step)));
    this.formExtensionsText.set((rule.extensions ?? []).join(', '));
    this.formRecursive.set(rule.recursive === true);
    this.formPatternsText.set((rule.patterns ?? []).join(', '));
    this.formOutputDir.set(rule.outputDir ?? '');
    this.formDeleteSource.set(rule.deleteSource === true);
    this.formEnabled.set(rule.enabled);
    this.formDocumentText.set([...(rule.documentTextContains ?? [])]);
    this.formOcrText.set([...(rule.ocrTextContains ?? [])]);
    this.formDocumentDraft.set('');
    this.formOcrDraft.set('');
    const minSize = this.sizeDisplay(rule.minSizeBytes);
    this.formMinSizeText.set(minSize.text);
    this.formMinSizeUnit.set(minSize.unit);
    const maxSize = this.sizeDisplay(rule.maxSizeBytes);
    this.formMaxSizeText.set(maxSize.text);
    this.formMaxSizeUnit.set(maxSize.unit);
    this.contentEntryError.set('');
    this.resetPreview();
    // The server only keeps a hash that matched the stored configuration, so a
    // non-empty hash means these exact settings were previewed.
    if (
      this.ruleHasOrganizeStep(rule) &&
      (rule.previewHash ?? '').trim().length > 0
    ) {
      this.storedPreviewKey.set(this.ruleConfigKey(rule));
    }
    this.formError.set('');
    this.formAttempted.set(false);
    this.confirmDeleteId.set('');
    this.formOpen.set(true);
  }

  closeForm(): void {
    this.formOpen.set(false);
    this.editingRule.set(null);
    this.formError.set('');
    this.formAttempted.set(false);
    this.resetPreview();
  }

  onNameInput(event: Event): void {
    this.formName.set((event.target as HTMLInputElement | null)?.value ?? '');
  }

  onExtensionsInput(event: Event): void {
    this.formExtensionsText.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  onRecursiveToggle(event: Event): void {
    this.formRecursive.set(
      (event.target as HTMLInputElement | null)?.checked ?? false,
    );
  }

  onPatternsInput(event: Event): void {
    this.formPatternsText.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  onEnabledToggle(event: Event): void {
    this.formEnabled.set(
      (event.target as HTMLInputElement | null)?.checked ?? false,
    );
  }

  onDeleteSourceToggle(event: Event): void {
    this.formDeleteSource.set(
      (event.target as HTMLInputElement | null)?.checked ?? false,
    );
  }

  addRecipeStep(): void {
    if (this.stepLimitReached()) {
      return;
    }
    const firstRecipe = this.recipes()[0];
    this.formSteps.update((steps) => [
      ...steps,
      this.makeRecipeStep(firstRecipe?.id ?? '', undefined),
    ]);
    this.formError.set('');
  }

  addOrganizeStep(): void {
    if (this.stepLimitReached()) {
      return;
    }
    this.formSteps.update((steps) => [
      ...steps,
      {
        kind: ORGANIZE_STEP,
        recipeId: '',
        optionValues: {},
        extraOptions: {},
        targetDir: '',
        folderTemplate: '',
        nameTemplate: '',
        collisionPolicy: COLLISION_SKIP,
      },
    ]);
    this.formError.set('');
  }

  removeStep(index: number): void {
    this.formSteps.update((steps) =>
      steps.filter((_, position) => position !== index),
    );
    this.formError.set('');
  }

  moveStepUp(index: number): void {
    if (index <= 0) {
      return;
    }
    this.formSteps.update((steps) => {
      const reordered = [...steps];
      [reordered[index - 1], reordered[index]] = [
        reordered[index],
        reordered[index - 1],
      ];
      return reordered;
    });
    this.formError.set('');
  }

  moveStepDown(index: number): void {
    this.formSteps.update((steps) => {
      if (index >= steps.length - 1) {
        return steps;
      }
      const reordered = [...steps];
      [reordered[index], reordered[index + 1]] = [
        reordered[index + 1],
        reordered[index],
      ];
      return reordered;
    });
    this.formError.set('');
  }

  onStepRecipeChange(index: number, event: Event): void {
    const recipeId = (event.target as HTMLSelectElement | null)?.value ?? '';
    const firstRecipeIndex = this.formSteps().findIndex(
      (step) => step.kind === RECIPE_STEP,
    );
    this.formSteps.update((steps) =>
      steps.map((step, position) =>
        position === index ? this.makeRecipeStep(recipeId, undefined) : step,
      ),
    );
    if (index === firstRecipeIndex) {
      // The backend applies the first recipe defaults when extensions are empty.
      this.formExtensionsText.set('');
    }
    this.formError.set('');
  }

  onStepOptionChange(index: number, change: RecipeOptionChange): void {
    this.formSteps.update((steps) =>
      steps.map((step, position) =>
        position === index
          ? {
              ...step,
              optionValues: {
                ...step.optionValues,
                [change.field.key]: change.value,
              },
            }
          : step,
      ),
    );
    this.formError.set('');
  }

  onStepFolderTemplateInput(index: number, event: Event): void {
    this.setStepField(
      index,
      'folderTemplate',
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  onStepNameTemplateInput(index: number, event: Event): void {
    this.setStepField(
      index,
      'nameTemplate',
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  onStepCollisionChange(index: number, event: Event): void {
    const value = (event.target as HTMLSelectElement | null)?.value ?? '';
    this.setStepField(
      index,
      'collisionPolicy',
      value === COLLISION_SUFFIX ? COLLISION_SUFFIX : COLLISION_SKIP,
    );
  }

  insertStepToken(index: number, field: TemplateField, token: OrganizeToken): void {
    const step = this.formSteps()[index];
    if (!step || step.kind !== ORGANIZE_STEP) {
      return;
    }
    const property = field === 'folder' ? 'folderTemplate' : 'nameTemplate';
    const current = step[property];
    this.setStepField(index, property, `${current}{${token}}`);
  }

  async chooseStepTargetFolder(index: number): Promise<void> {
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }
    this.setStepField(index, 'targetDir', directory);
    this.formError.set('');
  }

  private setStepField<K extends keyof FormStep>(
    index: number,
    field: K,
    value: FormStep[K],
  ): void {
    this.formSteps.update((steps) =>
      steps.map((step, position) =>
        position === index ? { ...step, [field]: value } : step,
      ),
    );
    this.formError.set('');
  }

  stepRecipeInvalid(index: number): boolean {
    const step = this.formSteps()[index];
    return (
      this.formAttempted() &&
      step?.kind === RECIPE_STEP &&
      step.recipeId.trim().length === 0
    );
  }

  stepTargetInvalid(index: number): boolean {
    const step = this.formSteps()[index];
    return (
      this.formAttempted() &&
      step?.kind === ORGANIZE_STEP &&
      step.targetDir.trim().length === 0
    );
  }

  stepFolderIssue(index: number): TemplateIssue | null {
    const step = this.formSteps()[index];
    if (!step || step.kind !== ORGANIZE_STEP) {
      return null;
    }
    return this.inspectFolderTemplate(step.folderTemplate);
  }

  stepNameIssue(index: number): TemplateIssue | null {
    const step = this.formSteps()[index];
    if (!step || step.kind !== ORGANIZE_STEP) {
      return null;
    }
    return this.inspectNameTemplate(step.nameTemplate);
  }

  stepFolderInvalid(index: number): boolean {
    const step = this.formSteps()[index];
    if (!step || step.kind !== ORGANIZE_STEP) {
      return false;
    }
    return (
      this.stepFolderIssue(index) !== null &&
      (this.formAttempted() || step.folderTemplate.trim().length > 0)
    );
  }

  stepNameInvalid(index: number): boolean {
    const step = this.formSteps()[index];
    if (!step || step.kind !== ORGANIZE_STEP) {
      return false;
    }
    return (
      this.stepNameIssue(index) !== null &&
      (this.formAttempted() || step.nameTemplate.trim().length > 0)
    );
  }

  stepFolderError(index: number): string {
    return this.issueMessage(this.stepFolderIssue(index));
  }

  stepNameError(index: number): string {
    return this.issueMessage(this.stepNameIssue(index));
  }

  onDocumentDraftInput(event: Event): void {
    this.formDocumentDraft.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.contentEntryError.set('');
  }

  onOcrDraftInput(event: Event): void {
    this.formOcrDraft.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
    this.contentEntryError.set('');
  }

  onMinSizeInput(event: Event): void {
    this.formMinSizeText.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  onMaxSizeInput(event: Event): void {
    this.formMaxSizeText.set(
      (event.target as HTMLInputElement | null)?.value ?? '',
    );
  }

  onMinSizeUnitChange(event: Event): void {
    this.formMinSizeUnit.set(this.sizeUnit(event));
  }

  onMaxSizeUnitChange(event: Event): void {
    this.formMaxSizeUnit.set(this.sizeUnit(event));
  }

  addDocumentCondition(event?: Event): void {
    event?.preventDefault();
    const condition = this.formDocumentDraft().trim();
    if (!this.addContentCondition(this.formDocumentText, condition)) {
      return;
    }
    this.formDocumentText.update((conditions) => [...conditions, condition]);
    this.formDocumentDraft.set('');
  }

  addOcrCondition(event?: Event): void {
    event?.preventDefault();
    const condition = this.formOcrDraft().trim();
    if (!this.addContentCondition(this.formOcrText, condition)) {
      return;
    }
    this.formOcrText.update((conditions) => [...conditions, condition]);
    this.formOcrDraft.set('');
  }

  removeDocumentCondition(index: number): void {
    this.formDocumentText.update((conditions) =>
      conditions.filter((_, position) => position !== index),
    );
  }

  removeOcrCondition(index: number): void {
    this.formOcrText.update((conditions) =>
      conditions.filter((_, position) => position !== index),
    );
  }

  async chooseWatchFolder(): Promise<void> {
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }
    this.formWatchDir.set(directory);
    this.formError.set('');
  }

  async chooseOutputFolder(): Promise<void> {
    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }
    this.formOutputDir.set(directory);
  }

  clearOutputFolder(): void {
    this.formOutputDir.set('');
  }

  templateName(template: AutomationTemplate): string {
    return this.i18n.tOr(
      `automations.template.${template.id}.name`,
      template.name,
    );
  }

  templateDescription(template: AutomationTemplate): string {
    return this.i18n.tOr(
      `automations.template.${template.id}.description`,
      template.description,
    );
  }

  templateRuleLabel(
    template: AutomationTemplate,
    rule: AutomationTemplateRule,
  ): string {
    const recipeId = (rule.steps ?? []).find(
      (step) => step.type === RECIPE_STEP,
    )?.recipeId;
    const key = this.templateRuleNameKey(template.id, recipeId ?? '');
    return key ? this.i18n.t(key) : rule.name;
  }

  templateDescriptorSteps(descriptor: AutomationTemplateRule): string {
    return (descriptor.steps ?? [])
      .map((step) =>
        step.type === RECIPE_STEP
          ? this.recipeNameById(step.recipeId)
          : `${this.i18n.t('automations.step.organize')} → ${this.folderTemplateLabel(step.targetDir)}`,
      )
      .join(' · ');
  }

  templateDescriptorExtensions(
    descriptor: AutomationTemplateRule,
  ): string {
    return (descriptor.extensions ?? []).join(' · ');
  }

  templateRuleStepsLabel(rule: AutomationRule): string {
    return (rule.steps ?? [])
      .map((step) =>
        step.type === RECIPE_STEP
          ? this.recipeNameById(step.recipeId)
          : `${this.i18n.t('automations.step.organize')} → ${this.ruleStepTarget(step)}`,
      )
      .join(' · ');
  }

  templateRuleDestination(rule: AutomationRule): string {
    const organize = (rule.steps ?? []).find(
      (step) => step.type === ORGANIZE_STEP,
    );
    if (organize?.targetDir) {
      return organize.targetDir;
    }
    return rule.outputDir?.trim() || this.i18n.t('automations.form.nextToSource');
  }

  templateWarningList(): string[] {
    return this.templateWarnings();
  }

  isActiveTemplate(template: AutomationTemplate): boolean {
    return this.activeTemplateId() === template.id;
  }

  async chooseTemplateFolder(template: AutomationTemplate): Promise<void> {
    if (this.templateInstalling() || this.templatePreviewLoading()) {
      return;
    }

    const directory = (await this.wailsService.openDirectoryDialog()).trim();
    if (!directory) {
      return;
    }

    this.activeTemplateId.set(template.id);
    this.templateFolder.set(directory);
    this.templateRules.set([]);
    this.templateWarnings.set([]);
    this.templateError.set('');
    await this.previewTemplate(template, directory);
  }

  async installTemplate(template: AutomationTemplate): Promise<void> {
    if (this.templateInstalling() || this.templatePreviewLoading()) {
      return;
    }
    const folder = this.templateFolder();
    if (!folder) {
      this.templateError.set(
        this.i18n.t('automations.template.folderRequired'),
      );
      return;
    }

    this.templateInstalling.set(true);
    this.templateError.set('');
    const response: InstallAutomationTemplateResponse =
      await this.wailsService.installAutomationTemplate({
        templateId: template.id,
        folder,
        ruleNames: this.templateRuleNames(template),
      });
    this.templateInstalling.set(false);

    if (!response.success) {
      this.templateError.set(
        this.friendlyMessage(
          response.message,
          this.i18n.t('automations.error.templateInstall'),
        ),
      );
      return;
    }

    this.activeTemplateId.set('');
    this.templateFolder.set('');
    this.templateRules.set([]);
    this.templateWarnings.set([]);
    await this.refreshRules();
    this.setAction(
      'success',
      this.i18n.t('automations.success.templateInstalled', {
        count: response.rules.length,
      }),
    );
  }

  private async previewTemplate(
    template: AutomationTemplate,
    folder: string,
  ): Promise<void> {
    this.templatePreviewLoading.set(true);
    const response: PreviewAutomationTemplateResponse =
      await this.wailsService.previewAutomationTemplate({
        templateId: template.id,
        folder,
        ruleNames: this.templateRuleNames(template),
      });
    this.templatePreviewLoading.set(false);

    if (
      this.activeTemplateId() !== template.id ||
      this.templateFolder() !== folder
    ) {
      return;
    }
    if (!response.success) {
      this.templateRules.set([]);
      this.templateWarnings.set([]);
      this.templateError.set(
        this.friendlyMessage(
          response.message,
          this.i18n.t('automations.error.templatePreview'),
        ),
      );
      return;
    }

    this.templateRules.set(response.rules ?? []);
    this.templateWarnings.set(response.warnings ?? []);
    this.templateError.set('');
  }

  private templateRuleNames(template: AutomationTemplate): string[] {
    return template.rules.map((rule) => {
      const recipeId = (rule.steps ?? []).find(
        (step) => step.type === RECIPE_STEP,
      )?.recipeId;
      const key = this.templateRuleNameKey(template.id, recipeId ?? '');
      return key ? this.i18n.t(key) : rule.name;
    });
  }

  private templateRuleNameKey(
    templateId: string,
    recipeId: string,
  ): TranslationKey | null {
    const byRecipe: Record<string, TranslationKey> = {
      'recipe.scan_to_pdf':
        'automations.template.scannedDocuments.imagesName',
      'recipe.clean_scan':
        'automations.template.scannedDocuments.pdfsName',
    };
    if (templateId !== 'scanned-documents') {
      return null;
    }

    return byRecipe[recipeId] ?? null;
  }

  async preview(): Promise<void> {
    if (this.previewLoading() || this.saving()) {
      return;
    }

    this.formAttempted.set(true);
    this.previewError.set('');

    if (!this.hasOrganizeStep()) {
      this.previewError.set(this.i18n.t('automations.organize.noOrganizeStep'));
      return;
    }

    const validationError = this.previewValidationError();
    if (validationError.length > 0) {
      this.previewError.set(validationError);
      return;
    }

    this.previewLoading.set(true);
    const response: AutomationOrganizePreviewResponse =
      await this.wailsService.previewAutomationRule(this.buildPayload());
    this.previewLoading.set(false);

    if (!response.success) {
      this.previewMoves.set([]);
      this.previewSteps.set([]);
      this.previewWarnings.set([]);
      this.previewStored.set(false);
      this.lastPreviewKey.set('');
      this.previewError.set(
        this.friendlyMessage(
          response.message,
          this.i18n.t('automations.error.preview'),
        ),
      );
      return;
    }

    const key = this.formConfigKey();
    const moves = response.moves ?? [];
    const steps =
      response.steps && response.steps.length > 0
        ? response.steps
        : [
            {
              stepIndex: 0,
              targetDir: response.targetDir ?? '',
              moves,
              warnings: [],
            },
          ];
    this.previewMoves.set(moves);
    this.previewSteps.set(steps);
    this.previewWarnings.set([...(response.warnings ?? [])]);
    this.previewContentConditionsDeferred.set(
      response.contentConditionsDeferred === true,
    );
    this.previewContentTokensDeferred.set(
      response.contentTokensDeferred === true,
    );
    this.previewStored.set(response.previewStored === true);
    this.previewExpanded.set(false);
    this.previewError.set('');
    this.lastPreviewKey.set(key);

    if (response.previewStored === true) {
      // The server stored the hash on the saved rule; this exact configuration
      // is now what the enable gate compares against.
      this.storedPreviewKey.set(key);
      await this.refreshRules();
      this.setAction('success', this.i18n.t('automations.success.previewStored'));
    }
  }

  togglePreviewList(): void {
    this.previewExpanded.update((expanded) => !expanded);
  }

  async save(): Promise<void> {
    if (this.saving()) {
      return;
    }

    this.formAttempted.set(true);
    this.formError.set('');

    if (this.formName().trim().length === 0) {
      this.formError.set(this.i18n.t('automations.validation.name'));
      return;
    }
    if (this.formWatchDir().trim().length === 0) {
      this.formError.set(this.i18n.t('automations.validation.watchFolder'));
      return;
    }
    const stepsError = this.stepsValidationError();
    if (stepsError.length > 0) {
      this.formError.set(stepsError);
      return;
    }
    const patternsError = this.patternsError();
    if (patternsError.length > 0) {
      this.formError.set(patternsError);
      return;
    }
    const contentError = this.contentError();
    if (contentError.length > 0) {
      this.formError.set(contentError);
      return;
    }

    this.saving.set(true);
    const response = await this.wailsService.saveAutomationRule(
      this.buildPayload(),
    );
    this.saving.set(false);

    if (!response.success) {
      this.formError.set(
        this.friendlyMessage(
          response.message,
          this.i18n.t('automations.error.save'),
        ),
      );
      return;
    }

    this.closeForm();
    await this.refreshRules();
    this.setAction('success', this.i18n.t('automations.success.saved'));
  }

  async toggleRule(rule: AutomationRule): Promise<void> {
    if (this.saving()) {
      return;
    }

    // Mirrors the server gate: never ask to enable a rule containing organize
    // steps whose current settings have no stored preview.
    if (this.toggleBlocked(rule)) {
      this.setAction('danger', this.ruleGateMessage(rule));
      return;
    }

    this.saving.set(true);
    const response = await this.wailsService.setAutomationRuleEnabled(
      rule.id,
      !rule.enabled,
    );
    this.saving.set(false);

    if (!response.success) {
      this.setAction(
        'danger',
        this.friendlyMessage(
          response.message,
          this.i18n.t('automations.error.update'),
        ),
      );
      return;
    }

    await this.refreshRules();
    this.setAction(
      'success',
      this.i18n.t(
        rule.enabled
          ? 'automations.success.disabled'
          : 'automations.success.enabled',
      ),
    );
  }

  requestDelete(rule: AutomationRule): void {
    this.confirmDeleteId.set(rule.id);
  }

  cancelDelete(): void {
    this.confirmDeleteId.set('');
  }

  requestClearRuns(): void {
    if (this.runsLoading() || this.runs().length === 0) {
      return;
    }
    this.confirmClearRuns.set(true);
  }

  cancelClearRuns(): void {
    this.confirmClearRuns.set(false);
  }

  async clearRuns(): Promise<void> {
    if (this.runsLoading()) {
      return;
    }

    this.runsLoading.set(true);
    const response = await this.wailsService.clearAutomationRuns();
    this.runsLoading.set(false);
    this.confirmClearRuns.set(false);

    if (!response.success) {
      this.setAction(
        'danger',
        this.friendlyMessage(
          response.message,
          this.i18n.t('automations.error.clearRuns'),
        ),
      );
      return;
    }

    this.runs.set([]);
    this.setAction('success', this.i18n.t('automations.success.runsCleared'));
  }

  async deleteRule(rule: AutomationRule): Promise<void> {
    if (this.saving()) {
      return;
    }

    this.saving.set(true);
    const response = await this.wailsService.deleteAutomationRule(rule.id);
    this.saving.set(false);
    this.confirmDeleteId.set('');

    if (!response.success) {
      this.setAction(
        'danger',
        this.friendlyMessage(
          response.message,
          this.i18n.t('automations.error.delete'),
        ),
      );
      return;
    }

    await this.refreshRules();
    this.setAction('success', this.i18n.t('automations.success.deleted'));
  }

  private buildPayload(): AutomationRule {
    const base = this.editingRule();

    return {
      ...(base ?? {
        id: '',
        name: '',
        enabled: true,
        watchDir: '',
        steps: [],
        createdAt: 0,
      }),
      name: this.formName().trim(),
      // The gate mirrors the server: a configuration without a stored preview
      // is saved disabled instead of being sent as enabled and silently reverted.
      enabled: this.formEnabled() && !this.enableGateActive(),
      watchDir: this.formWatchDir().trim(),
      steps: this.formSteps().map((step) => this.stepPayload(step)),
      extensions: this.parseExtensions(this.formExtensionsText()),
      recursive: this.formRecursive(),
      patterns: this.parsePatterns(this.formPatternsText()),
      documentTextContains: [...this.formDocumentText()],
      ocrTextContains: [...this.formOcrText()],
      minSizeBytes:
        this.sizeBytes(this.formMinSizeText(), this.formMinSizeUnit()) ?? 0,
      maxSizeBytes:
        this.sizeBytes(this.formMaxSizeText(), this.formMaxSizeUnit()) ?? 0,
      outputDir: this.hasRecipeStep() ? this.formOutputDir().trim() : '',
      deleteSource: this.formDeleteSource(),
    };
  }

  private makeRecipeStep(
    recipeId: string,
    extraOptions: Record<string, unknown> | undefined,
  ): FormStep {
    const fields =
      this.recipes().find((recipe) => recipe.id === recipeId)?.optionSchema ??
      [];
    return {
      kind: RECIPE_STEP,
      recipeId,
      optionValues: optionInitialValues(fields, extraOptions),
      extraOptions: extraOptions ? { ...extraOptions } : {},
      targetDir: '',
      folderTemplate: '',
      nameTemplate: '',
      collisionPolicy: COLLISION_SKIP,
    };
  }

  private stepToForm(step: AutomationStep): FormStep {
    if (step.type === ORGANIZE_STEP) {
      return {
        kind: ORGANIZE_STEP,
        recipeId: '',
        optionValues: {},
        extraOptions: {},
        targetDir: step.targetDir ?? '',
        folderTemplate: step.folderTemplate ?? '',
        nameTemplate: step.nameTemplate ?? '',
        collisionPolicy:
          step.collisionPolicy === COLLISION_SUFFIX
            ? COLLISION_SUFFIX
            : COLLISION_SKIP,
      };
    }

    const recipeId = (step.recipeId ?? '').trim();
    const fields =
      this.recipes().find((recipe) => recipe.id === recipeId)?.optionSchema ??
      [];
    const saved = (step.options ?? {}) as Record<string, unknown>;
    const declared = new Set(fields.map((field) => field.key));
    const extraOptions: Record<string, unknown> = {};
    for (const [key, value] of Object.entries(saved)) {
      if (!declared.has(key)) {
        extraOptions[key] = value;
      }
    }
    return {
      kind: RECIPE_STEP,
      recipeId,
      optionValues: optionInitialValues(fields, saved),
      extraOptions,
      targetDir: '',
      folderTemplate: '',
      nameTemplate: '',
      collisionPolicy: COLLISION_SKIP,
    };
  }

  private stepPayload(step: FormStep): AutomationStep {
    if (step.kind === ORGANIZE_STEP) {
      return {
        type: ORGANIZE_STEP,
        targetDir: step.targetDir.trim(),
        folderTemplate: step.folderTemplate.trim(),
        nameTemplate: step.nameTemplate.trim(),
        collisionPolicy: step.collisionPolicy,
      };
    }

    const fields = this.formStepOptionFields(step);
    const options: Record<string, unknown> = { ...step.extraOptions };
    for (const [key, value] of Object.entries(
      optionRequestValues(fields, step.optionValues),
    )) {
      options[key] = value;
    }
    return {
      type: RECIPE_STEP,
      recipeId: step.recipeId.trim(),
      ...(Object.keys(options).length > 0 ? { options } : {}),
    };
  }

  private addContentCondition(
    list: () => string[],
    condition: string,
  ): boolean {
    if (condition.length === 0) {
      this.contentEntryError.set(
        this.i18n.t('automations.validation.conditionEmpty'),
      );
      return false;
    }
    if (list().length >= MAX_CONTENT_CONDITIONS) {
      this.contentEntryError.set(
        this.i18n.t('automations.validation.conditionLimit'),
      );
      return false;
    }
    if (condition.length > MAX_CONTENT_CONDITION_LENGTH) {
      this.contentEntryError.set(
        this.i18n.t('automations.validation.conditionTooLong'),
      );
      return false;
    }
    const duplicate = list().some(
      (existing) => existing.toLowerCase() === condition.toLowerCase(),
    );
    if (duplicate) {
      this.contentEntryError.set(
        this.i18n.t('automations.validation.conditionDuplicate'),
      );
      return false;
    }

    this.contentEntryError.set('');

    return true;
  }

  private sizeUnit(event: Event): SizeUnit {
    const value = (event.target as HTMLSelectElement | null)?.value ?? '';

    return value === 'mib' ? 'mib' : 'kib';
  }

  /** Parses a whole-number amount into bytes; empty is zero, invalid is null. */
  private sizeBytes(value: string, unit: SizeUnit): number | null {
    const trimmed = value.trim();
    if (trimmed.length === 0) {
      return 0;
    }
    if (!/^\d+$/.test(trimmed)) {
      return null;
    }
    const bytes = Number(trimmed) * SIZE_UNIT_BYTES[unit];

    return Number.isSafeInteger(bytes) ? bytes : null;
  }

  /** Picks the largest whole unit so an edited rule keeps the same value. */
  private sizeDisplay(bytes: number | undefined): {
    text: string;
    unit: SizeUnit;
  } {
    if (!bytes || bytes <= 0) {
      return { text: '', unit: 'kib' };
    }
    if (bytes % SIZE_UNIT_BYTES.mib === 0) {
      return { text: String(bytes / SIZE_UNIT_BYTES.mib), unit: 'mib' };
    }
    if (bytes % SIZE_UNIT_BYTES.kib === 0) {
      return { text: String(bytes / SIZE_UNIT_BYTES.kib), unit: 'kib' };
    }

    return { text: String(Math.ceil(bytes / SIZE_UNIT_BYTES.kib)), unit: 'kib' };
  }

  private resetContentForm(): void {
    this.formDocumentText.set([]);
    this.formDocumentDraft.set('');
    this.formOcrText.set([]);
    this.formOcrDraft.set('');
    this.formMinSizeText.set('');
    this.formMinSizeUnit.set('kib');
    this.formMaxSizeText.set('');
    this.formMaxSizeUnit.set('kib');
    this.contentEntryError.set('');
  }

  private applyCapabilities(
    response: Awaited<ReturnType<Wails['getLocalCapabilities']>> | null,
  ): void {
    // A failed probe in the browser preview leaves the defaults alone; the
    // backend still returns the typed dependency error if a rule is enabled.
    if (!response || response.success === false) {
      return;
    }
    const available = (id: string): boolean =>
      (response.checks ?? []).some(
        (check) => check.id === id && check.available === true,
      );
    const pdfToText = available('pdftotext');
    const tesseract = available('tesseract');
    const pdftoppm = available('pdftoppm');
    this.documentTextAvailable.set(pdfToText);
    this.tesseractAvailable.set(tesseract);
    this.pdftoppmAvailable.set(pdftoppm);
    this.ocrAvailable.set(tesseract && pdftoppm);
  }

  private parseExtensions(value: string): string[] {
    const parsed = value
      .split(/[\s,]+/)
      .map((part) => part.trim().toLowerCase().replace(/^\.+/, ''))
      .filter((part) => part.length > 0);

    return Array.from(new Set(parsed));
  }

  /**
   * Patterns are comma-separated because a file name may contain spaces, and
   * the values are matched literally against the base name.
   */
  private parsePatterns(value: string): string[] {
    const parsed = value
      .split(',')
      .map((part) => part.trim())
      .filter((part) => part.length > 0);

    return Array.from(new Set(parsed));
  }

  /** A '[' with no closing ']' can never match, so flag it inline. */
  private unclosedCharacterClass(pattern: string): boolean {
    let open = false;
    for (const character of pattern) {
      if (character === '[' && !open) {
        open = true;
      } else if (character === ']' && open) {
        open = false;
      }
    }

    return open;
  }

  private previewValidationError(): string {
    if (this.formName().trim().length === 0) {
      return this.i18n.t('automations.validation.name');
    }
    if (this.formWatchDir().trim().length === 0) {
      return this.i18n.t('automations.validation.watchFolder');
    }
    const contentError = this.contentError();
    if (contentError.length > 0) {
      return contentError;
    }

    return this.stepsValidationError();
  }

  private stepsValidationError(): string {
    const steps = this.formSteps();
    if (steps.length === 0) {
      return this.i18n.t('automations.validation.stepsRequired');
    }
    if (steps.length > MAX_STEPS) {
      return this.i18n.t('automations.validation.stepLimit');
    }
    for (let index = 0; index < steps.length; index += 1) {
      const step = steps[index];
      if (step.kind === RECIPE_STEP) {
        if (step.recipeId.trim().length === 0) {
          return this.i18n.t('automations.validation.recipeAtStep', {
            step: index + 1,
          });
        }
        continue;
      }
      if (step.targetDir.trim().length === 0) {
        return this.i18n.t('automations.validation.targetFolderAtStep', {
          step: index + 1,
        });
      }
      const folderIssue = this.stepFolderIssue(index);
      if (folderIssue) {
        return this.issueMessage(folderIssue);
      }
      const nameIssue = this.stepNameIssue(index);
      if (nameIssue) {
        return this.issueMessage(nameIssue);
      }
    }

    return '';
  }

  /**
   * The backend parses a template into literals and tokens, rejecting a stray
   * brace and an unknown token before any structural rule. The same order is
   * used here so the inline message is the one the save would return.
   */
  private tokenIssue(template: string): TemplateIssue | null {
    const available = ORGANIZE_TOKENS.map((token) => `{${token}}`).join(', ');
    for (let index = 0; index < template.length; index += 1) {
      const character = template[index];
      if (character === '{') {
        const end = template.indexOf('}', index + 1);
        if (end < 0) {
          return { key: 'automations.validation.templateUnclosedBrace' };
        }
        const token = template.slice(index + 1, end);
        if (!ORGANIZE_TOKENS.includes(token as OrganizeToken)) {
          return {
            key: 'automations.validation.templateUnknownToken',
            params: { token, tokens: available },
          };
        }
        index = end;
        continue;
      }
      if (character === '}') {
        return { key: 'automations.validation.templateStrayBrace' };
      }
    }

    return null;
  }

  private templateUsesContentTokens(template: string): boolean {
    for (const token of CONTENT_TOKENS) {
      if (template.includes(`{${token}}`)) {
        return true;
      }
    }
    return false;
  }

  private inspectFolderTemplate(template: string): TemplateIssue | null {
    const tokenIssue = this.tokenIssue(template);
    if (tokenIssue) {
      return tokenIssue;
    }

    const trimmed = template.trim();
    if (trimmed.length === 0) {
      return null;
    }
    if (trimmed.startsWith('/') || trimmed.startsWith('\\')) {
      return { key: 'automations.validation.folderTemplateAbsolute' };
    }
    for (const segment of trimmed.replace(/\\/g, '/').split('/')) {
      const value = segment.trim();
      if (value.length === 0) {
        return { key: 'automations.validation.folderTemplateEmptySegment' };
      }
      if (value === '.' || value === '..') {
        return { key: 'automations.validation.folderTemplateDotSegment' };
      }
      if (value.includes(':')) {
        return { key: 'automations.validation.folderTemplateColon' };
      }
    }

    return null;
  }

  private inspectNameTemplate(template: string): TemplateIssue | null {
    const tokenIssue = this.tokenIssue(template);
    if (tokenIssue) {
      return tokenIssue;
    }
    if (/[\\/]/.test(template)) {
      return { key: 'automations.validation.nameTemplateSeparator' };
    }
    const trimmed = template.trim();
    if (trimmed === '.' || trimmed === '..') {
      return { key: 'automations.validation.nameTemplateDot' };
    }

    return null;
  }

  private issueMessage(issue: TemplateIssue | null): string {
    return issue ? this.i18n.t(issue.key, issue.params) : '';
  }

  private resetPreview(): void {
    this.previewMoves.set([]);
    this.previewSteps.set([]);
    this.previewWarnings.set([]);
    this.previewContentConditionsDeferred.set(false);
    this.previewContentTokensDeferred.set(false);
    this.previewStored.set(false);
    this.previewError.set('');
    this.previewExpanded.set(false);
    this.lastPreviewKey.set('');
    this.storedPreviewKey.set('');
  }

  private enableGateHintKey(): TranslationKey {
    if (this.previewStale()) {
      return 'automations.organize.gateChanged';
    }
    if (this.lastPreviewKey().length > 0 && !this.previewStored()) {
      return 'automations.organize.gateNotStored';
    }
    if (!this.editingId()) {
      return 'automations.organize.gateSaveFirst';
    }

    return 'automations.organize.gatePreview';
  }

  private configKeyFromPayloadSteps(
    steps: AutomationStep[],
    config: {
      watchDir: string;
      extensions: string[];
      recursive: boolean;
      patterns: string[];
      outputDir: string;
      deleteSource: boolean;
      documentTextContains: string[];
      ocrTextContains: string[];
      minSizeBytes: number;
      maxSizeBytes: number;
    },
  ): string {
    const normalizedSteps = steps.map((step) => {
      if (step.type === ORGANIZE_STEP) {
        return {
          type: ORGANIZE_STEP,
          targetDir: this.normalizeDirectory(step.targetDir ?? ''),
          folderTemplate: (step.folderTemplate ?? '').trim(),
          nameTemplate: (step.nameTemplate ?? '').trim(),
          collisionPolicy:
            step.collisionPolicy === COLLISION_SUFFIX
              ? COLLISION_SUFFIX
              : COLLISION_SKIP,
        };
      }
      const options = step.options ?? {};
      return {
        type: RECIPE_STEP,
        recipeId: (step.recipeId ?? '').trim(),
        ...(Object.keys(options).length > 0 ? { options } : {}),
      };
    });

    return this.stableStringify({
      watchDir: this.normalizeDirectory(config.watchDir),
      extensions: [...config.extensions].sort(),
      recursive: config.recursive === true,
      patterns: [...config.patterns].sort(),
      outputDir: this.normalizeDirectory(config.outputDir),
      deleteSource: config.deleteSource === true,
      documentTextContains: [...config.documentTextContains].sort(),
      ocrTextContains: [...config.ocrTextContains].sort(),
      minSizeBytes: config.minSizeBytes ?? 0,
      maxSizeBytes: config.maxSizeBytes ?? 0,
      steps: normalizedSteps,
    });
  }

  private ruleConfigKey(rule: AutomationRule): string {
    const steps = (rule.steps ?? []).map((step) =>
      this.stepPayload(this.stepToForm(step)),
    );
    return this.configKeyFromPayloadSteps(steps, {
      watchDir: rule.watchDir ?? '',
      extensions: this.parseExtensions((rule.extensions ?? []).join(', ')),
      recursive: rule.recursive === true,
      patterns: this.parsePatterns((rule.patterns ?? []).join(', ')),
      outputDir: rule.outputDir ?? '',
      deleteSource: rule.deleteSource === true,
      documentTextContains: [...(rule.documentTextContains ?? [])],
      ocrTextContains: [...(rule.ocrTextContains ?? [])],
      minSizeBytes: rule.minSizeBytes ?? 0,
      maxSizeBytes: rule.maxSizeBytes ?? 0,
    });
  }

  private stableStringify(value: unknown): string {
    if (Array.isArray(value)) {
      return `[${value.map((item) => this.stableStringify(item)).join(',')}]`;
    }
    if (value && typeof value === 'object') {
      const entries = Object.entries(value as Record<string, unknown>)
        .filter(([, entry]) => entry !== undefined)
        .sort(([left], [right]) => (left < right ? -1 : left > right ? 1 : 0));
      return `{${entries
        .map(
          ([key, entry]) =>
            `${JSON.stringify(key)}:${this.stableStringify(entry)}`,
        )
        .join(',')}}`;
    }
    return JSON.stringify(value ?? null);
  }

  private normalizeDirectory(path: string): string {
    return path.trim().replace(/[\\/]+$/, '');
  }

  /** True when the final segment stem ends with the planner's -N suffix. */
  private hasCollisionSuffix(destination: string): boolean {
    const segment = destination.split(/[\\/]/).pop() ?? '';
    const dot = segment.lastIndexOf('.');
    const stem = dot > 0 ? segment.slice(0, dot) : segment;

    return /-\d+$/.test(stem);
  }

  /**
   * The planner only appends a suffix when the step policy asks for it, so a
   * template-produced "-2" never claims a collision rename under skip.
   */
  private previewUsesSuffix(
    move: OrganizePlannedMove,
    stepIndex?: number,
  ): boolean {
    if (move.action !== 'move') {
      return false;
    }
    const steps = this.formSteps();
    let policy: CollisionPolicy = COLLISION_SKIP;
    if (stepIndex && stepIndex > 0) {
      const step = steps[stepIndex - 1];
      if (step?.kind === ORGANIZE_STEP) {
        policy = step.collisionPolicy;
      }
    } else if (
      steps.some(
        (step) =>
          step.kind === ORGANIZE_STEP &&
          step.collisionPolicy === COLLISION_SUFFIX,
      )
    ) {
      policy = COLLISION_SUFFIX;
    }
    if (policy !== COLLISION_SUFFIX) {
      return false;
    }

    return this.hasCollisionSuffix(move.destination ?? '');
  }

  private async refreshRules(): Promise<void> {
    const [rulesResponse, statusResponse] = await Promise.all([
      this.wailsService.listAutomationRules(),
      this.wailsService.getAutomationStatus(),
    ]);

    if (rulesResponse.success) {
      this.rules.set(rulesResponse.rules ?? []);
      this.errorMessage.set('');
    } else {
      this.setError(rulesResponse.message);
    }

    this.applyStatusResponse(statusResponse);
  }

  private applyRulesResponse(response: ListAutomationRulesResponse): void {
    if (response.success) {
      this.rules.set(response.rules ?? []);
      return;
    }
    this.setError(response.message);
  }

  private applyStatusResponse(response: AutomationStatusResponse): void {
    if (response.success) {
      this.status.set(response);
    }
  }

  private applyRunsResponse(response: ListAutomationRunsResponse): void {
    if (response.success) {
      this.runs.set(response.runs ?? []);
      return;
    }

    this.runs.set([]);
    this.errorMessage.set(
      this.friendlyMessage(
        response.message,
        this.i18n.t('automations.error.runsUnavailable'),
      ),
    );
  }

  private applyTemplatesResponse(
    response: ListAutomationTemplatesResponse,
  ): void {
    if (response.success) {
      this.templates.set(response.templates ?? []);
      return;
    }

    this.templates.set([]);
  }

  private setError(message: string): void {
    this.errorMessage.set(
      this.friendlyMessage(
        message,
        this.i18n.t('automations.error.rulesUnavailable'),
      ),
    );
  }

  private friendlyMessage(message: string, fallback: string): string {
    const trimmed = message?.trim() ?? '';
    const technical = /wails\/runtime|Cannot POST|<!DOCTYPE/i.test(trimmed);

    return trimmed.length > 0 &&
      trimmed.length <= 200 &&
      !technical &&
      !/[<>]/.test(trimmed)
      ? trimmed
      : fallback;
  }

  private setAction(tone: ActionTone, text: string): void {
    this.actionMessage.set({ tone, text });
  }

  /**
   * Live events can be replayed for a rule this page no longer lists, so unknown
   * ids are ignored instead of creating phantom last-run state.
   */
  private applyRunEvent(event: AutomationRunEvent): void {
    if (!event || typeof event.ruleId !== 'string' || event.ruleId.length === 0) {
      return;
    }

    const target = this.rules().find((rule) => rule.id === event.ruleId);
    if (!target) {
      return;
    }

    const at = event.at > 0 ? event.at : Date.now();
    // ReplaySubject can replay an older event when the page opens; never let it
    // overwrite a newer persisted/summary last run.
    if ((target.lastRunAt ?? 0) > at) {
      return;
    }

    const outputs = Array.isArray(event.outputs) ? [...event.outputs] : [];

    this.rules.update((rules) =>
      rules.map((rule) =>
        rule.id === event.ruleId
          ? {
              ...rule,
              lastRunAt: at,
              lastStatus: event.status,
              lastMessage: event.message ?? '',
              lastFile: event.filePath ?? '',
              lastOutputs: outputs,
            }
          : rule,
      ),
    );

    this.status.update((current) => {
      if (current && (current.lastRunAt ?? 0) > at) {
        return current;
      }

      const rules = this.rules();
      const base: AutomationStatusResponse = current ?? {
        success: true,
        message: '',
        totalRules: rules.length,
        activeRules: rules.filter((rule) => rule.enabled).length,
      };

      return {
        ...base,
        totalRules: rules.length,
        activeRules: rules.filter(
          (rule) => rule.runtimeStatus === 'watching',
        ).length,
        lastRunAt: at,
        lastStatus: event.status,
        lastMessage: event.message ?? '',
        lastFile: event.filePath ?? '',
      };
    });

    if (!TERMINAL_RUN_STATUSES.has(event.status)) {
      return;
    }

    const record: AutomationRunRecord = {
      id: `live-${at}-${event.ruleId}`,
      ruleId: event.ruleId,
      ruleName: event.ruleName || target.name,
      filePath: event.filePath ?? '',
      status: event.status,
      message: event.message ?? '',
      outputs,
      steps: event.steps ? event.steps.map((step) => ({ ...step })) : [],
      at,
    };

    this.runs.update((runs) => {
      if (runs.some((run) => run.id === record.id)) {
        return runs;
      }
      return [record, ...runs].slice(0, RUN_HISTORY_LIMIT);
    });
  }
}
