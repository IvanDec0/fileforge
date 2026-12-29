import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  type MockedObject,
  vi,
} from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Subject } from 'rxjs';

import { Automations } from './automations';
import { I18nService } from '../../services/i18n.service';
import { PREFERENCES_STORAGE_KEY } from '../../services/preferences.service';
import {
  AutomationRule,
  AutomationRunEvent,
  AutomationRunRecord,
  AutomationStatusResponse,
  AutomationOrganizePreviewResponse,
  AutomationTemplate,
  InstallAutomationTemplateResponse,
  OrganizePlannedMove,
  PreviewAutomationTemplateResponse,
  Recipe,
  RecipeOptionKind,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

const LAST_RUN_AT = Date.now() - 2 * 60000;
const HISTORY_RUN_AT = Date.now() - 5 * 60000;

const EMAIL_RECIPE: Recipe = {
  id: 'recipe.email_pdf',
  name: 'Email PDF',
  description: 'Merge and compress PDFs for email.',
  category: 'documents',
  inputKind: 'pdf',
  acceptExtensions: ['pdf'],
  maxInputs: 0,
  steps: [],
  defaultTargetSizeBytes: 10485760,
  optionSchema: [
    {
      key: 'targetSizeBytes',
      label: 'Target size',
      kind: 'integer' as RecipeOptionKind,
      unit: 'MB',
      scale: 1048576,
      default: 10485760,
      help: 'Best effort target size.',
    },
  ],
  duplicable: false,
};

function sampleRule(overrides: Partial<AutomationRule> = {}): AutomationRule {
  return {
    id: 'rule_1',
    name: 'Inbox PDFs',
    enabled: true,
    watchDir: '/tmp/inbox',
    steps: [
      {
        type: 'recipe',
        recipeId: EMAIL_RECIPE.id,
        options: { targetSizeBytes: 10485760 },
      },
    ],
    extensions: ['pdf'],
    outputDir: '/tmp/out',
    createdAt: 1,
    lastRunAt: LAST_RUN_AT,
    lastStatus: 'success',
    lastMessage: 'Email PDF ready.',
    lastFile: '/tmp/inbox/a.pdf',
    lastOutputs: ['/tmp/out/a.pdf'],
    runtimeStatus: 'watching',
    ...overrides,
  };
}

function sampleStatus(
  overrides: Partial<AutomationStatusResponse> = {},
): AutomationStatusResponse {
  return {
    success: true,
    message: 'ok',
    totalRules: 1,
    activeRules: 1,
    lastRunAt: LAST_RUN_AT,
    lastStatus: 'success',
    lastMessage: 'Email PDF ready.',
    lastFile: '/tmp/inbox/a.pdf',
    ...overrides,
  };
}

function sampleRun(
  overrides: Partial<AutomationRunRecord> = {},
): AutomationRunRecord {
  return {
    id: 'run_1',
    ruleId: 'rule_1',
    ruleName: 'Inbox PDFs',
    filePath: '/tmp/inbox/history.pdf',
    status: 'success',
    message: 'Compressed for email.',
    outputs: ['/tmp/out/history.pdf'],
    steps: [
      {
        index: 1,
        type: 'recipe',
        name: 'Email PDF',
        status: 'success',
        message: 'Compressed for email.',
        outputs: ['/tmp/out/history.pdf'],
      },
      {
        index: 2,
        type: 'organize',
        name: 'Organize',
        status: 'success',
        message: 'Moved to /tmp/library/history.pdf.',
        outputs: ['/tmp/library/history.pdf'],
      },
    ],
    at: HISTORY_RUN_AT,
    ...overrides,
  };
}

/** An organize rule whose exact current settings were previewed. */
function sampleOrganizeRule(
  overrides: Partial<AutomationRule> = {},
): AutomationRule {
  return sampleRule({
    id: 'rule_organize',
    name: 'Sort downloads',
    steps: [
      {
        type: 'organize',
        targetDir: '/tmp/library',
        folderTemplate: '{year}/{month}',
        nameTemplate: '{name}-{date}{ext}',
        collisionPolicy: 'suffix',
      },
    ],
    extensions: ['pdf'],
    outputDir: '',
    previewHash: 'preview-hash-1',
    previewedAt: HISTORY_RUN_AT,
    lastMessage: 'Moved to /tmp/library/2026/11/a.pdf.',
    lastOutputs: ['/tmp/library/2026/11/a.pdf'],
    ...overrides,
  });
}

const SCANNED_TEMPLATE: AutomationTemplate = {
  id: 'scanned-documents',
  name: 'Scanned documents',
  description:
    'Watch a folder for new scans and turn them into searchable PDFs.',
  rules: [
    {
      name: 'Scanned images',
      extensions: ['png', 'jpg', 'jpeg', 'tif', 'tiff'],
      deleteSource: false,
      steps: [
        { type: 'recipe', recipeId: 'recipe.scan_to_pdf' },
        { type: 'organize', targetDir: 'scanned', collisionPolicy: 'suffix' },
      ],
    },
    {
      name: 'Scanned PDFs',
      extensions: ['pdf'],
      deleteSource: false,
      steps: [
        { type: 'recipe', recipeId: 'recipe.clean_scan' },
        { type: 'organize', targetDir: 'scanned', collisionPolicy: 'suffix' },
      ],
    },
  ],
};

function sampleTemplatePreview(
  overrides: Partial<PreviewAutomationTemplateResponse> = {},
): PreviewAutomationTemplateResponse {
  return {
    success: true,
    message: 'Ready to install 2 rules.',
    templateId: 'scanned-documents',
    folder: '/tmp/intake',
    rules: [
      sampleRule({
        id: '',
        name: 'Scanned images',
        enabled: false,
        watchDir: '/tmp/intake',
        outputDir: '',
        extensions: ['png', 'jpg', 'jpeg', 'tif', 'tiff'],
        steps: [
          { type: 'recipe', recipeId: 'recipe.scan_to_pdf' },
          {
            type: 'organize',
            targetDir: '/tmp/intake/scanned',
            collisionPolicy: 'suffix',
          },
        ],
        runtimeStatus: 'stopped',
        lastRunAt: 0,
        lastStatus: '',
        lastMessage: '',
        lastFile: '',
        lastOutputs: [],
      }),
      sampleRule({
        id: '',
        name: 'Scanned PDFs',
        enabled: false,
        watchDir: '/tmp/intake',
        outputDir: '',
        extensions: ['pdf'],
        steps: [
          { type: 'recipe', recipeId: 'recipe.clean_scan' },
          {
            type: 'organize',
            targetDir: '/tmp/intake/scanned',
            collisionPolicy: 'suffix',
          },
        ],
        runtimeStatus: 'stopped',
        lastRunAt: 0,
        lastStatus: '',
        lastMessage: '',
        lastFile: '',
        lastOutputs: [],
      }),
    ],
    warnings: [],
    ...overrides,
  };
}

function sampleInstall(
  overrides: Partial<InstallAutomationTemplateResponse> = {},
): InstallAutomationTemplateResponse {
  return {
    success: true,
    message: 'Installed 2 disabled rules.',
    templateId: 'scanned-documents',
    rules: sampleTemplatePreview().rules,
    warnings: [],
    ...overrides,
  };
}

function sampleMoves(): OrganizePlannedMove[] {
  return [
    {
      source: '/tmp/inbox/a.pdf',
      destination: '/tmp/library/2026/11/a.pdf',
      action: 'move',
      sizeBytes: 2048,
    },
    {
      source: '/tmp/inbox/b.pdf',
      destination: '/tmp/library/2026/11/b-2.pdf',
      action: 'move',
      sizeBytes: 1024,
    },
    {
      source: '/tmp/inbox/c.pdf',
      destination: '',
      action: 'skip',
      reason: 'The destination already exists, so the file was left in place.',
      sizeBytes: 10,
    },
  ];
}

function samplePreview(
  overrides: Partial<AutomationOrganizePreviewResponse> = {},
): AutomationOrganizePreviewResponse {
  return {
    success: true,
    message: 'Preview: 2 moves planned, 1 skip.',
    ruleId: 'rule_organize',
    targetDir: '/tmp/library',
    steps: [
      {
        stepIndex: 1,
        targetDir: '/tmp/library',
        moves: sampleMoves(),
        warnings: [],
      },
    ],
    warnings: [],
    moves: sampleMoves(),
    previewHash: 'preview-hash-1',
    previewStored: true,
    generatedAt: HISTORY_RUN_AT,
    ...overrides,
  };
}

describe('Automations', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<Automations>;
  let component: Automations;
  let wailsSpy: MockedObject<Wails>;
  let automationRunSubject: Subject<AutomationRunEvent>;

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function click(selector: string): void {
    const target = query<HTMLElement>(selector);
    if (!target) {
      throw new Error(`Missing element: ${selector}`);
    }
    target.click();
  }

  function setInput(selector: string, value: string): void {
    const input = query<HTMLInputElement>(selector);
    if (!input) {
      throw new Error(`Missing input: ${selector}`);
    }
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    detectChanges(fixture);
  }

  function setSelect(selector: string, value: string): void {
    const select = query<HTMLSelectElement>(selector);
    if (!select) {
      throw new Error(`Missing select: ${selector}`);
    }
    select.value = value;
    select.dispatchEvent(new Event('change', { bubbles: true }));
    detectChanges(fixture);
  }

  beforeEach(async () => {
    wailsSpy = {
      listAutomationRules: vi.fn().mockName('Wails.listAutomationRules'),
      listRecipes: vi.fn().mockName('Wails.listRecipes'),
      getAutomationStatus: vi.fn().mockName('Wails.getAutomationStatus'),
      listAutomationRuns: vi.fn().mockName('Wails.listAutomationRuns'),
      clearAutomationRuns: vi.fn().mockName('Wails.clearAutomationRuns'),
      saveAutomationRule: vi.fn().mockName('Wails.saveAutomationRule'),
      deleteAutomationRule: vi.fn().mockName('Wails.deleteAutomationRule'),
      setAutomationRuleEnabled: vi
        .fn()
        .mockName('Wails.setAutomationRuleEnabled'),
      previewAutomationRule: vi.fn().mockName('Wails.previewAutomationRule'),
      getLocalCapabilities: vi.fn().mockName('Wails.getLocalCapabilities'),
      openDirectoryDialog: vi.fn().mockName('Wails.openDirectoryDialog'),
      listAutomationTemplates: vi
        .fn()
        .mockName('Wails.listAutomationTemplates'),
      previewAutomationTemplate: vi
        .fn()
        .mockName('Wails.previewAutomationTemplate'),
      installAutomationTemplate: vi
        .fn()
        .mockName('Wails.installAutomationTemplate'),
    } as unknown as MockedObject<Wails>;

    wailsSpy.listRecipes.mockResolvedValue({
      success: true,
      message: 'ok',
      recipes: [EMAIL_RECIPE],
    });
    wailsSpy.listAutomationRules.mockResolvedValue({
      success: true,
      message: 'ok',
      rules: [sampleRule()],
    });
    wailsSpy.getAutomationStatus.mockResolvedValue(sampleStatus());
    wailsSpy.listAutomationRuns.mockResolvedValue({
      success: true,
      message: 'ok',
      runs: [sampleRun()],
    });
    wailsSpy.clearAutomationRuns.mockResolvedValue({
      success: true,
      message: 'Automation run history cleared.',
    });
    wailsSpy.saveAutomationRule.mockResolvedValue({
      success: true,
      message: 'Automation rule saved.',
      rule: sampleRule(),
    });
    wailsSpy.deleteAutomationRule.mockResolvedValue({
      success: true,
      message: 'Automation rule deleted.',
    });
    wailsSpy.setAutomationRuleEnabled.mockResolvedValue({
      success: true,
      message: 'Automation rule disabled.',
      rule: sampleRule({ enabled: false, runtimeStatus: 'stopped' }),
    });
    wailsSpy.previewAutomationRule.mockResolvedValue(samplePreview());
    wailsSpy.getLocalCapabilities.mockResolvedValue({
      success: true,
      message: 'ok',
      checks: [
        {
          id: 'pdftotext',
          label: 'pdftotext',
          available: true,
          required: false,
          detail: '',
          suggestion: '',
        },
        {
          id: 'tesseract',
          label: 'tesseract',
          available: true,
          required: true,
          detail: '',
          suggestion: '',
        },
        {
          id: 'pdftoppm',
          label: 'pdftoppm',
          available: true,
          required: true,
          detail: '',
          suggestion: '',
        },
      ],
      ocrLanguages: [],
    } as never);
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
    wailsSpy.listAutomationTemplates.mockResolvedValue({
      success: true,
      message: 'ok',
      templates: [SCANNED_TEMPLATE],
    });
    wailsSpy.previewAutomationTemplate.mockResolvedValue(
      sampleTemplatePreview(),
    );
    wailsSpy.installAutomationTemplate.mockResolvedValue(sampleInstall());

    automationRunSubject = new Subject<AutomationRunEvent>();
    (
      wailsSpy as unknown as {
        automationRun$: unknown;
      }
    ).automationRun$ = automationRunSubject.asObservable();

    await TestBed.configureTestingModule({
      imports: [Automations],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(Automations);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
  });

  it('loads recipes, rules and status and renders a rule with its steps', () => {
    expect(component.recipes().length).toBe(1);
    expect(component.rules().length).toBe(1);
    expect(component.status()?.totalRules).toBe(1);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Inbox PDFs');
    expect(text).toContain('/tmp/inbox');
    expect(text).toContain('Email PDF');
    expect(text).toContain('Watching');
    expect(text).toContain('2 min ago');
    expect(text).toContain('Success');
    expect(text).toContain('PDF');
    expect(text).toContain('/tmp/out');
    expect(text).toContain('a.pdf');
    expect(text).toContain('1 step');
    expect(
      fixture.nativeElement.querySelectorAll('.automation-rule-step').length,
    ).toBe(1);
  });

  it('shows the empty state and opens the create form with a recipe step', async () => {
    wailsSpy.listAutomationRules.mockResolvedValue({
      success: true,
      message: 'No automation rules yet.',
      rules: [],
    });
    wailsSpy.getAutomationStatus.mockResolvedValue(
      sampleStatus({ totalRules: 0, activeRules: 0, lastRunAt: undefined }),
    );

    const emptyFixture = TestBed.createComponent(Automations);
    detectChanges(emptyFixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(emptyFixture);

    const empty = emptyFixture.nativeElement.querySelector(
      '.empty-state',
    ) as HTMLElement | null;
    expect(empty).not.toBeNull();
    expect(empty?.textContent).toContain('No folder rules yet');

    const action = empty?.querySelector(
      '.empty-state-action',
    ) as HTMLButtonElement | null;
    action?.click();
    detectChanges(emptyFixture);

    expect(
      emptyFixture.nativeElement.querySelector('.automation-form'),
    ).not.toBeNull();
    expect(
      emptyFixture.nativeElement.querySelectorAll('.automation-step').length,
    ).toBe(1);
    expect(
      (emptyFixture.nativeElement.querySelector(
        '#automation-step-0-recipe',
      ) as HTMLSelectElement).value,
    ).toBe(EMAIL_RECIPE.id);
    expect(emptyFixture.nativeElement.textContent).toContain('New rule');

    emptyFixture.destroy();
  });

  it('blocks save when the name or watch folder is missing', async () => {
    click('.automation-new-rule');
    detectChanges(fixture);

    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.saveAutomationRule).not.toHaveBeenCalled();
    expect(query('.automation-form-error')?.textContent).toContain('name');

    setInput('#automation-name', 'Inbox PDFs');
    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.saveAutomationRule).not.toHaveBeenCalled();
    expect(query('.automation-form-error')?.textContent).toContain(
      'folder to watch',
    );
  });

  it('saves the parsed recipe step payload and refreshes the list', async () => {
    wailsSpy.openDirectoryDialog
      .mockReturnValueOnce(Promise.resolve(' /tmp/watch '))
      .mockReturnValueOnce(Promise.resolve('/tmp/out'));
    wailsSpy.saveAutomationRule.mockResolvedValue({
      success: true,
      message: 'Automation rule saved.',
      rule: sampleRule({
        id: 'rule_2',
        name: 'Inbox PDFs',
        watchDir: '/tmp/watch',
      }),
    });
    wailsSpy.listAutomationRules.mockResolvedValue({
      success: true,
      message: 'ok',
      rules: [sampleRule({ id: 'rule_2', name: 'Inbox PDFs' })],
    });

    click('.automation-new-rule');
    detectChanges(fixture);

    setInput('#automation-name', 'Inbox PDFs');

    click('.automation-watch-folder');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    click('.automation-output-folder');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    setInput('#automation-extensions', ' PDF, .jpg  png ');

    click('#automation-delete-source');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.saveAutomationRule).toHaveBeenCalledTimes(1);
    const payload = vi.mocked(wailsSpy.saveAutomationRule).mock
      .lastCall![0] as AutomationRule;
    expect(payload.name).toBe('Inbox PDFs');
    expect(payload.watchDir).toBe('/tmp/watch');
    expect(payload.steps).toHaveLength(1);
    expect(payload.steps[0].type).toBe('recipe');
    expect(payload.steps[0].recipeId).toBe(EMAIL_RECIPE.id);
    expect(payload.steps[0].options).toEqual({ targetSizeBytes: 10485760 });
    expect(payload.extensions).toEqual(['pdf', 'jpg', 'png']);
    expect(payload.outputDir).toBe('/tmp/out');
    expect(payload.deleteSource).toBe(true);
    expect(payload.enabled).toBe(true);

    expect(wailsSpy.listAutomationRules).toHaveBeenCalledTimes(2);
    expect(query('.automation-form')).toBeNull();
    expect(fixture.nativeElement.textContent).toContain(
      'Automation rule saved.',
    );
  });

  it('saves recipe options edited through the step option fields', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/watch');
    click('.automation-new-rule');
    detectChanges(fixture);
    setInput('#automation-name', 'Options rule');
    click('.automation-watch-folder');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const optionInput = query<HTMLInputElement>(
      '#automation-step-0-option-targetSizeBytes',
    );
    expect(optionInput).not.toBeNull();
    setInput('#automation-step-0-option-targetSizeBytes', '20');
    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const payload = vi.mocked(wailsSpy.saveAutomationRule).mock
      .lastCall![0] as AutomationRule;
    expect(payload.steps[0].options).toEqual({ targetSizeBytes: 20 * 1048576 });
  });

  it('saves recursion and patterns and renders them when set', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/watch');
    wailsSpy.listAutomationRules.mockResolvedValue({
      success: true,
      message: 'ok',
      rules: [
        sampleRule({
          id: 'rule_2',
          recursive: true,
          patterns: ['invoice-*.pdf'],
        }),
      ],
    });

    click('.automation-new-rule');
    detectChanges(fixture);

    setInput('#automation-name', 'Inbox PDFs');
    click('.automation-watch-folder');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    click('#automation-recursive');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    setInput('#automation-patterns', ' invoice-*.pdf, report-*.pdf ');
    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const payload = vi.mocked(wailsSpy.saveAutomationRule).mock
      .lastCall![0] as AutomationRule;
    expect(payload.recursive).toBe(true);
    expect(payload.patterns).toEqual(['invoice-*.pdf', 'report-*.pdf']);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Include subfolders');
    expect(text).toContain('Included');
    expect(text).toContain('File name patterns');
    expect(text).toContain('invoice-*.pdf');
  });

  it('shows inline feedback and blocks folder-scoped patterns', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/watch');

    click('.automation-new-rule');
    detectChanges(fixture);

    setInput('#automation-name', 'Inbox PDFs');
    click('.automation-watch-folder');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    setInput('#automation-patterns', 'nested/*.pdf');
    detectChanges(fixture);

    expect(query('.automation-patterns-error')?.textContent).toContain(
      'file name only',
    );

    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.saveAutomationRule).not.toHaveBeenCalled();

    setInput('#automation-patterns', 'invoice-[12.pdf');
    detectChanges(fixture);

    expect(query('.automation-patterns-error')?.textContent).toContain(
      'is not valid',
    );
    expect(query('#automation-patterns')?.getAttribute('aria-invalid')).toBe(
      'true',
    );
  });

  it('renders existing rules without recursion or pattern rows', () => {
    const text = fixture.nativeElement.textContent as string;

    expect(text).not.toContain('Include subfolders');
    expect(text).not.toContain('File name patterns');
    expect(
      fixture.nativeElement.querySelectorAll('.automation-meta-row').length,
    ).toBe(3);
  });

  it('preserves id, createdAt, step options and last-run fields when editing', async () => {
    click('.automation-edit');
    detectChanges(fixture);

    setInput('#automation-name', 'Inbox renamed');
    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.saveAutomationRule).toHaveBeenCalledTimes(1);
    const payload = vi.mocked(wailsSpy.saveAutomationRule).mock
      .lastCall![0] as AutomationRule;
    expect(payload.id).toBe('rule_1');
    expect(payload.createdAt).toBe(1);
    expect(payload.steps[0].options).toEqual({ targetSizeBytes: 10485760 });
    expect(payload.lastRunAt).toBe(LAST_RUN_AT);
    expect(payload.lastStatus).toBe('success');
    expect(payload.lastOutputs).toEqual(['/tmp/out/a.pdf']);
    expect(payload.name).toBe('Inbox renamed');
  });

  it('toggles a rule and deletes only after confirmation', async () => {
    click('.automation-toggle');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.setAutomationRuleEnabled).toHaveBeenCalledWith(
      'rule_1',
      false,
    );
    expect(fixture.nativeElement.textContent).toContain(
      'Automation rule disabled.',
    );

    click('.automation-delete');
    detectChanges(fixture);

    expect(wailsSpy.deleteAutomationRule).not.toHaveBeenCalled();
    expect(query('.automation-confirm')).not.toBeNull();

    click('.automation-confirm-cancel');
    detectChanges(fixture);

    expect(query('.automation-confirm')).toBeNull();
    expect(wailsSpy.deleteAutomationRule).not.toHaveBeenCalled();

    click('.automation-delete');
    detectChanges(fixture);
    click('.automation-confirm-delete');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.deleteAutomationRule).toHaveBeenCalledWith('rule_1');
    expect(fixture.nativeElement.textContent).toContain(
      'Automation rule deleted.',
    );
  });

  it('applies a live run event to the matching rule only', async () => {
    const other = sampleRule({
      id: 'rule_2',
      name: 'Drop images',
      watchDir: '/tmp/drop',
      enabled: false,
      runtimeStatus: 'stopped',
      lastMessage: 'Still the old message.',
    });
    component.rules.set([sampleRule(), other]);
    detectChanges(fixture);

    automationRunSubject.next({
      ruleId: 'rule_1',
      ruleName: 'Inbox PDFs',
      filePath: '/tmp/inbox/late.pdf',
      status: 'failed',
      message: 'Ghostscript is missing.',
      outputs: [],
      steps: [
        {
          index: 1,
          type: 'recipe',
          name: 'Email PDF',
          status: 'failed',
          error: 'Ghostscript is missing.',
        },
      ],
      at: LAST_RUN_AT + 5000,
    });
    detectChanges(fixture);

    expect(component.rules()[0].lastStatus).toBe('failed');
    expect(component.rules()[0].lastMessage).toBe('Ghostscript is missing.');
    expect(component.rules()[0].lastFile).toBe('/tmp/inbox/late.pdf');
    expect(component.rules()[0].lastRunAt).toBe(LAST_RUN_AT + 5000);
    expect(component.rules()[1].lastStatus).toBe('success');
    expect(component.rules()[1].lastMessage).toBe('Still the old message.');
    expect(component.status()?.lastStatus).toBe('failed');

    automationRunSubject.next({
      ruleId: 'unknown_rule',
      ruleName: '',
      filePath: '',
      status: 'success',
      message: 'Not ours.',
      outputs: [],
      at: 0,
    });
    detectChanges(fixture);

    expect(component.rules()[0].lastStatus).toBe('failed');
    expect(fixture.nativeElement.textContent).not.toContain('Not ours.');
  });

  it('renders persisted recent runs with per-step statuses and outputs', () => {
    const text = fixture.nativeElement.textContent as string;

    expect(text).toContain('Recent runs');
    expect(text).toContain('Inbox PDFs');
    expect(text).toContain('history.pdf');
    expect(text).toContain('Success');
    expect(text).toContain('Compressed for email.');
    expect(text).toContain('5 min ago');
    expect(text).toContain('1 file');
    expect(text).toContain('Step 1');
    expect(text).toContain('Email PDF');
    expect(text).toContain('Step 2');
    expect(text).toContain('Organize');
    expect(
      fixture.nativeElement.querySelectorAll('.automation-run-step').length,
    ).toBe(2);
    expect(wailsSpy.listAutomationRuns).toHaveBeenCalledWith(20);
  });

  it('renders per-step run errors in the history', () => {
    component.runs.set([
      sampleRun({
        id: 'run_failed',
        status: 'failed',
        message: 'The organize step failed.',
        steps: [
          {
            index: 1,
            type: 'recipe',
            name: 'Email PDF',
            status: 'success',
            outputs: ['/tmp/out/history.pdf'],
          },
          {
            index: 2,
            type: 'organize',
            name: 'Organize',
            status: 'failed',
            error: 'The destination folder is not writable.',
            outputs: [],
          },
        ],
      }),
    ]);
    detectChanges(fixture);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('The destination folder is not writable.');
    expect(text).toContain('Failed');
    expect(
      fixture.nativeElement.querySelectorAll('.automation-run-step').length,
    ).toBe(2);
  });

  it('prepends terminal live runs with their step results and ignores running events', async () => {
    automationRunSubject.next({
      ruleId: 'rule_1',
      ruleName: 'Inbox PDFs',
      filePath: '/tmp/inbox/live.pdf',
      status: 'failed',
      message: 'Ghostscript is missing.',
      outputs: [],
      steps: [
        {
          index: 1,
          type: 'recipe',
          name: 'Email PDF',
          status: 'failed',
          error: 'Ghostscript is missing.',
        },
      ],
      at: LAST_RUN_AT + 5000,
    });
    detectChanges(fixture);

    expect(component.runs().length).toBe(2);
    expect(component.runs()[0].id).toBe(`live-${LAST_RUN_AT + 5000}-rule_1`);
    expect(component.runs()[0].filePath).toBe('/tmp/inbox/live.pdf');
    expect(component.runs()[0].status).toBe('failed');
    expect(component.runs()[0].steps?.[0].error).toBe('Ghostscript is missing.');
    expect(fixture.nativeElement.textContent).toContain('live.pdf');

    automationRunSubject.next({
      ruleId: 'rule_1',
      ruleName: 'Inbox PDFs',
      filePath: '/tmp/inbox/running.pdf',
      status: 'running',
      message: 'Working…',
      outputs: [],
      at: LAST_RUN_AT + 6000,
    });
    detectChanges(fixture);

    expect(component.runs().length).toBe(2);
    expect(component.runs()[0].status).toBe('failed');
    expect(component.runs().some((run) => run.status === 'running')).toBe(
      false,
    );
  });

  it('clears the run history only after confirmation', async () => {
    click('.automation-clear-runs');
    detectChanges(fixture);

    expect(wailsSpy.clearAutomationRuns).not.toHaveBeenCalled();
    expect(query('.automation-confirm-clear-runs')).not.toBeNull();

    click('.automation-cancel-clear-runs');
    detectChanges(fixture);

    expect(query('.automation-confirm-clear-runs')).toBeNull();
    expect(wailsSpy.clearAutomationRuns).not.toHaveBeenCalled();

    click('.automation-clear-runs');
    detectChanges(fixture);
    click('.automation-confirm-clear-runs');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.clearAutomationRuns).toHaveBeenCalledTimes(1);
    expect(component.runs().length).toBe(0);
    expect(fixture.nativeElement.textContent).toContain(
      'No automation runs yet.',
    );
    expect(fixture.nativeElement.textContent).toContain(
      'Automation run history cleared.',
    );
  });

  it('renders the page, step builder and validation copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(query('.page-title')?.textContent).toContain('Automatizaciones');
    expect(fixture.nativeElement.textContent).toContain('Vigilando');

    click('.automation-new-rule');
    detectChanges(fixture);
    expect(fixture.nativeElement.textContent).toContain('Pasos');
    expect(fixture.nativeElement.textContent).toContain(
      'Agregar paso de receta',
    );
    expect(fixture.nativeElement.textContent).toContain('Incluir subcarpetas');
    expect(fixture.nativeElement.textContent).toContain(
      'Patrones de nombre de archivo',
    );
    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.saveAutomationRule).not.toHaveBeenCalled();
    expect(query('.automation-form-error')?.textContent).toContain(
      'Dale un nombre a la regla.',
    );
  });

  it('adds, reorders and removes recipe and organize steps', () => {
    click('.automation-new-rule');
    detectChanges(fixture);

    expect(component.formSteps().length).toBe(1);
    expect(component.formSteps()[0].kind).toBe('recipe');

    click('.automation-add-organize');
    detectChanges(fixture);
    expect(component.formSteps().length).toBe(2);
    expect(component.formSteps()[1].kind).toBe('organize');
    expect(query('.automation-step-organize')).not.toBeNull();
    expect(query('.automation-step-target')).not.toBeNull();
    expect(query('#automation-step-1-folder-template')).not.toBeNull();
    expect(query('#automation-step-1-name-template')).not.toBeNull();
    expect(query('.automation-step-collision')).not.toBeNull();

    click('.automation-add-recipe');
    detectChanges(fixture);
    expect(component.formSteps().length).toBe(3);

    const upButtons = Array.from(
      fixture.nativeElement.querySelectorAll(
        '.automation-step-up',
      ) as NodeListOf<HTMLButtonElement>,
    );
    upButtons[1].click();
    detectChanges(fixture);
    expect(component.formSteps().map((step) => step.kind)).toEqual([
      'organize',
      'recipe',
      'recipe',
    ]);

    const downButtons = Array.from(
      fixture.nativeElement.querySelectorAll(
        '.automation-step-down',
      ) as NodeListOf<HTMLButtonElement>,
    );
    downButtons[0].click();
    detectChanges(fixture);
    expect(component.formSteps().map((step) => step.kind)).toEqual([
      'recipe',
      'organize',
      'recipe',
    ]);

    const removeButtons = Array.from(
      fixture.nativeElement.querySelectorAll(
        '.automation-step-remove',
      ) as NodeListOf<HTMLButtonElement>,
    );
    removeButtons[2].click();
    detectChanges(fixture);
    expect(component.formSteps().map((step) => step.kind)).toEqual([
      'recipe',
      'organize',
    ]);
  });

  it('disables adding steps at the ten-step limit', () => {
    click('.automation-new-rule');
    detectChanges(fixture);

    for (let index = 0; index < 9; index += 1) {
      click('.automation-add-recipe');
      detectChanges(fixture);
    }

    expect(component.formSteps().length).toBe(10);
    expect(component.stepLimitReached()).toBe(true);
    expect(
      (query<HTMLButtonElement>('.automation-add-recipe') as HTMLButtonElement)
        .disabled,
    ).toBe(true);
    expect(
      (query<HTMLButtonElement>(
        '.automation-add-organize',
      ) as HTMLButtonElement).disabled,
    ).toBe(true);
  });

  it('inserts clickable content tokens into organize templates', () => {
    click('.automation-new-rule');
    detectChanges(fixture);
    click('.automation-add-organize');
    detectChanges(fixture);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Available tokens');
    expect(text).toContain('{year}');
    expect(text).toContain('{docTitle}');
    expect(text).toContain('{docDate}');
    expect(text).toContain('{firstLine}');
    expect(text).toContain('First non-empty line of the document');

    const step = query<HTMLElement>('.automation-step-organize');
    expect(step).not.toBeNull();
    const tokenButtons = Array.from(
      step!.querySelectorAll(
        '.organize-token-button',
      ) as NodeListOf<HTMLButtonElement>,
    );
    const folderButtons = tokenButtons.slice(0, component.organizeTokens.length);
    const dateButton = folderButtons.find(
      (button) => (button.textContent ?? '').trim() === '{docDate}',
    );
    expect(dateButton).toBeDefined();
    dateButton!.click();
    detectChanges(fixture);

    expect(
      (query<HTMLInputElement>('#automation-step-1-folder-template') as HTMLInputElement)
        .value,
    ).toBe('{docDate}');
  });

  it('loads an existing recipe rule and an existing organize rule into the builder', () => {
    click('.automation-edit');
    detectChanges(fixture);

    expect(component.formSteps().length).toBe(1);
    expect(component.formSteps()[0].kind).toBe('recipe');
    expect(component.formSteps()[0].recipeId).toBe(EMAIL_RECIPE.id);
    expect(component.formSteps()[0].optionValues['targetSizeBytes']).toBe(
      '10',
    );
    expect(component.formOutputDir()).toBe('/tmp/out');
    expect(component.formDeleteSource()).toBe(false);

    component.closeForm();
    component.rules.set([sampleOrganizeRule()]);
    detectChanges(fixture);
    click('.automation-edit');
    detectChanges(fixture);

    expect(component.formSteps().length).toBe(1);
    expect(component.formSteps()[0].kind).toBe('organize');
    expect(component.formSteps()[0].targetDir).toBe('/tmp/library');
    expect(component.formSteps()[0].folderTemplate).toBe('{year}/{month}');
    expect(component.formSteps()[0].nameTemplate).toBe('{name}-{date}{ext}');
    expect(component.formSteps()[0].collisionPolicy).toBe('suffix');
  });

  it('names the offending token and blocks save on an invalid organize template', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/library');

    click('.automation-new-rule');
    detectChanges(fixture);
    setInput('#automation-name', 'Sort downloads');
    click('.automation-watch-folder');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    click('.automation-add-organize');
    detectChanges(fixture);

    click('.automation-step-target');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(component.formSteps()[1].targetDir).toBe('/tmp/library');

    setInput('#automation-step-1-folder-template', '{year}/{mont}');

    const folderError = query('.automation-step-folder-error');
    expect(folderError?.textContent).toContain('mont');
    expect(folderError?.textContent).toContain('Available tokens');
    expect(
      query('#automation-step-1-folder-template')?.getAttribute('aria-invalid'),
    ).toBe('true');

    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(wailsSpy.saveAutomationRule).not.toHaveBeenCalled();

    setInput('#automation-step-1-folder-template', '{year}/{month}');
    setInput('#automation-step-1-name-template', '{name}/x');

    expect(query('.automation-step-name-error')?.textContent).toContain(
      'folder separator',
    );

    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(wailsSpy.saveAutomationRule).not.toHaveBeenCalled();

    setInput('#automation-step-1-name-template', '{naem}');
    expect(query('.automation-step-name-error')?.textContent).toContain('naem');

    setInput('#automation-step-1-name-template', '');
    setInput('#automation-step-1-folder-template', '..');
    expect(query('.automation-step-folder-error')?.textContent).toContain(
      'cannot contain',
    );
  });

  it('blocks saving when there are no steps or an organize step has no target', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/inbox');

    click('.automation-new-rule');
    detectChanges(fixture);
    setInput('#automation-name', 'Sort downloads');
    click('.automation-watch-folder');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.formSteps.set([]);
    detectChanges(fixture);
    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(wailsSpy.saveAutomationRule).not.toHaveBeenCalled();
    expect(query('.automation-form-error')?.textContent).toContain(
      'at least one step',
    );

    component.formSteps.set([
      {
        kind: 'organize',
        recipeId: '',
        optionValues: {},
        extraOptions: {},
        targetDir: '',
        folderTemplate: '',
        nameTemplate: '',
        collisionPolicy: 'skip',
      },
    ]);
    detectChanges(fixture);
    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    expect(wailsSpy.saveAutomationRule).not.toHaveBeenCalled();
    expect(query('.automation-form-error')?.textContent).toContain(
      'target folder',
    );
  });

  it('renders the planned moves, skip reasons and totals for an organize rule', async () => {
    component.rules.set([sampleOrganizeRule({ enabled: false })]);
    detectChanges(fixture);

    click('.automation-edit');
    detectChanges(fixture);

    // The saved rule carries a preview of exactly these settings, so the gate
    // is already open without previewing again.
    expect(
      (query<HTMLInputElement>('#automation-enabled') as HTMLInputElement)
        .disabled,
    ).toBe(false);
    expect(query('.automation-enable-gate')).toBeNull();

    click('.automation-preview');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.previewAutomationRule).toHaveBeenCalledTimes(1);
    const payload = vi.mocked(wailsSpy.previewAutomationRule).mock
      .lastCall![0] as AutomationRule;
    expect(payload.steps[0].type).toBe('organize');
    expect(payload.steps[0].targetDir).toBe('/tmp/library');
    expect(payload.steps[0].folderTemplate).toBe('{year}/{month}');
    expect(payload.steps[0].nameTemplate).toBe('{name}-{date}{ext}');
    expect(payload.steps[0].collisionPolicy).toBe('suffix');

    const rows = fixture.nativeElement.querySelectorAll('.organize-preview-row');
    expect(rows.length).toBe(3);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('/tmp/inbox/a.pdf');
    expect(text).toContain('/tmp/library/2026/11/a.pdf');
    expect(text).toContain(
      'The destination already exists, so the file was left in place.',
    );
    expect(text).toContain('2 moves planned');
    expect(text).toContain('1 skipped');
    expect(query('.automation-preview-size')?.textContent).toContain('3 KB');
    expect(query('.automation-preview-stored')).not.toBeNull();

    const badges = Array.from(
      fixture.nativeElement.querySelectorAll(
        '.organize-preview-row .badge',
      ) as NodeListOf<HTMLElement>,
    ).map((badge) => (badge.textContent ?? '').trim());
    expect(badges).toEqual(['Move', 'Suffix', 'Skip']);
  });

  it('renders multi-step preview groups, warnings and deferred token notices', async () => {
    const moves = sampleMoves();
    wailsSpy.previewAutomationRule.mockResolvedValue(
      samplePreview({
        moves,
        steps: [
          {
            stepIndex: 1,
            targetDir: '/tmp/first',
            moves: [moves[0]],
            warnings: [],
          },
          {
            stepIndex: 2,
            targetDir: '/tmp/second',
            moves: [moves[1], moves[2]],
            warnings: ['Step 2 warning.'],
            contentTokensDeferred: true,
          },
        ],
        warnings: ['A preview warning.'],
        contentTokensDeferred: true,
      }),
    );

    click('.automation-new-rule');
    detectChanges(fixture);
    setInput('#automation-name', 'Two organizes');
    wailsSpy.openDirectoryDialog.mockResolvedValueOnce('/tmp/watch');
    click('.automation-watch-folder');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    click('.automation-add-organize');
    detectChanges(fixture);
    click('.automation-add-organize');
    detectChanges(fixture);

    wailsSpy.openDirectoryDialog
      .mockResolvedValueOnce('/tmp/first')
      .mockResolvedValueOnce('/tmp/second');
    const targetButtons = Array.from(
      fixture.nativeElement.querySelectorAll(
        '.automation-step-target',
      ) as NodeListOf<HTMLButtonElement>,
    );
    targetButtons[0].click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    targetButtons[1].click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    click('.automation-preview');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Step 1');
    expect(text).toContain('Step 2');
    expect(text).toContain('/tmp/first');
    expect(text).toContain('/tmp/second');
    expect(text).toContain('A preview warning.');
    expect(text).toContain('Content tokens could not be resolved during preview');
    expect(
      fixture.nativeElement.querySelectorAll('.organize-preview-row').length,
    ).toBe(3);
  });

  it('caps the preview list and shows every move on request', async () => {
    const moves: OrganizePlannedMove[] = Array.from(
      { length: 25 },
      (_, index) => ({
        source: `/tmp/inbox/file-${index}.pdf`,
        destination: `/tmp/library/file-${index}.pdf`,
        action: 'move',
        sizeBytes: 100,
      }),
    );
    wailsSpy.previewAutomationRule.mockResolvedValue(
      samplePreview({ moves, steps: undefined }),
    );

    component.rules.set([sampleOrganizeRule({ enabled: false })]);
    detectChanges(fixture);
    click('.automation-edit');
    detectChanges(fixture);
    click('.automation-preview');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(
      fixture.nativeElement.querySelectorAll('.organize-preview-row').length,
    ).toBe(20);
    expect(query('.automation-preview-toggle')?.textContent).toContain(
      'Show all 25',
    );

    click('.automation-preview-toggle');
    detectChanges(fixture);

    expect(
      fixture.nativeElement.querySelectorAll('.organize-preview-row').length,
    ).toBe(25);
    expect(query('.automation-preview-toggle')?.textContent).toContain(
      'Show fewer',
    );
    expect(query('.automation-preview-planned')?.textContent).toContain(
      '25 moves planned',
    );
  });

  it('invalidates the preview when a relevant step or condition field changes', async () => {
    component.rules.set([sampleOrganizeRule({ enabled: false })]);
    detectChanges(fixture);
    click('.automation-edit');
    detectChanges(fixture);
    click('.automation-preview');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const enabled = (): HTMLInputElement =>
      query<HTMLInputElement>('#automation-enabled') as HTMLInputElement;

    expect(enabled().disabled).toBe(false);
    expect(query('.organize-preview-row')).not.toBeNull();

    setInput('#automation-step-0-folder-template', '{year}');

    expect(query('.automation-preview-stale')).not.toBeNull();
    expect(query('.organize-preview-row')).toBeNull();
    expect(enabled().disabled).toBe(true);
    expect(query('.automation-enable-gate')?.textContent).toContain(
      'changed after the last preview',
    );

    click('.automation-preview');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(enabled().disabled).toBe(false);
    expect(query('.automation-preview-stale')).toBeNull();

    setInput('#automation-document-text', 'invoice');
    click('.automation-add-document');
    detectChanges(fixture);
    expect(query('.automation-preview-stale')).not.toBeNull();
    expect(enabled().disabled).toBe(true);
  });

  it('keeps the editor open when the name changes without a re-preview', async () => {
    component.rules.set([sampleOrganizeRule({ enabled: false })]);
    detectChanges(fixture);
    click('.automation-edit');
    detectChanges(fixture);
    click('.automation-preview');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    // The name is not part of the preview fingerprint, so it never invalidates.
    setInput('#automation-name', 'Sort everything');

    expect(query('.automation-preview-stale')).toBeNull();
    expect(
      (query<HTMLInputElement>('#automation-enabled') as HTMLInputElement)
        .disabled,
    ).toBe(false);
  });

  it('gates enabling on a preview of the exact settings', async () => {
    component.rules.set([
      sampleOrganizeRule({
        enabled: false,
        previewHash: '',
        previewedAt: 0,
        runtimeStatus: 'stopped',
      }),
    ]);
    detectChanges(fixture);

    const toggle = (): HTMLButtonElement =>
      query<HTMLButtonElement>('.automation-toggle') as HTMLButtonElement;

    expect(toggle().disabled).toBe(true);
    expect(query('.automation-rule-preview-needed')).not.toBeNull();
    expect(query('.automation-rule-gate')?.textContent).toContain(
      'preview of the current settings',
    );

    click('.automation-edit');
    detectChanges(fixture);

    expect(
      (query<HTMLInputElement>('#automation-enabled') as HTMLInputElement)
        .disabled,
    ).toBe(true);
    expect(query('.automation-enable-gate')).not.toBeNull();

    click('.automation-preview');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.previewStored()).toBe(true);
    expect(
      (query<HTMLInputElement>('#automation-enabled') as HTMLInputElement)
        .disabled,
    ).toBe(false);
    expect(query('.automation-preview-stored')?.textContent).toContain(
      'can be enabled',
    );

    click('#automation-enabled');
    detectChanges(fixture);
    expect(component.formEnabled()).toBe(true);

    setInput('#automation-step-0-name-template', '{name}{ext}');

    expect(
      (query<HTMLInputElement>('#automation-enabled') as HTMLInputElement)
        .disabled,
    ).toBe(true);

    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const payload = vi.mocked(wailsSpy.saveAutomationRule).mock
      .lastCall![0] as AutomationRule;
    expect(payload.enabled).toBe(false);
    expect(payload.steps[0].nameTemplate).toBe('{name}{ext}');
  });

  it('does not open the gate for a preview of unsaved settings', async () => {
    wailsSpy.previewAutomationRule.mockResolvedValue(
      samplePreview({ ruleId: '', previewStored: false }),
    );
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/library');

    click('.automation-new-rule');
    detectChanges(fixture);
    setInput('#automation-name', 'Fresh organize');
    click('.automation-watch-folder');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    click('.automation-add-organize');
    detectChanges(fixture);
    click('.automation-step-target');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    click('.automation-preview');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.previewStored()).toBe(false);
    expect(query('.automation-preview-not-stored')).not.toBeNull();
    expect(
      (query<HTMLInputElement>('#automation-enabled') as HTMLInputElement)
        .disabled,
    ).toBe(true);
    expect(query('.automation-enable-gate')?.textContent).toContain(
      'Save the rule',
    );
    // A preview the server did not store never refreshes the saved list.
    expect(wailsSpy.listAutomationRules).toHaveBeenCalledTimes(1);
  });

  it('renders an organize rule card with its step target and templates', () => {
    component.rules.set([sampleOrganizeRule()]);
    detectChanges(fixture);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Organize');
    expect(text).toContain('/tmp/library');
    expect(text).toContain('{year}/{month}');
    expect(text).toContain('{name}-{date}{ext}');
    expect(text).toContain('Suffix on collision');
    expect(text).toContain('PDF');
    expect(
      fixture.nativeElement.querySelectorAll('.automation-rule-step').length,
    ).toBe(1);
    expect(query('.automation-rule-preview-needed')).toBeNull();
    expect(
      fixture.nativeElement.querySelectorAll('.automation-meta-row').length,
    ).toBe(2);
  });

  it('renders history rows that carry the synthetic organize tool id', () => {
    component.runs.set([
      sampleRun({
        id: 'run_organize',
        ruleId: 'automation.organize',
        ruleName: 'automation.organize',
        filePath: '/tmp/library/2026/11/a.pdf',
        message: 'Moved to /tmp/library/2026/11/a.pdf.',
        outputs: undefined,
        steps: undefined,
        at: HISTORY_RUN_AT,
      }),
    ]);
    detectChanges(fixture);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Organize files');
    expect(text).not.toContain('automation.organize');
    expect(text).toContain('a.pdf');
    expect(text).toContain('No outputs');
  });

  it('renders the organize step copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    click('.automation-new-rule');
    detectChanges(fixture);
    click('.automation-add-organize');
    detectChanges(fixture);

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Pasos');
    expect(text).toContain('Organizar');
    expect(text).toContain('Carpeta destino');
    expect(text).toContain('Plantilla de carpetas');
    expect(text).toContain('Plantilla de nombre');
    expect(text).toContain('Tokens disponibles');
    expect(text).toContain('Vista previa');
    expect(text).toContain('Ver movimientos');
    expect(text).toContain('Guarda esta regla una vez');
  });

  it('saves content conditions and size bounds', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/watch');

    click('.automation-new-rule');
    detectChanges(fixture);
    setInput('#automation-name', 'Invoices');
    click('.automation-watch-folder');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    setInput('#automation-document-text', ' invoice ');
    click('.automation-add-document');
    detectChanges(fixture);
    setInput('#automation-document-text', 'total');
    click('.automation-add-document');
    detectChanges(fixture);

    setInput('#automation-ocr-text', 'paid');
    click('.automation-add-ocr');
    detectChanges(fixture);

    setInput('#automation-min-size', '1');
    setSelect('.automation-min-size-unit', 'kib');
    setSelect('.automation-max-size-unit', 'mib');
    setInput('#automation-max-size', '2');
    detectChanges(fixture);

    expect(
      fixture.nativeElement.querySelectorAll('.automation-chip').length,
    ).toBe(3);
    expect(fixture.nativeElement.textContent).toContain('OCR costs time');

    click('.automation-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.saveAutomationRule).toHaveBeenCalledTimes(1);
    const payload = vi.mocked(wailsSpy.saveAutomationRule).mock
      .lastCall![0] as AutomationRule;
    expect(payload.documentTextContains).toEqual(['invoice', 'total']);
    expect(payload.ocrTextContains).toEqual(['paid']);
    expect(payload.minSizeBytes).toBe(1024);
    expect(payload.maxSizeBytes).toBe(2 * 1024 * 1024);
  });

  it('shows the content caps and size errors before saving', async () => {
    click('.automation-new-rule');
    detectChanges(fixture);

    component.formDocumentText.set(['a', 'b', 'c', 'd']);
    detectChanges(fixture);
    expect(query('.automation-content-error')?.textContent).toContain(
      'at most 3',
    );

    component.formDocumentText.set(['a'.repeat(2001)]);
    detectChanges(fixture);
    expect(query('.automation-content-error')?.textContent).toContain(
      '2,000 characters',
    );

    component.formDocumentText.set(['ok']);
    setInput('#automation-min-size', '2');
    setSelect('.automation-min-size-unit', 'mib');
    setSelect('.automation-max-size-unit', 'mib');
    setInput('#automation-max-size', '1');
    detectChanges(fixture);
    expect(query('.automation-size-error')?.textContent).toContain(
      'minimum size',
    );
  });

  it('warns about OCR cost and blocks enabling when its dependencies are missing', async () => {
    wailsSpy.getLocalCapabilities.mockResolvedValue({
      success: true,
      message: 'ok',
      checks: [
        {
          id: 'pdftotext',
          label: 'pdftotext',
          available: true,
          required: false,
          detail: '',
          suggestion: '',
        },
        {
          id: 'tesseract',
          label: 'tesseract',
          available: false,
          required: true,
          detail: '',
          suggestion: '',
        },
        {
          id: 'pdftoppm',
          label: 'pdftoppm',
          available: false,
          required: true,
          detail: '',
          suggestion: '',
        },
      ],
      ocrLanguages: [],
    } as never);
    wailsSpy.listAutomationRules.mockResolvedValue({
      success: true,
      message: 'ok',
      rules: [
        sampleRule({
          id: 'rule_ocr',
          name: 'Scans',
          enabled: false,
          runtimeStatus: 'stopped',
          ocrTextContains: ['paid'],
        }),
      ],
    });

    const missingFixture = TestBed.createComponent(Automations);
    detectChanges(missingFixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(missingFixture);

    expect(
      missingFixture.nativeElement.querySelector('.automation-rule-dependency'),
    ).not.toBeNull();
    const toggle = missingFixture.nativeElement.querySelector(
      '.automation-toggle',
    ) as HTMLButtonElement;
    expect(toggle.disabled).toBe(true);

    (
      missingFixture.nativeElement.querySelector(
        '.automation-edit',
      ) as HTMLButtonElement
    ).click();
    detectChanges(missingFixture);

    expect(
      missingFixture.nativeElement.querySelector('.automation-ocr-dependency'),
    ).not.toBeNull();
    expect(missingFixture.nativeElement.textContent).toContain(
      'tesseract and pdftoppm',
    );
    expect(
      (
        missingFixture.nativeElement.querySelector(
          '#automation-enabled',
        ) as HTMLInputElement
      ).disabled,
    ).toBe(true);
    expect(
      missingFixture.nativeElement.querySelector('.automation-enable-gate')
        ?.textContent,
    ).toContain('tesseract and pdftoppm');
    expect(
      missingFixture.nativeElement.querySelector('.automation-ocr-cost')
        ?.textContent,
    ).toContain('at most 20 pages');

    missingFixture.destroy();
  });

  it('blocks enabling when content tokens need missing extraction tools', async () => {
    wailsSpy.getLocalCapabilities.mockResolvedValue({
      success: true,
      message: 'ok',
      checks: [
        {
          id: 'pdftotext',
          label: 'pdftotext',
          available: true,
          required: false,
          detail: '',
          suggestion: '',
        },
        {
          id: 'tesseract',
          label: 'tesseract',
          available: false,
          required: true,
          detail: '',
          suggestion: '',
        },
        {
          id: 'pdftoppm',
          label: 'pdftoppm',
          available: true,
          required: true,
          detail: '',
          suggestion: '',
        },
      ],
      ocrLanguages: [],
    } as never);
    wailsSpy.listAutomationRules.mockResolvedValue({
      success: true,
      message: 'ok',
      rules: [
        sampleOrganizeRule({
          id: 'rule_tokens',
          name: 'Dated PDFs',
          enabled: false,
          runtimeStatus: 'stopped',
          steps: [
            {
              type: 'organize',
              targetDir: '/tmp/library',
              nameTemplate: '{docDate}{ext}',
              collisionPolicy: 'skip',
            },
          ],
          previewHash: 'preview-hash-1',
        }),
      ],
    });

    const tokenFixture = TestBed.createComponent(Automations);
    detectChanges(tokenFixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(tokenFixture);

    expect(
      tokenFixture.nativeElement.querySelector('.automation-rule-dependency'),
    ).not.toBeNull();
    (
      tokenFixture.nativeElement.querySelector(
        '.automation-edit',
      ) as HTMLButtonElement
    ).click();
    detectChanges(tokenFixture);

    expect(
      tokenFixture.nativeElement.querySelector('.automation-token-dependency'),
    ).not.toBeNull();
    expect(
      tokenFixture.nativeElement.textContent,
    ).toContain('Naming tokens need tesseract');
    expect(
      (
        tokenFixture.nativeElement.querySelector(
          '#automation-enabled',
        ) as HTMLInputElement
      ).disabled,
    ).toBe(true);

    tokenFixture.destroy();
  });

  it('says content conditions are evaluated when the rule runs, not in the preview', async () => {
    component.rules.set([
      sampleOrganizeRule({ enabled: false, documentTextContains: ['invoice'] }),
    ]);
    detectChanges(fixture);

    click('.automation-edit');
    detectChanges(fixture);

    expect(query('.automation-content-deferred')?.textContent).toContain(
      'evaluated when the rule runs',
    );

    click('.automation-preview');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(query('.automation-preview-content-note')?.textContent).toContain(
      'evaluated when the rule runs',
    );
  });

  it('renders the scanned documents multi-step template card', () => {
    detectChanges(fixture);

    const card = query<HTMLElement>('.automation-template-card');
    expect(card).not.toBeNull();
    expect(card?.textContent).toContain('Scanned documents');
    expect(card?.textContent).toContain('Scanned images');
    expect(card?.textContent).toContain('Scanned PDFs');
    expect(card?.textContent).toContain('Organize');
  });

  it('previews and installs the template into the chosen folder', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/intake');

    click('.automation-template-choose');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.previewAutomationTemplate).toHaveBeenCalledWith(
      expect.objectContaining({
        templateId: 'scanned-documents',
        folder: '/tmp/intake',
      }),
    );
    const review = query<HTMLElement>('.automation-template-review');
    expect(review?.textContent).toContain('/tmp/intake');
    expect(review?.textContent).toContain('Scanned images');
    expect(review?.textContent).toContain('Scanned PDFs');
    expect(review?.textContent).toContain('/tmp/intake/scanned');

    click('.automation-template-install');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.installAutomationTemplate).toHaveBeenCalledWith(
      expect.objectContaining({
        templateId: 'scanned-documents',
        folder: '/tmp/intake',
      }),
    );
    expect(fixture.nativeElement.textContent).toContain(
      'Installed 2 disabled rules',
    );
    expect(wailsSpy.listAutomationRules).toHaveBeenCalled();
  });

  it('shows the template preview error and offers no install', async () => {
    wailsSpy.openDirectoryDialog.mockResolvedValue('/tmp/intake');
    wailsSpy.previewAutomationTemplate.mockResolvedValue(
      sampleTemplatePreview({
        success: false,
        message: 'The watch folder does not exist: /tmp/intake',
        rules: [],
      }),
    );

    click('.automation-template-choose');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(query('.automation-template-error')?.textContent).toContain(
      'does not exist',
    );
    expect(query('.automation-template-install')).toBeNull();
  });
});
