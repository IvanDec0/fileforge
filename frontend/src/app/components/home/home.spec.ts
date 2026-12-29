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
import { Router, provideRouter } from '@angular/router';

import { Home } from './home';
import { I18nService } from '../../services/i18n.service';
import { RecentConversionsService } from '../../services/recent-conversions.service';
import { RecentToolsService } from '../../services/recent-tools.service';
import { JobResult, InsightsResponse, Wails } from '../../services/wails';
import { detectChanges, whenStable } from '../../../testing/fixture';

function insightsResponse(
  overrides: Partial<InsightsResponse> = {},
): InsightsResponse {
  return {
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
    ...overrides,
  };
}

describe('Home', () => {
  let component: Home;
  let fixture: ComponentFixture<Home>;
  let wailsSpy: MockedObject<Wails>;

  beforeEach(async () => {
    localStorage.removeItem('ff-recent-tools');
    localStorage.removeItem('ff-recent-conversions');
    localStorage.removeItem('ff-onboarding-dismissed');
    localStorage.setItem('ff-preferences', JSON.stringify({ language: 'en' }));

    wailsSpy = {
      listTools: vi.fn().mockName('Wails.listTools'),
      isRuntimeAvailable: vi.fn().mockName('Wails.isRuntimeAvailable'),
      openPath: vi.fn().mockName('Wails.openPath'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
      getAutomationStatus: vi.fn().mockName('Wails.getAutomationStatus'),
      listRecipes: vi.fn().mockName('Wails.listRecipes'),
      getInsights: vi.fn().mockName('Wails.getInsights'),
    } as unknown as MockedObject<Wails>;
    wailsSpy.listTools.mockResolvedValue({
      success: true,
      message: 'ok',
      tools: [],
    });
    wailsSpy.listRecipes.mockResolvedValue({
      success: true,
      message: 'ok',
      recipes: [],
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
    wailsSpy.getInsights.mockResolvedValue(insightsResponse());

    await TestBed.configureTestingModule({
      imports: [Home],
      providers: [provideRouter([]), { provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    fixture = TestBed.createComponent(Home);
    component = fixture.componentInstance;
  });

  afterEach(() => {
    localStorage.removeItem('ff-recent-tools');
    localStorage.removeItem('ff-recent-conversions');
    localStorage.removeItem('ff-onboarding-dismissed');
    localStorage.removeItem('ff-preferences');
  });

  function searchInput(): HTMLInputElement {
    return fixture.nativeElement.querySelector(
      '#home-tool-search',
    ) as HTMLInputElement;
  }

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function conversionJob(overrides: Partial<JobResult> = {}): JobResult {
    return {
      jobId: 'job-1',
      success: true,
      message: '',
      toolId: 'tool.image.convert',
      status: 'success',
      progress: { current: 1, total: 1, stage: 'done', message: '' },
      items: [
        {
          inputPath: '/tmp/in/a.png',
          outputPath: '/tmp/out/a.webp',
          success: true,
          message: 'ok',
        },
      ],
      startedAt: Date.now() - 5000,
      endedAt: Date.now() - 1000,
      ...overrides,
    };
  }

  function recordConversion(job: JobResult = conversionJob()): void {
    TestBed.inject(RecentConversionsService).record(job);
  }

  function filterChip(label: string): HTMLButtonElement {
    const chips = Array.from(
      fixture.nativeElement.querySelectorAll(
        '.home-filters .chip',
      ) as NodeListOf<HTMLButtonElement>,
    );
    const chip = chips.find((item) => item.textContent?.trim() === label);

    if (!chip) {
      throw new Error(`Filter chip not found: ${label}`);
    }

    return chip;
  }

  function typeQuery(value: string): void {
    const input = searchInput();
    input.value = value;
    input.dispatchEvent(new Event('input', { bubbles: true }));
    detectChanges(fixture);
  }

  function cardNames(): string[] {
    const titles = fixture.nativeElement.querySelectorAll(
      '.tool-card-title',
    ) as NodeListOf<HTMLElement>;
    return Array.from(titles).map((title) => title.textContent?.trim() ?? '');
  }

  it('loads catalog count from ListTools on init', async () => {
    wailsSpy.listTools.mockResolvedValue({
      success: true,
      message: 'ok',
      tools: [
        {
          manifest: {
            toolId: 'tool.image.convert',
            name: 'Image Convert',
            description: 'convert images',
            domain: 'image',
            capability: 'convert',
            version: '1.0.0',
            supportsSingle: true,
            supportsBatch: true,
            inputExtensions: ['png', 'jpg'],
            outputExtensions: ['webp', 'jpeg'],
            runtimeDependencies: [],
            tags: ['image'],
          },
          state: { status: 'enabled', healthy: true },
        },
        {
          manifest: {
            toolId: 'tool.pdf.merge',
            name: 'PDF Merge',
            description: 'merge pdf files',
            domain: 'pdf',
            capability: 'merge',
            version: '1.0.0',
            supportsSingle: true,
            supportsBatch: false,
            inputExtensions: ['pdf'],
            outputExtensions: ['pdf'],
            runtimeDependencies: [],
            tags: ['pdf'],
          },
          state: { status: 'enabled', healthy: true },
        },
        {
          manifest: {
            toolId: 'tool.image.crop',
            name: 'Image Crop',
            description: 'crop images',
            domain: 'image',
            capability: 'crop',
            version: '1.0.0',
            supportsSingle: true,
            supportsBatch: true,
            inputExtensions: ['png', 'jpg'],
            outputExtensions: ['png', 'jpg'],
            runtimeDependencies: [],
            tags: ['image'],
          },
          state: { status: 'enabled', healthy: true },
        },
        {
          manifest: {
            toolId: 'tool.image.annotate',
            name: 'Image Annotate',
            description: 'annotate images',
            domain: 'image',
            capability: 'annotate',
            version: '1.0.0',
            supportsSingle: true,
            supportsBatch: true,
            inputExtensions: ['png', 'jpg'],
            outputExtensions: ['png', 'jpg'],
            runtimeDependencies: [],
            tags: ['image'],
          },
          state: { status: 'enabled', healthy: true },
        },
        {
          manifest: {
            toolId: 'tool.doc.md_to_pdf',
            name: 'Markdown to PDF',
            description: 'md to pdf',
            domain: 'doc',
            capability: 'tool.doc.md_to_pdf',
            version: 'v1',
            supportsSingle: true,
            supportsBatch: false,
            inputExtensions: ['md'],
            outputExtensions: ['pdf'],
            runtimeDependencies: [],
            tags: ['doc'],
          },
          state: { status: 'enabled', healthy: true },
        },
        {
          manifest: {
            toolId: 'tool.doc.docx_to_pdf',
            name: 'DOCX to PDF',
            description: 'docx to pdf',
            domain: 'doc',
            capability: 'tool.doc.docx_to_pdf',
            version: 'v1',
            supportsSingle: true,
            supportsBatch: true,
            inputExtensions: ['docx'],
            outputExtensions: ['pdf'],
            runtimeDependencies: [],
            tags: ['doc'],
          },
          state: { status: 'enabled', healthy: true },
        },
      ],
    });

    detectChanges(fixture);
    await whenStable(fixture);

    expect(component.catalogToolsCount).toBe(6);
    expect(component.catalogTools.length).toBe(6);
  });

  it('falls back to empty catalog when ListTools fails', async () => {
    wailsSpy.listTools.mockResolvedValue({
      success: false,
      message: 'ipc error',
      tools: [],
    });

    detectChanges(fixture);
    await whenStable(fixture);

    expect(component.catalogToolsCount).toBe(0);
    expect(component.catalogTools).toEqual([]);
  });

  it('delegates runtime availability to wails service', () => {
    wailsSpy.isRuntimeAvailable.mockReturnValue(true);

    expect(component.isRuntimeAvailable()).toBe(true);
  });

  it('renders every workbench tool by default', () => {
    detectChanges(fixture);

    expect(cardNames().length).toBe(72);
    expect(filterChip('All').getAttribute('aria-pressed')).toBe('true');
  });

  it('filters the grid by search query', () => {
    detectChanges(fixture);
    typeQuery('merge');

    expect(cardNames()[0]).toBe('PDF Merge');
    expect(cardNames()).not.toContain('Image Convert');
  });

  it('filters the grid by category', () => {
    detectChanges(fixture);

    filterChip('Image').click();
    detectChanges(fixture);

    expect(cardNames().length).toBe(13);
    expect(component.categoryCounts()['image']).toBe(13);
    expect(cardNames()).toEqual([
      'Image Convert',
      'Image Crop',
      'Image Annotate',
      'Image Compress',
      'Image Watermark',
      'Image OCR',
      'Remove Background',
      'Upscale Image',
      'Restore Faces',
      'Erase Objects',
      'Image Resize',
      'Anonymize Faces',
      'Image Compare',
    ]);
    expect(filterChip('Image').getAttribute('aria-pressed')).toBe('true');
  });

  it('shows the twenty-six PDF tools under the PDF category', () => {
    detectChanges(fixture);

    expect(component.categoryCounts()['pdf']).toBe(26);

    filterChip('PDF').click();
    detectChanges(fixture);

    expect(cardNames()).toEqual([
      'PDF Merge',
      'PDF Split',
      'PDF Crop',
      'PDF Optimize',
      'PDF OCR',
      'PDF Rotate',
      'PDF Remove Pages',
      'PDF Reorder Pages',
      'PDF Extract Images',
      'PDF to Images',
      'Images to PDF',
      'PDF to DOCX',
      'PDF Stamp',
      'PDF N-up',
      'PDF Forms',
      'PDF Protect',
      'PDF Flatten',
      'PDF Conformance',
      'PDF/A Converter',
      'PDF Repair',
      'E-Invoice Inspector',
      'PDF Sign',
      'PDF Verify Signature',
      'PDF Compare',
      'PDF Redact',
      'PDF Page Labels',
    ]);
  });

  it('shows the twelve video tools under the Video category', () => {
    detectChanges(fixture);

    expect(component.categoryCounts()['video']).toBe(12);

    filterChip('Video').click();
    detectChanges(fixture);

    expect(cardNames()).toEqual([
      'Video Convert',
      'Video Trim',
      'Video Enhance',
      'Video Merge',
      'Video Transcribe',
      'Video Subtitles',
      'Video Remux',
      'Audio in Video',
      'Download Media',
      'GIF Export',
      'Contact Sheet',
      'Anonymize Faces in Video',
    ]);
  });

  it('shows the eight audio tools under the Audio category', () => {
    detectChanges(fixture);

    expect(component.categoryCounts()['audio']).toBe(8);

    filterChip('Audio').click();
    detectChanges(fixture);

    expect(cardNames()).toEqual([
      'Extract Audio',
      'Audio Convert',
      'Normalize Audio',
      'Audio Cleanup',
      'Trim Silence',
      'Audio Merge',
      'Audio Chapters',
      'Audio Tags',
    ]);
  });

  it('opens the first filtered tool when Enter is pressed', () => {
    const router = TestBed.inject(Router);
    const navigate = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);

    detectChanges(fixture);
    typeQuery('merge');

    searchInput().dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Enter',
        bubbles: true,
        cancelable: true,
      }),
    );

    expect(navigate).toHaveBeenCalledWith('/pdf-merge');
  });

  it('restores every tool when filters are cleared', () => {
    detectChanges(fixture);
    typeQuery('zzzz');

    expect(fixture.nativeElement.querySelector('.empty-state')).not.toBeNull();

    (
      fixture.nativeElement.querySelector(
        '.empty-state-action',
      ) as HTMLButtonElement
    ).click();
    detectChanges(fixture);

    expect(cardNames().length).toBe(72);
    expect(searchInput().value).toBe('');
    expect(filterChip('All').getAttribute('aria-pressed')).toBe('true');
  });

  it('shows recently used tools when no filter is active', () => {
    const recentTools = TestBed.inject(RecentToolsService);
    recentTools.record('/pdf-merge');

    detectChanges(fixture);

    const section = fixture.nativeElement.querySelector(
      '.home-recent',
    ) as HTMLElement | null;
    expect(section).not.toBeNull();
    expect(section?.textContent).toContain('PDF Merge');
  });

  it('renders the recipe cards outside the tool grid', () => {
    detectChanges(fixture);

    const cards = fixture.nativeElement.querySelectorAll(
      '.home-recipe-card',
    ) as NodeListOf<HTMLElement>;
    expect(cards.length).toBe(8);

    expect(cards[0].textContent).toContain('Email PDF');
    expect(cards[0].textContent).toContain('Target size');
    expect(cards[0].textContent).toContain('Use recipe');
    expect(cards[0].querySelector('a')?.getAttribute('href')).toBe(
      '/recipe/email-pdf',
    );

    expect(cards[1].textContent).toContain('Web image set');
    expect(cards[1].textContent).toContain('ZIP + srcset');
    expect(cards[1].querySelector('a')?.getAttribute('href')).toBe(
      '/recipe/web-image-set',
    );

    expect(cards[2].textContent).toContain('Social clip');
    expect(cards[2].textContent).toContain('MP4 + WebM');
    expect(cards[2].textContent).toContain('Use recipe');
    expect(cards[2].querySelector('a')?.getAttribute('href')).toBe(
      '/recipe/social-clip',
    );

    expect(cards[3].textContent).toContain('Clean scan');
    expect(cards[3].textContent).toContain('Local OCR');
    expect(cards[3].textContent).toContain('Searchable PDF');
    expect(cards[3].textContent).toContain('Text sidecar');
    expect(cards[3].textContent).toContain('PDF');
    expect(cards[3].textContent).toContain('TXT');
    expect(cards[3].textContent).toContain('Use recipe');
    expect(cards[3].querySelector('a')?.getAttribute('href')).toBe(
      '/recipe/clean-scan',
    );

    expect(cards[4].textContent).toContain('Burned-in subtitles');
    expect(cards[4].textContent).toContain('Local Whisper');
    expect(cards[4].textContent).toContain('Synchronized burn-in');
    expect(cards[4].textContent).toContain('SRT sidecar');
    expect(cards[4].textContent).toContain('MP4');
    expect(cards[4].textContent).toContain('SRT');
    expect(cards[4].textContent).toContain('Use recipe');
    expect(cards[4].querySelector('a')?.getAttribute('href')).toBe(
      '/recipe/burned-subtitles',
    );

    expect(cards[5].textContent).toContain('Archive document');
    expect(cards[5].textContent).toContain('PDF/A-2');
    expect(cards[5].textContent).toContain('SHA-256 checksum');
    expect(cards[5].textContent).toContain('Optional sidecar');
    expect(cards[5].textContent).toContain('Use recipe');
    expect(cards[5].querySelector('a')?.getAttribute('href')).toBe(
      '/recipe/archive-document',
    );

    expect(cards[6].textContent).toContain('ID photo');
    expect(cards[6].textContent).toContain('AR / EU / US presets');
    expect(cards[6].textContent).toContain('300 DPI exact size');
    expect(cards[6].textContent).toContain('Print sheet + cut guides');
    expect(cards[6].textContent).toContain('Use recipe');
    expect(cards[6].querySelector('a')?.getAttribute('href')).toBe(
      '/recipe/id-photo',
    );

    expect(query<HTMLElement>('.home-recipes')?.textContent).toContain(
      'Outcomes, not one tool at a time.',
    );
    expect(cardNames().length).toBe(72);
  });

  it('hides recipes while a search query is active', () => {
    detectChanges(fixture);
    typeQuery('pdf');

    expect(query('.home-recipes')).toBeNull();
  });

  it('shows the weekly card from the 7d insights range', async () => {
    wailsSpy.getInsights.mockResolvedValue(
      insightsResponse({
        kpi: {
          files: 12,
          attempts: 16,
          jobs: 5,
          successRate: 0.75,
          inputBytes: 2000000,
          outputBytes: 1000000,
          netBytes: -1000000,
          activeDays: 3,
          streak: 2,
        },
        timeSaved: { minutes: 30, itemsWithoutBaseline: 2 },
      }),
    );

    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.getInsights).toHaveBeenCalledWith('7d');
    const card = query<HTMLElement>('.home-weekly');
    expect(card).not.toBeNull();
    expect(card?.textContent).toContain('Your last seven days');
    expect(card?.textContent).toContain('12');
    expect(card?.textContent).toContain('75%');
    expect(card?.querySelector('a')?.getAttribute('href')).toBe('/insights');
    expect(card?.querySelector('.home-weekly-skeleton')).toBeNull();
  });

  it('hides the weekly card when statistics are disabled', async () => {
    wailsSpy.getInsights.mockResolvedValue(
      insightsResponse({
        enabled: false,
        kpi: {
          files: 4,
          attempts: 4,
          jobs: 2,
          successRate: 1,
          inputBytes: 100,
          outputBytes: 200,
          netBytes: 100,
          activeDays: 1,
          streak: 1,
        },
      }),
    );

    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(query('.home-weekly')).toBeNull();
  });

  it('hides the weekly card when the week has no jobs', async () => {
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(query('.home-weekly')).toBeNull();
  });

  it('shows a quiet weekly error without breaking the rest of Home', async () => {
    wailsSpy.getInsights.mockResolvedValue({
      ...insightsResponse(),
      success: false,
      message: 'backend offline',
    });

    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    const error = query<HTMLElement>('.home-weekly-error');
    expect(error).not.toBeNull();
    expect(error?.textContent).toContain(
      'The weekly summary is unavailable right now.',
    );
    expect(query('#home-tool-search')).not.toBeNull();
    expect(cardNames().length).toBe(72);
  });

  it('shows a skeleton while the week loads', () => {
    detectChanges(fixture);

    expect(query('.home-weekly-skeleton')).not.toBeNull();
  });

  it('shows folder rules with active count, last run and the manage link', async () => {
    wailsSpy.getAutomationStatus.mockResolvedValue({
      success: true,
      message: 'ok',
      totalRules: 2,
      activeRules: 1,
      lastRunAt: Date.now() - 5 * 60000,
      lastStatus: 'failed',
      lastMessage: 'Ghostscript is missing.',
      lastFile: '/tmp/in/a.pdf',
    });

    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    const section = query<HTMLElement>('.home-automation');
    expect(section).not.toBeNull();
    expect(section?.textContent).toContain('1 of 2 rules active');
    expect(section?.textContent).toContain('5 min ago');
    expect(section?.textContent).toContain('Failed');
    expect(section?.querySelector('a')?.getAttribute('href')).toBe(
      '/automations',
    );
    expect(cardNames().length).toBe(72);
  });

  it('hides the folder-rule card when there are no rules', async () => {
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);

    expect(query('.home-automation')).toBeNull();
  });

  it('hides the recent conversions section when the history is empty', () => {
    detectChanges(fixture);

    expect(query('.home-conversions')).toBeNull();
  });

  it('renders recent conversions with tool, status, time and output summary', () => {
    recordConversion();

    detectChanges(fixture);

    const section = query<HTMLElement>('.home-conversions');
    expect(section).not.toBeNull();
    expect(section?.textContent).toContain('Recent conversions');
    expect(section?.textContent).toContain('Image Convert');
    expect(section?.textContent).toContain('Success');
    expect(section?.textContent).toContain('Just now');
    expect(query<HTMLElement>('.home-conversion-file')?.textContent).toContain(
      'a.webp',
    );
    expect(query<HTMLElement>('.home-conversion-dir')?.textContent).toContain(
      '/tmp/out',
    );
    expect(
      query<HTMLElement>('.home-conversions-count')?.textContent,
    ).toContain('1 finished');
  });

  it('summarizes multiple outputs as a count and the first file name', () => {
    recordConversion(
      conversionJob({
        toolId: 'tool.pdf.split',
        items: [
          {
            inputPath: '/tmp/in/a.pdf',
            outputPath: '/tmp/out/a_pages',
            outputs: ['/tmp/out/a_pages/one.pdf', '/tmp/out/a_pages/two.pdf'],
            success: true,
            message: 'ok',
          },
        ],
      }),
    );

    detectChanges(fixture);

    expect(query<HTMLElement>('.home-conversion-file')?.textContent).toContain(
      '2 files · one.pdf + more',
    );
  });

  it('shows failed conversions without open or reveal actions', () => {
    recordConversion(
      conversionJob({
        status: 'failed',
        items: [
          {
            inputPath: '/tmp/in/a.png',
            outputPath: '',
            success: false,
            message: 'failed',
          },
        ],
      }),
    );

    detectChanges(fixture);

    expect(query<HTMLElement>('.home-conversion')?.textContent).toContain(
      'Failed',
    );
    expect(query<HTMLElement>('.home-conversion')?.textContent).toContain(
      'No files created',
    );
    expect(query('.home-conversion-open')).toBeNull();
    expect(query('.home-conversion-reveal')).toBeNull();
  });

  it('opens the first output and reveals its folder', async () => {
    recordConversion();
    detectChanges(fixture);

    query<HTMLButtonElement>('.home-conversion-open')?.click();
    query<HTMLButtonElement>('.home-conversion-reveal')?.click();
    await whenStable(fixture);

    expect(wailsSpy.openPath).toHaveBeenCalledWith('/tmp/out/a.webp');
    expect(wailsSpy.revealInFolder).toHaveBeenCalledWith('/tmp/out');
  });

  it('shows a quiet message when opening fails', async () => {
    recordConversion();
    detectChanges(fixture);
    wailsSpy.openPath.mockResolvedValue({
      success: false,
      message: '<!DOCTYPE html><html><body>Cannot POST</body></html>',
    });

    query<HTMLButtonElement>('.home-conversion-open')?.click();
    await whenStable(fixture);
    detectChanges(fixture);

    const message =
      query<HTMLElement>('.home-conversion-message')?.textContent ?? '';
    expect(message).toContain('The file could not be opened.');
    expect(message).not.toContain('DOCTYPE');
  });

  it('clears recent conversions', () => {
    recordConversion();
    detectChanges(fixture);

    query<HTMLButtonElement>('.home-conversions-clear')?.click();
    detectChanges(fixture);

    expect(query('.home-conversions')).toBeNull();
    expect(localStorage.getItem('ff-recent-conversions')).toBe('[]');
  });

  it('formats relative timestamps', () => {
    const now = Date.now();

    expect(component.relativeTime(now)).toBe('Just now');
    expect(component.relativeTime(now - 5 * 60000 - 1000)).toBe('5 min ago');
    expect(component.relativeTime(now - 2 * 3600000 - 1000)).toBe('2 h ago');
    expect(component.relativeTime(0)).toBe('');
  });

  it('renders the onboarding strip and dismisses it persistently', () => {
    detectChanges(fixture);

    const strip = query<HTMLElement>('.home-onboarding');
    expect(strip).not.toBeNull();
    expect(strip?.textContent).toContain('Drop files');
    expect(strip?.textContent).toContain('Pick a tool');
    expect(strip?.textContent).toContain('Open the result');
    expect(strip?.textContent).toContain(
      'Everything runs on this machine. No uploads, no accounts.',
    );
    expect(
      query<HTMLButtonElement>('.home-onboarding-dismiss')?.getAttribute(
        'aria-label',
      ),
    ).toBe('Dismiss getting started');

    query<HTMLButtonElement>('.home-onboarding-dismiss')?.click();
    detectChanges(fixture);

    expect(query('.home-onboarding')).toBeNull();
    expect(localStorage.getItem('ff-onboarding-dismissed')).toBe('1');
  });

  it('keeps onboarding hidden when dismissal was saved earlier', () => {
    localStorage.setItem('ff-onboarding-dismissed', '1');
    const fresh = TestBed.createComponent(Home);

    detectChanges(fresh);

    expect(fresh.nativeElement.querySelector('.home-onboarding')).toBeNull();
    fresh.destroy();
  });

  it('renders the home copy in Spanish when the locale is Spanish', async () => {
    const i18n = TestBed.inject(I18nService);
    i18n.setLocale('es');
    await i18n.ensureSpanishLoaded();

    detectChanges(fixture);

    const title = query<HTMLElement>('.home-title')
      ?.textContent?.replace(/\s+/g, ' ')
      .trim();
    expect(title).toBe(
      'Todas las herramientas de archivo. Un solo espacio de trabajo.',
    );
    expect(query<HTMLElement>('.home-sub')?.textContent).toContain(
      'Convierte, recorta, une y anota sin salir de tu equipo.',
    );
    expect(searchInput().placeholder).toBe(
      'Encuentra una herramienta: prueba «unir» o «webp»',
    );
    expect(filterChip('Todas').getAttribute('aria-pressed')).toBe('true');
    expect(cardNames()).toContain('Unir PDF');

    const recipeCards = fixture.nativeElement.querySelectorAll(
      '.home-recipe-card',
    ) as NodeListOf<HTMLElement>;
    expect(recipeCards[0].textContent).toContain('Unir si hace falta');
    expect(recipeCards[0].textContent).toContain('Usar receta');
  });
});
