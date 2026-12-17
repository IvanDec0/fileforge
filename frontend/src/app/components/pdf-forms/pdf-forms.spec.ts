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

import { PdfForms } from './pdf-forms';
import { I18nService } from '../../services/i18n.service';
import { clearToolStorage } from '../../../testing/tool-storage';
import {
  FileInfo,
  JobRequest,
  PlanJobResponse,
  Wails,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

describe('PdfForms', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<PdfForms>;
  let component: PdfForms;
  let wailsSpy: MockedObject<Wails>;

  function planResponse(request: JobRequest): PlanJobResponse {
    return {
      success: true,
      message: 'ok',
      outputs: request.inputPaths.map((inputPath) => ({
        inputPath,
        outputPath: inputPath.replace(
          /\.[^./\\]+$/,
          request.options?.['mode'] === 'list' ? '_form.json' : '_filled.pdf',
        ),
        outputKind: 'file',
        outputCount: 1,
        exists: false,
        adjusted: false,
      })),
      effectiveOptions: request.options,
      warnings: [],
    };
  }

  function fileInfo(path: string): FileInfo {
    return {
      path,
      name: path.split('/').pop() ?? path,
      directory: '/tmp/in',
      extension: 'pdf',
      sizeBytes: 4096,
      pageCount: 1,
      kind: 'pdf',
      exists: true,
    };
  }

  beforeEach(async () => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
    wailsSpy = {
      planJob: vi.fn().mockName('Wails.planJob'),
      inspectFiles: vi.fn().mockName('Wails.inspectFiles'),
      runJob: vi.fn().mockName('Wails.runJob'),
      getJobStatus: vi.fn().mockName('Wails.getJobStatus'),
      cancelJob: vi.fn().mockName('Wails.cancelJob'),
      openPath: vi.fn().mockName('Wails.openPath'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
      openMultipleFilesDialog: vi
        .fn()
        .mockName('Wails.openMultipleFilesDialog'),
      openDirectoryDialog: vi.fn().mockName('Wails.openDirectoryDialog'),
      isRuntimeAvailable: vi.fn().mockName('Wails.isRuntimeAvailable'),
      listTools: vi.fn().mockName('Wails.listTools'),
      validateJob: vi.fn().mockName('Wails.validateJob'),
      getThumbnail: vi.fn().mockName('Wails.getThumbnail'),
    } as unknown as MockedObject<Wails>;

    wailsSpy.planJob.mockImplementation((request: JobRequest) =>
      Promise.resolve(planResponse(request)),
    );
    wailsSpy.inspectFiles.mockImplementation((paths: string[]) =>
      Promise.resolve({
        success: true,
        message: 'ok',
        files: paths.map((path) => fileInfo(path)),
      }),
    );
    wailsSpy.runJob.mockResolvedValue({
      success: true,
      message: 'queued',
      jobId: 'job-forms',
      status: 'queued',
    });
    wailsSpy.getJobStatus.mockResolvedValue({
      success: true,
      message: 'running',
      found: false,
    });
    wailsSpy.cancelJob.mockResolvedValue({
      success: true,
      message: 'cancelled',
      jobId: 'job-forms',
    });
    wailsSpy.openPath.mockResolvedValue({ success: true, message: 'opened' });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'revealed',
    });
    wailsSpy.openMultipleFilesDialog.mockResolvedValue([]);
    wailsSpy.openDirectoryDialog.mockResolvedValue('');
    wailsSpy.getThumbnail.mockResolvedValue(null);
    wailsSpy.isRuntimeAvailable.mockReturnValue(true);
    wailsSpy.listTools.mockResolvedValue({
      success: true,
      message: 'ok',
      tools: [],
    });
    wailsSpy.validateJob.mockResolvedValue({
      success: true,
      message: 'ok',
      valid: true,
    });

    await TestBed.configureTestingModule({
      imports: [PdfForms],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(PdfForms);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('starts in list mode with no fields and a read-fields action', () => {
    expect(component.mode()).toBe('list');
    expect(component.fields().length).toBe(0);
    expect(component.primaryLabel()).toBe('Add PDFs to continue');
    const listButton = fixture.nativeElement.querySelector(
      '[data-forms-mode="list"]',
    ) as HTMLButtonElement;
    expect(listButton.getAttribute('aria-pressed')).toBe('true');
  });

  it('renders a type-appropriate input per field', () => {
    component.fields.set([
      { name: 'name', type: 'text', value: 'Alice' },
      { name: 'agree', type: 'checkbox', value: true },
      {
        name: 'city',
        type: 'combo',
        value: 'Paris',
        options: ['Paris', 'Rome'],
      },
      { name: 'color', type: 'radio', value: 'red', options: ['red', 'blue'] },
      { name: 'tags', type: 'list', value: ['a'], options: ['a', 'b'] },
    ]);
    detectChanges(fixture);

    const text = fixture.nativeElement.querySelector(
      '[data-field="name"] input',
    ) as HTMLInputElement;
    expect(text.type).toBe('text');
    expect(text.value).toBe('Alice');
    const checkbox = fixture.nativeElement.querySelector(
      '[data-field="agree"] input',
    ) as HTMLInputElement;
    expect(checkbox.type).toBe('checkbox');
    expect(checkbox.checked).toBe(true);
    expect(
      fixture.nativeElement.querySelector('[data-field="city"] select'),
    ).not.toBeNull();
    expect(
      fixture.nativeElement.querySelector('[data-field="color"] select'),
    ).not.toBeNull();
    expect(
      fixture.nativeElement.querySelector('[data-field="tags"] select')
        .multiple,
    ).toBe(true);
  });

  it('disables filling until fields are read and a value exists', () => {
    component.selectMode('fill');
    detectChanges(fixture);
    expect(component.canRun()).toBe(false);

    component.fields.set([{ name: 'name', type: 'text', value: 'Alice' }]);
    component.values.set({ name: 'Bob' });
    component.onPathsSelected(['/tmp/in/form.pdf']);
    detectChanges(fixture);

    expect(component.canRun()).toBe(true);
  });

  it('exports the values in the pdfcpu form JSON shape and imports them back', () => {
    component.fields.set([
      { name: 'name', type: 'text', value: 'Alice' },
      { name: 'agree', type: 'checkbox', value: true },
    ]);
    component.values.set({ name: 'Bob', agree: false });

    component.exportValues();
    const exported = JSON.parse(component.jsonText()) as {
      forms: Array<{
        textfield: Array<{
          name: string;
          id: string;
          value: string;
        }>;
        checkbox: Array<{
          name: string;
          value: boolean;
        }>;
      }>;
    };
    expect(exported.forms[0].textfield[0]).toEqual({
      name: 'name',
      id: 'name',
      value: 'Bob',
    });
    expect(exported.forms[0].checkbox[0].value).toBe(false);

    component.values.set({});
    component.importValues();
    expect(component.values()['name']).toBe('Bob');
    expect(component.values()['agree']).toBe(false);
  });

  it('sends exactly the manifest option keys in fill mode', async () => {
    component.fields.set([{ name: 'name', type: 'text', value: 'Alice' }]);
    component.values.set({ name: 'Bob' });
    component.lockAfterFill.set(true);
    component.selectMode('fill');
    component.onPathsSelected(['/tmp/in/form.pdf']);
    await vi.advanceTimersByTimeAsync(0);
    await vi.advanceTimersByTimeAsync(200);
    await vi.advanceTimersByTimeAsync(0);

    const request = vi.mocked(wailsSpy.planJob).mock.lastCall![0] as JobRequest;
    expect(request.toolId).toBe('tool.pdf.forms');
    expect(request.options).toEqual({
      mode: 'fill',
      values: { name: 'Bob' },
      lock: true,
    });
  });

  it('renders the page copy in Spanish', async () => {
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(fixture.nativeElement.textContent).toContain('Leer y rellenar');
    expect(fixture.nativeElement.textContent).toContain('Listar campos');
  });

  it('exports every field type and reports when there are no fields', () => {
    component.exportValues();
    expect(component.actionMessage()).toBe(
      'Read the fields before exporting values.',
    );
    expect(component.jsonText()).toBe('');

    component.fields.set([
      { name: 'name', type: 'text', value: 'Alice' },
      { name: 'date', type: 'date', value: '2026-01-15' },
      { name: 'agree', type: 'checkbox', value: true },
      { name: 'color', type: 'radio', value: 'red', options: ['red', 'blue'] },
      { name: 'city', type: 'combo', value: 'Paris', options: ['Paris', 'Rome'] },
      { name: 'tags', type: 'list', value: ['a'], options: ['a', 'b'] },
    ]);
    component.values.set({
      name: 'Bob',
      date: '2026-02-01',
      agree: false,
      color: 'blue',
      city: 'Rome',
      tags: ['a', 'b'],
    });

    component.exportValues();
    const exported = JSON.parse(component.jsonText()) as {
      header: Record<string, unknown>;
      forms: Array<Record<string, unknown>>;
    };
    expect(exported.header).toEqual({ source: 'fileforge' });
    expect(exported.forms).toHaveLength(1);
    expect(exported.forms[0]).toEqual({
      textfield: [{ name: 'name', id: 'name', value: 'Bob' }],
      datefield: [{ name: 'date', id: 'date', value: '2026-02-01' }],
      checkbox: [{ name: 'agree', id: 'agree', value: false }],
      radiobuttongroup: [{ name: 'color', id: 'color', value: 'blue' }],
      combobox: [{ name: 'city', id: 'city', value: 'Rome' }],
      listbox: [{ name: 'tags', id: 'tags', values: ['a', 'b'] }],
    });
    expect(component.actionMessage()).toBe('Form JSON exported.');
  });

  it('rejects empty and invalid JSON without changing values', () => {
    component.values.set({ existing: 'keep' });
    for (const input of ['', '   ', '{broken', '{"forms":']) {
      component.jsonText.set(input);
      expect(() => component.importValues()).not.toThrow();
      expect(component.actionMessage()).toBe(
        'That text is not a pdfcpu form JSON document.',
      );
      expect(component.values()).toEqual({ existing: 'keep' });
    }
  });

  it('rejects non-object roots and malformed form containers without crashing', () => {
    component.values.set({ existing: 'keep' });
    const inputs = [
      'null',
      '[]',
      '"text"',
      '42',
      'true',
      '{}',
      '{"forms":null}',
      '{"forms":[]}',
      '{"forms":"nope"}',
      '{"forms":[null]}',
      '{"forms":["nope"]}',
      '{"forms":[[]]}',
      '{"forms":[{"textfield":[]}]}',
      '{"forms":[{"textfield":"wrong-type"}]}',
      '{"forms":[{"textfield":{}}]}',
      '{"forms":[{"textfield":42}]}',
      '{"forms":[{"textfield":null}]}',
      '{"forms":[{"checkbox":[null]}]}',
      '{"forms":[{"unknown":[{"name":"x","value":"y"}]}]}',
    ];

    for (const input of inputs) {
      component.jsonText.set(input);
      expect(() => component.importValues()).not.toThrow();
      expect(component.actionMessage()).toBe(
        'That text is not a pdfcpu form JSON document.',
      );
      expect(component.values()).toEqual({ existing: 'keep' });
    }
  });

  it('ignores malformed field entries and imports valid values', () => {
    component.values.set({ existing: 'keep' });
    component.jsonText.set(
      JSON.stringify({
        forms: [
          {
            textfield: [
              null,
              'bad',
              42,
              [],
              { value: 'no-name' },
              { id: '  id-only  ', value: ' by-id ' },
              { name: '  name  ', value: 'value' },
              { name: 'blank-value' },
              { name: 'non-string', value: 123 },
              { name: 'kept', value: 'ok', unknown: true },
            ],
            datefield: 'not-an-array',
            checkbox: [
              null,
              'bad',
              { name: 'flag', value: 'true' },
              { name: 'flag-off', value: false },
              { id: 'id-flag', value: true },
            ],
            radiobuttongroup: [
              null,
              { name: 'radio' },
              { name: 'radio2', value: 'x' },
            ],
            combobox: [null, { name: 'combo', value: 'v' }],
            listbox: [
              null,
              'bad',
              { name: 'list', values: ['a', 2] },
              { name: 'list-default' },
            ],
          },
        ],
      }),
    );

    expect(() => component.importValues()).not.toThrow();
    expect(component.values()).toEqual({
      existing: 'keep',
      'id-only': ' by-id ',
      name: 'value',
      'blank-value': '',
      'non-string': 123,
      kept: 'ok',
      flag: false,
      'flag-off': false,
      'id-flag': true,
      radio: '',
      radio2: 'x',
      combo: 'v',
      list: ['a', 2],
      'list-default': [],
    });
    expect(component.actionMessage()).toBe('Imported 13 values.');
  });

  it('falls back to defaults for malformed field values in exports', () => {
    component.fields.set([
      { name: 'text', type: 'text', value: 42 },
      { name: 'checkbox', type: 'checkbox', value: 'yes' },
      { name: 'list', type: 'list', value: ['a', 2, 'b'] },
    ]);
    component.values.set({ list: 'single' });
    component.exportValues();

    const exported = JSON.parse(component.jsonText()) as {
      forms: Array<{
        textfield: Array<Record<string, unknown>>;
        checkbox: Array<Record<string, unknown>>;
        listbox: Array<Record<string, unknown>>;
      }>;
    };
    expect(exported.forms[0].textfield[0]).toEqual({
      name: 'text',
      id: 'text',
      value: '',
    });
    expect(exported.forms[0].checkbox[0]).toEqual({
      name: 'checkbox',
      id: 'checkbox',
      value: false,
    });
    expect(exported.forms[0].listbox[0]).toEqual({
      name: 'list',
      id: 'list',
      values: ['single'],
    });

    component.values.set({
      text: 'typed',
      checkbox: true,
      list: 123,
    });
    component.exportValues();
    const typed = JSON.parse(component.jsonText()) as typeof exported;
    expect(typed.forms[0].textfield[0]['value']).toBe('typed');
    expect(typed.forms[0].checkbox[0]['value']).toBe(true);
    expect(typed.forms[0].listbox[0]['values']).toEqual(['a', 'b']);
  });
});
