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
});
