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
import { provideRouter } from '@angular/router';

import { Home } from './home';
import {
  Recipe,
  RecipeOptionKind,
  SaveUserRecipeRequest,
  Wails,
} from '../../services/wails';
import { detectChanges, whenStable } from '../../../testing/fixture';

const MEGABYTE = 1024 * 1024;
const USER_RECIPE_ID = 'recipe.user.1';

const emailRecipe: Recipe = {
  id: 'recipe.email_pdf',
  name: 'Email PDF',
  description: 'Merge PDFs and compress them to an email-friendly size.',
  category: 'documents',
  inputKind: 'pdf',
  acceptExtensions: ['pdf'],
  maxInputs: 0,
  highlights: ['Merge when needed', 'Target size'],
  steps: [
    {
      id: 'merge',
      name: 'Merge PDFs',
      toolId: 'tool.pdf.merge',
      detail: '',
    },
    {
      id: 'optimize',
      name: 'Optimize to target',
      toolId: 'tool.pdf.optimize',
      detail: '',
    },
  ],
  defaultTargetSizeBytes: 10 * MEGABYTE,
  duplicable: true,
  optionSchema: [
    {
      key: 'targetSizeBytes',
      label: 'Target size',
      kind: 'integer' as RecipeOptionKind,
      unit: 'MB',
      min: 1 * MEGABYTE,
      max: 100 * MEGABYTE,
      scale: MEGABYTE,
      default: 10 * MEGABYTE,
      help: 'Best effort: the output may stay above the target.',
    },
  ],
};

const webRecipe: Recipe = {
  id: 'recipe.web_image_set',
  name: 'Web image set',
  description: 'Export responsive WebP and JPEG variants.',
  category: 'image',
  inputKind: 'image',
  acceptExtensions: ['png', 'jpg'],
  maxInputs: 1,
  highlights: ['WebP + JPEG'],
  steps: [
    {
      id: 'build',
      name: 'Build variants',
      toolId: 'tool.image.convert',
      detail: '',
    },
  ],
  defaultTargetSizeBytes: 0,
  duplicable: true,
  optionSchema: [
    {
      key: 'variantPreset',
      label: 'Variant preset',
      kind: 'enum' as RecipeOptionKind,
      default: 'standard',
      values: [
        { value: 'standard', label: '1600 / 800 px' },
        { value: 'compact', label: '1200 / 600 px' },
        { value: 'large', label: '2400 / 1200 px' },
      ],
    },
  ],
};

const socialRecipe: Recipe = {
  id: 'recipe.social_clip',
  name: 'Social clip',
  description: 'Encode one video as MP4 and WebM.',
  category: 'video',
  inputKind: 'video',
  acceptExtensions: ['mp4', 'mov'],
  maxInputs: 1,
  highlights: ['MP4 + WebM'],
  steps: [
    { id: 'mp4', name: 'Encode MP4', toolId: 'tool.video.convert', detail: '' },
  ],
  defaultTargetSizeBytes: 0,
  duplicable: false,
};

const userRecipe: Recipe = {
  ...emailRecipe,
  id: USER_RECIPE_ID,
  name: 'Email under 2 MB',
  userDefined: true,
  baseRecipeId: 'recipe.email_pdf',
  optionOverrides: { targetSizeBytes: 2 * MEGABYTE },
};

function cloneRecipe(recipe: Recipe): Recipe {
  return { ...recipe, steps: [...recipe.steps] };
}

describe('Home (My recipes)', () => {
  let fixture: ComponentFixture<Home>;
  let component: Home;
  let wailsSpy: MockedObject<Wails>;
  let savedRecipes: Recipe[];

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function queryAll<T extends Element>(selector: string): T[] {
    return Array.from(
      fixture.nativeElement.querySelectorAll(selector) as NodeListOf<T>,
    );
  }

  function cardFor(label: string): HTMLElement | null {
    const cards = queryAll<HTMLElement>('.home-recipe-card');
    return cards.find((card) => card.textContent?.includes(label)) ?? null;
  }

  function inputValue(element: HTMLInputElement, value: string): void {
    element.value = value;
    element.dispatchEvent(new Event('input', { bubbles: true }));
    detectChanges(fixture);
  }

  async function openRecipeDialog(): Promise<void> {
    const duplicate = query<HTMLButtonElement>('.recipe-duplicate');
    if (!duplicate) {
      throw new Error('Duplicate button not found');
    }
    duplicate.click();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);
  }

  beforeEach(async () => {
    localStorage.clear();
    localStorage.setItem('ff-preferences', JSON.stringify({ language: 'en' }));
    savedRecipes = [];

    wailsSpy = {
      listTools: vi.fn().mockName('Wails.listTools'),
      isRuntimeAvailable: vi.fn().mockName('Wails.isRuntimeAvailable'),
      openPath: vi.fn().mockName('Wails.openPath'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
      getAutomationStatus: vi.fn().mockName('Wails.getAutomationStatus'),
      listRecipes: vi.fn().mockName('Wails.listRecipes'),
      getInsights: vi.fn().mockName('Wails.getInsights'),
      saveUserRecipe: vi.fn().mockName('Wails.saveUserRecipe'),
      renameUserRecipe: vi.fn().mockName('Wails.renameUserRecipe'),
      deleteUserRecipe: vi.fn().mockName('Wails.deleteUserRecipe'),
      saveFileDialog: vi.fn().mockName('Wails.saveFileDialog'),
      openImportFileDialog: vi.fn().mockName('Wails.openImportFileDialog'),
      exportUserRecipes: vi.fn().mockName('Wails.exportUserRecipes'),
      importUserRecipes: vi.fn().mockName('Wails.importUserRecipes'),
    } as unknown as MockedObject<Wails>;

    wailsSpy.listTools.mockResolvedValue({
      success: true,
      message: 'ok',
      tools: [],
    });
    wailsSpy.isRuntimeAvailable.mockReturnValue(false);
    wailsSpy.openPath.mockResolvedValue({ success: true, message: '' });
    wailsSpy.revealInFolder.mockResolvedValue({ success: true, message: '' });
    wailsSpy.getAutomationStatus.mockResolvedValue({
      success: true,
      message: 'ok',
      totalRules: 0,
      activeRules: 0,
    });
    wailsSpy.getInsights.mockResolvedValue({
      success: true,
      message: 'ok',
      range: '7d',
      from: 0,
      to: 0,
      coverageDays: 7,
      kpi: {
        files: 0,
        attempts: 0,
        jobs: 0,
        successRate: 0,
        inputBytes: 0,
        outputBytes: 0,
        netBytes: 0,
        activeDays: 0,
        streak: 0,
      },
      previous: null,
      delta: null,
      daily: [],
      tools: [],
      reliability: [],
      codes: [],
      formats: [],
      space: { savedBytes: 0, addedBytes: 0 },
      timeSaved: { minutes: 0, itemsWithoutBaseline: 0 },
      hours: [],
      streak: 0,
      enabled: true,
    });
    wailsSpy.listRecipes.mockImplementation(() =>
      Promise.resolve({
        success: true,
        message: 'ok',
        recipes: [
          cloneRecipe(emailRecipe),
          cloneRecipe(webRecipe),
          cloneRecipe(socialRecipe),
          ...savedRecipes,
        ],
      }),
    );
    wailsSpy.saveUserRecipe.mockResolvedValue({
      success: true,
      message: 'user recipe saved',
      recipe: cloneRecipe(userRecipe),
    });
    wailsSpy.renameUserRecipe.mockResolvedValue({
      success: true,
      message: 'user recipe renamed',
      recipe: { ...cloneRecipe(userRecipe), name: 'Renamed' },
    });
    wailsSpy.deleteUserRecipe.mockResolvedValue({
      success: true,
      message: 'user recipe deleted',
    });
    wailsSpy.saveFileDialog.mockResolvedValue('');
    wailsSpy.openImportFileDialog.mockResolvedValue('');
    wailsSpy.exportUserRecipes.mockResolvedValue({
      success: true,
      message: 'exported',
      path: '/tmp/recipes.json',
      exported: 1,
    });
    wailsSpy.importUserRecipes.mockResolvedValue({
      success: true,
      message: 'imported',
      imported: 1,
      skipped: 0,
      invalid: [],
    });

    await TestBed.configureTestingModule({
      imports: [Home],
      providers: [provideRouter([]), { provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    fixture = TestBed.createComponent(Home);
    component = fixture.componentInstance;
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    localStorage.clear();
  });

  it('offers duplicate only for built-in recipes that declare a schema', async () => {
    const emailCard = cardFor('Email PDF');
    const socialCard = cardFor('Social clip');

    expect(emailCard?.querySelector('.recipe-duplicate')).not.toBeNull();
    expect(socialCard?.querySelector('.recipe-duplicate')).toBeNull();
  });

  it('renders the declared schema in the duplicate dialog with unit and bounds', async () => {
    await openRecipeDialog();

    const title = query<HTMLElement>('#recipe-dialog-title');
    expect(title?.textContent).toContain('Duplicate recipe');

    const target = query<HTMLInputElement>('#recipe-option-targetSizeBytes');
    expect(target).not.toBeNull();
    expect(target?.value).toBe('10');
    expect(target?.getAttribute('min')).toBe('1');
    expect(target?.getAttribute('max')).toBe('100');
    expect(fixture.nativeElement.textContent).toContain('MB');
  });

  it('renders an enum preset field for the Web image set duplicate', async () => {
    const webCard = cardFor('Web image set');
    const duplicate = webCard?.querySelector(
      '.recipe-duplicate',
    ) as HTMLButtonElement | null;
    duplicate?.click();
    detectChanges(fixture);

    const preset = query<HTMLSelectElement>('#recipe-option-variantPreset');
    expect(preset).not.toBeNull();
    expect(preset?.value).toBe('standard');
    expect(preset?.querySelectorAll('option').length).toBe(3);
    expect(fixture.nativeElement.textContent).toContain('1200 / 600 px');
  });

  it('blocks saving when an integer override is out of bounds', async () => {
    await openRecipeDialog();

    const target = query<HTMLInputElement>(
      '#recipe-option-targetSizeBytes',
    ) as HTMLInputElement;
    inputValue(target, '0');

    expect(fixture.nativeElement.textContent).toContain(
      'must be between 1 and 100 MB',
    );
    const save = query<HTMLButtonElement>(
      '.recipe-dialog-save',
    ) as HTMLButtonElement;
    expect(save.disabled).toBe(true);

    save.click();
    detectChanges(fixture);
    await whenStable(fixture);

    expect(wailsSpy.saveUserRecipe).not.toHaveBeenCalled();
  });

  it('saves a duplicate and lists it under My recipes', async () => {
    await openRecipeDialog();

    const name = query<HTMLInputElement>(
      '#recipe-dialog-name',
    ) as HTMLInputElement;
    inputValue(name, 'Email under 5 MB');
    const target = query<HTMLInputElement>(
      '#recipe-option-targetSizeBytes',
    ) as HTMLInputElement;
    inputValue(target, '5');

    savedRecipes = [
      {
        ...cloneRecipe(userRecipe),
        name: 'Email under 5 MB',
        optionOverrides: { targetSizeBytes: 5 * MEGABYTE },
      },
    ];

    const save = query<HTMLButtonElement>(
      '.recipe-dialog-save',
    ) as HTMLButtonElement;
    save.click();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.saveUserRecipe).toHaveBeenCalledTimes(1);
    const request = vi.mocked(wailsSpy.saveUserRecipe).mock
      .lastCall![0] as SaveUserRecipeRequest;
    expect(request.name).toBe('Email under 5 MB');
    expect(request.id).toBe('');
    expect(request.baseRecipeId).toBe('recipe.email_pdf');
    expect(request.options['targetSizeBytes']).toBe(5 * MEGABYTE);

    const myRecipes = query<HTMLElement>('.home-user-recipes');
    expect(myRecipes).not.toBeNull();
    expect(myRecipes?.textContent).toContain('Email under 5 MB');
  });

  it('links a saved user recipe to its run page', async () => {
    savedRecipes = [cloneRecipe(userRecipe)];
    await component['loadRecipes']();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    const runLink = query<HTMLAnchorElement>(
      '.home-user-recipe-card .recipe-run',
    );
    expect(runLink?.getAttribute('href')).toBe(
      `/recipe/user/${USER_RECIPE_ID}`,
    );
  });

  it('renames a user recipe through the same dialog', async () => {
    savedRecipes = [cloneRecipe(userRecipe)];
    await component['loadRecipes']();
    detectChanges(fixture);
    await whenStable(fixture);

    const rename = query<HTMLButtonElement>(
      '.recipe-rename',
    ) as HTMLButtonElement;
    rename.click();
    detectChanges(fixture);

    const name = query<HTMLInputElement>(
      '#recipe-dialog-name',
    ) as HTMLInputElement;
    inputValue(name, 'Renamed');

    const save = query<HTMLButtonElement>(
      '.recipe-dialog-save',
    ) as HTMLButtonElement;
    save.click();
    detectChanges(fixture);
    await whenStable(fixture);

    expect(wailsSpy.renameUserRecipe).toHaveBeenCalledWith(
      USER_RECIPE_ID,
      'Renamed',
    );
  });

  async function loadUserRecipe(): Promise<void> {
    savedRecipes = [cloneRecipe(userRecipe)];
    await component['loadRecipes']();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);
  }

  async function openDeleteConfirm(): Promise<HTMLButtonElement> {
    const remove = query<HTMLButtonElement>(
      '.recipe-delete',
    ) as HTMLButtonElement;
    remove.focus();
    remove.click();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    return remove;
  }

  it('shows a blocking delete confirmation that names the recipe and focuses Cancel', async () => {
    await loadUserRecipe();
    await openDeleteConfirm();

    const dialog = query<HTMLElement>('#recipe-delete-title');
    expect(dialog?.textContent).toContain('Delete recipe?');

    const body = query<HTMLElement>('#recipe-delete-body')?.textContent ?? '';
    expect(body).toContain(userRecipe.name);
    expect(body).toContain('permanent');
    expect(body).toContain('run history stays available');

    expect(document.activeElement).toBe(
      query<HTMLButtonElement>('.recipe-delete-cancel'),
    );
  });

  it('cancel leaves the list untouched and makes no backend call', async () => {
    await loadUserRecipe();
    const remove = await openDeleteConfirm();

    const cancel = query<HTMLButtonElement>(
      '.recipe-delete-cancel',
    ) as HTMLButtonElement;
    cancel.click();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.deleteUserRecipe).not.toHaveBeenCalled();
    expect(query('.recipe-delete-dialog')).toBeNull();
    expect(query('.home-user-recipe-card')).not.toBeNull();
    expect(document.activeElement).toBe(remove);
  });

  it('Escape cancels the delete confirmation without calling the backend', async () => {
    await loadUserRecipe();
    await openDeleteConfirm();

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Escape',
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.deleteUserRecipe).not.toHaveBeenCalled();
    expect(query('.recipe-delete-dialog')).toBeNull();
    expect(query('.home-user-recipe-card')).not.toBeNull();
  });

  it('confirms the delete exactly once and refreshes the list', async () => {
    await loadUserRecipe();
    await openDeleteConfirm();

    savedRecipes = [];
    const confirm = query<HTMLButtonElement>(
      '.recipe-delete-confirm',
    ) as HTMLButtonElement;
    confirm.click();
    confirm.click();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.deleteUserRecipe).toHaveBeenCalledTimes(1);
    expect(wailsSpy.deleteUserRecipe).toHaveBeenCalledWith(USER_RECIPE_ID);
    expect(query('.recipe-delete-dialog')).toBeNull();
    expect(query('.home-user-recipe-card')).toBeNull();
  });

  it('shows the dialog copy in Spanish', async () => {
    component.i18n.setLocale('es');
    await component.i18n.ensureSpanishLoaded();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    const duplicate = query<HTMLButtonElement>('.recipe-duplicate');
    duplicate?.click();
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain('Duplicar receta');
  });

  it('treats a cancelled export dialog as a no-op', async () => {
    await loadUserRecipe();
    wailsSpy.saveFileDialog.mockResolvedValue('');

    const exported = query<HTMLButtonElement>(
      '.recipe-export',
    ) as HTMLButtonElement;
    exported.click();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.saveFileDialog).toHaveBeenCalled();
    expect(wailsSpy.exportUserRecipes).not.toHaveBeenCalled();
    expect(component.recipeMessage()).toBe('');
  });

  it('passes every user recipe id to the export call', async () => {
    await loadUserRecipe();
    wailsSpy.saveFileDialog.mockResolvedValue('/tmp/recipes.json');

    const exported = query<HTMLButtonElement>(
      '.recipe-export',
    ) as HTMLButtonElement;
    exported.click();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.exportUserRecipes).toHaveBeenCalledWith(
      '/tmp/recipes.json',
      [USER_RECIPE_ID],
    );
    expect(component.recipeMessage()).toContain('Exported 1 recipes');
  });

  it('renders imported, skipped and invalid entries after import', async () => {
    wailsSpy.openImportFileDialog.mockResolvedValue('/tmp/shared.json');
    wailsSpy.importUserRecipes.mockResolvedValue({
      success: true,
      message: 'imported',
      imported: 2,
      skipped: 1,
      invalid: [
        { name: 'Broken recipe', reason: 'Base recipe was not found.' },
      ],
    });

    const imported = query<HTMLButtonElement>(
      '.recipe-import',
    ) as HTMLButtonElement;
    imported.click();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    const summary = query('.home-import-summary');
    expect(summary).not.toBeNull();
    expect(summary?.textContent).toContain('2 imported');
    expect(summary?.textContent).toContain('1 skipped');
    expect(summary?.textContent).toContain('1 invalid');
    expect(summary?.textContent).toContain(
      'Broken recipe: Base recipe was not found.',
    );
  });

  it('passes the overwrite toggle to the import call', async () => {
    wailsSpy.openImportFileDialog.mockResolvedValue('/tmp/shared.json');

    const toggle = query<HTMLInputElement>(
      '.recipe-import-overwrite',
    ) as HTMLInputElement;
    toggle.checked = true;
    toggle.dispatchEvent(new Event('change'));
    detectChanges(fixture);

    const imported = query<HTMLButtonElement>(
      '.recipe-import',
    ) as HTMLButtonElement;
    imported.click();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.importUserRecipes).toHaveBeenCalledWith(
      '/tmp/shared.json',
      true,
    );
  });

  it('treats a cancelled import dialog as a no-op', async () => {
    wailsSpy.openImportFileDialog.mockResolvedValue('');

    const imported = query<HTMLButtonElement>(
      '.recipe-import',
    ) as HTMLButtonElement;
    imported.click();
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.importUserRecipes).not.toHaveBeenCalled();
    expect(component.recipeMessage()).toBe('');
    expect(component.recipeImportSummary()).toBeNull();
  });
});
