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

import { I18nService } from '../../../services/i18n.service';
import { PREFERENCES_STORAGE_KEY } from '../../../services/preferences.service';
import {
  ImportPresetsResponse,
  ListPresetsResponse,
  PresetResponse,
  ToolPreset,
  Wails,
} from '../../../services/wails';
import { PresetBarComponent } from './preset-bar';
import { detectChanges } from '../../../../testing/fixture';

describe('PresetBarComponent', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PresetBarComponent>;
  let component: PresetBarComponent;
  let wailsSpy: MockedObject<Wails>;

  function preset(overrides: Partial<ToolPreset> = {}): ToolPreset {
    return {
      id: 'preset.1',
      toolId: 'tool.image.compress',
      name: 'Web 400 KB',
      options: { targetSizeBytes: 409600, format: 'webp' },
      createdAt: 1,
      ...overrides,
    };
  }

  function listResponse(presets: ToolPreset[]): ListPresetsResponse {
    return { success: true, message: 'ok', presets };
  }

  function selectPreset(id: string): void {
    const select = fixture.nativeElement.querySelector(
      '.preset-select',
    ) as HTMLSelectElement;
    select.value = id;
    select.dispatchEvent(new Event('change'));
    detectChanges(fixture);
  }

  function setInput(selector: string, value: string): void {
    const input = fixture.nativeElement.querySelector(
      selector,
    ) as HTMLInputElement;
    input.value = value;
    input.dispatchEvent(new Event('input'));
    detectChanges(fixture);
  }

  function click(selector: string): void {
    (
      fixture.nativeElement.querySelector(selector) as HTMLButtonElement
    ).click();
    detectChanges(fixture);
  }

  beforeEach(async () => {
    localStorage.setItem(
      PREFERENCES_STORAGE_KEY,
      JSON.stringify({ language: 'en' }),
    );
    wailsSpy = {
      listPresets: vi.fn().mockName('Wails.listPresets'),
      savePreset: vi.fn().mockName('Wails.savePreset'),
      renamePreset: vi.fn().mockName('Wails.renamePreset'),
      deletePreset: vi.fn().mockName('Wails.deletePreset'),
      applyPreset: vi.fn().mockName('Wails.applyPreset'),
      exportPresets: vi.fn().mockName('Wails.exportPresets'),
      importPresets: vi.fn().mockName('Wails.importPresets'),
      saveFileDialog: vi.fn().mockName('Wails.saveFileDialog'),
      openImportFileDialog: vi.fn().mockName('Wails.openImportFileDialog'),
      runJob: vi.fn().mockName('Wails.runJob'),
    } as unknown as MockedObject<Wails>;
    wailsSpy.listPresets.mockResolvedValue(listResponse([preset()]));
    wailsSpy.savePreset.mockResolvedValue({
      success: true,
      message: 'saved',
      preset: preset({ id: 'preset.2', name: 'New preset' }),
    });
    wailsSpy.renamePreset.mockResolvedValue({
      success: true,
      message: 'renamed',
      preset: preset({ name: 'Renamed' }),
    });
    wailsSpy.deletePreset.mockResolvedValue({
      success: true,
      message: 'deleted',
    });
    wailsSpy.applyPreset.mockResolvedValue({
      success: true,
      message: 'applied',
      options: { targetSizeBytes: 409600, format: 'webp' },
    });
    wailsSpy.exportPresets.mockResolvedValue({
      success: true,
      message: 'exported',
      path: '/tmp/out.ffpreset.json',
      exported: 1,
    });
    wailsSpy.importPresets.mockResolvedValue({
      success: true,
      message: 'imported',
      imported: 1,
      skipped: 0,
      conflicts: [],
      invalid: [],
    });

    await TestBed.configureTestingModule({
      imports: [PresetBarComponent],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PresetBarComponent);
    component = fixture.componentInstance;
    component.toolId = 'tool.image.compress';
    component.currentOptions = {
      targetSizeBytes: 409600,
      format: 'webp',
    };
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
  });

  it('lists the tool presets and applies the selected one without running a job', async () => {
    expect(wailsSpy.listPresets).toHaveBeenCalledWith('tool.image.compress');

    const applied: Array<Record<string, unknown>> = [];
    component.apply.subscribe((options) => applied.push(options));

    selectPreset('preset.1');
    expect(component.canApply()).toBe(true);

    const applyButton = fixture.nativeElement.querySelector(
      '.preset-apply',
    ) as HTMLButtonElement;
    applyButton.click();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.applyPreset).toHaveBeenCalledWith(
      'tool.image.compress',
      'preset.1',
    );
    expect(applied).toEqual([{ targetSizeBytes: 409600, format: 'webp' }]);
    expect(wailsSpy.runJob).not.toHaveBeenCalled();
  });

  it('saves the current options under a drafted name', async () => {
    const saveCurrent = fixture.nativeElement.querySelector(
      '.preset-save',
    ) as HTMLButtonElement;
    saveCurrent.click();
    detectChanges(fixture);

    expect(
      fixture.nativeElement.querySelector('.preset-name-input'),
    ).not.toBeNull();
    setInput('.preset-name-input', 'My preset');

    const confirm = fixture.nativeElement.querySelector(
      '.preset-name-confirm',
    ) as HTMLButtonElement;
    confirm.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.savePreset).toHaveBeenCalledWith({
      toolId: 'tool.image.compress',
      name: 'My preset',
      options: { targetSizeBytes: 409600, format: 'webp' },
    });
    expect(component.nameMode()).toBe('idle');
    expect(fixture.nativeElement.textContent).toContain(
      'Saved preset "My preset"',
    );
  });

  it('renames the selected preset in place', async () => {
    selectPreset('preset.1');
    click('.preset-rename');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(
      (
        fixture.nativeElement.querySelector(
          '.preset-name-input',
        ) as HTMLInputElement
      ).value,
    ).toBe('Web 400 KB');
    setInput('.preset-name-input', 'Renamed');

    const confirm = fixture.nativeElement.querySelector(
      '.preset-name-confirm',
    ) as HTMLButtonElement;
    confirm.click();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.renamePreset).toHaveBeenCalledWith('preset.1', 'Renamed');
    expect(wailsSpy.savePreset).not.toHaveBeenCalled();
  });

  it('deletes only after explicit confirmation', async () => {
    selectPreset('preset.1');
    click('.preset-delete');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.deletePreset).not.toHaveBeenCalled();
    const confirm = fixture.nativeElement.querySelector(
      '.preset-delete-confirm',
    ) as HTMLButtonElement;
    confirm.click();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.deletePreset).toHaveBeenCalledWith('preset.1');
    expect(component.selectedId()).toBe('');
  });

  it('exports the tool presets through the save dialog', async () => {
    wailsSpy.saveFileDialog.mockResolvedValue('/tmp/team.ffpreset.json');

    const exportButton = fixture.nativeElement.querySelector(
      '.preset-export',
    ) as HTMLButtonElement;
    exportButton.click();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.exportPresets).toHaveBeenCalledWith(
      '/tmp/team.ffpreset.json',
      'tool.image.compress',
    );
  });

  it('does nothing when the export dialog is cancelled', async () => {
    wailsSpy.saveFileDialog.mockResolvedValue('');

    const exportButton = fixture.nativeElement.querySelector(
      '.preset-export',
    ) as HTMLButtonElement;
    exportButton.click();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.exportPresets).not.toHaveBeenCalled();
  });

  it('imports with the overwrite flag and shows the typed summary', async () => {
    wailsSpy.openImportFileDialog.mockResolvedValue('/tmp/team.ffpreset.json');
    const summary: ImportPresetsResponse = {
      success: true,
      message: 'imported',
      imported: 2,
      skipped: 1,
      conflicts: [
        {
          name: 'Web 400 KB',
          toolId: 'tool.image.compress',
          overwritten: false,
        },
      ],
      invalid: [
        {
          name: 'Legacy',
          toolId: 'tool.image.compress',
          reason: "Option 'nope' is not supported.",
        },
      ],
    };
    wailsSpy.importPresets.mockResolvedValue(summary);

    const overwrite = fixture.nativeElement.querySelector(
      '.preset-import-overwrite',
    ) as HTMLInputElement;
    overwrite.checked = true;
    overwrite.dispatchEvent(new Event('change'));
    detectChanges(fixture);

    const importButton = fixture.nativeElement.querySelector(
      '.preset-import',
    ) as HTMLButtonElement;
    importButton.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.importPresets).toHaveBeenCalledWith(
      '/tmp/team.ffpreset.json',
      true,
    );
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Imported: 2');
    expect(text).toContain('Duplicates found: 1');
    expect(text).toContain('Legacy');
  });

  it('shows a backend failure as an alert', async () => {
    const failure: PresetResponse = {
      success: false,
      message: "A preset named 'Web 400 KB' already exists for this tool.",
    };
    wailsSpy.savePreset.mockResolvedValue(failure);

    click('.preset-save');
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
    setInput('.preset-name-input', 'Web 400 KB');

    const confirm = fixture.nativeElement.querySelector(
      '.preset-name-confirm',
    ) as HTMLButtonElement;
    confirm.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const alert = fixture.nativeElement.querySelector(
      '.preset-bar-error',
    ) as HTMLElement;
    expect(alert).not.toBeNull();
    expect(alert.getAttribute('role')).toBe('alert');
    expect(alert.textContent).toContain('already exists');
  });

  it('refuses to save for a tool that handles sensitive options', async () => {
    fixture.destroy();
    fixture = TestBed.createComponent(PresetBarComponent);
    component = fixture.componentInstance;
    component.toolId = 'tool.pdf.protect';
    component.currentOptions = { mode: 'encrypt' };
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const saveCurrent = fixture.nativeElement.querySelector(
      '.preset-save',
    ) as HTMLButtonElement;
    expect(saveCurrent.disabled).toBe(true);
    expect(fixture.nativeElement.textContent).toContain('sensitive options');
    expect(
      fixture.nativeElement.querySelector('input[type="password"]'),
    ).toBeNull();
  });

  it('refuses to save when the current options carry a password key', async () => {
    fixture.destroy();
    fixture = TestBed.createComponent(PresetBarComponent);
    component = fixture.componentInstance;
    component.toolId = 'tool.image.compress';
    component.currentOptions = { format: 'webp', password: 'hunter2' };
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const saveCurrent = fixture.nativeElement.querySelector(
      '.preset-save',
    ) as HTMLButtonElement;
    expect(saveCurrent.disabled).toBe(true);
    expect(fixture.nativeElement.textContent).toContain('password field');

    saveCurrent.click();
    detectChanges(fixture);
    expect(
      fixture.nativeElement.querySelector('.preset-name-input'),
    ).toBeNull();
  });

  it('never renders a password control', () => {
    expect(
      fixture.nativeElement.querySelector('input[type="password"]'),
    ).toBeNull();
    expect(component.saveBlocked()).toBe(false);
  });

  it('disables apply until a preset is selected', () => {
    const applyButton = fixture.nativeElement.querySelector(
      '.preset-apply',
    ) as HTMLButtonElement;
    expect(applyButton.disabled).toBe(true);
  });

  it('keeps the failure inline when the list cannot be read', async () => {
    wailsSpy.listPresets.mockResolvedValue({
      success: false,
      message: 'Could not read the preset store.',
      presets: [],
    } as ListPresetsResponse);

    fixture.destroy();
    fixture = TestBed.createComponent(PresetBarComponent);
    component = fixture.componentInstance;
    component.toolId = 'tool.image.compress';
    component.currentOptions = {};
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const alert = fixture.nativeElement.querySelector(
      '.preset-bar-error',
    ) as HTMLElement;
    expect(alert).not.toBeNull();
    expect(alert.textContent).toContain('Could not read');
  });
});
