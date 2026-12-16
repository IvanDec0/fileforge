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
import type { Editor, JSONContent } from '@tiptap/core';
import { CellSelection } from '@tiptap/pm/tables';

import { DocumentEditor } from './document-editor';
import type { DocumentExportFormat } from './document-editor';
import {
  DOCUMENT_DRAFT_KEY,
  DOCUMENT_MARK_TYPES,
  DOCUMENT_NODE_TYPES,
  DOCUMENT_VERSION,
  defaultSettings,
  type DocumentSettings,
} from './document-model';
import { Wails } from '../../services/wails';
import type {
  DocumentExportResponse,
  DocumentImageResponse,
  DocumentOpenResponse,
  DocumentSaveResponse,
} from '../../services/wails';
import { detectChanges } from '../../../testing/fixture';

function paragraph(text: string): JSONContent {
  return {
    type: 'doc',
    content: [{ type: 'paragraph', content: [{ type: 'text', text }] }],
  };
}

function openResponse(
  overrides: Partial<DocumentOpenResponse> = {},
): DocumentOpenResponse {
  return {
    success: true,
    canceled: false,
    message: '',
    path: '',
    content: '',
    ...overrides,
  };
}

function saveResponse(
  overrides: Partial<DocumentSaveResponse> = {},
): DocumentSaveResponse {
  return {
    success: true,
    canceled: false,
    message: '',
    path: '',
    ...overrides,
  };
}

function exportResponse(
  overrides: Partial<DocumentExportResponse> = {},
): DocumentExportResponse {
  return {
    success: true,
    canceled: false,
    message: '',
    path: '',
    assetsDir: '',
    ...overrides,
  };
}

function imageResponse(
  overrides: Partial<DocumentImageResponse> = {},
): DocumentImageResponse {
  return {
    success: true,
    canceled: false,
    message: '',
    dataUrl: '',
    name: '',
    mimeType: '',
    width: 0,
    height: 0,
    sizeBytes: 0,
    ...overrides,
  };
}

describe('DocumentEditor', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<DocumentEditor>;
  let component: DocumentEditor;
  let wails: MockedObject<Wails>;

  beforeEach(async () => {
    localStorage.removeItem(DOCUMENT_DRAFT_KEY);
    wails = {
      openDocument: vi.fn().mockName('Wails.openDocument'),
      saveDocument: vi.fn().mockName('Wails.saveDocument'),
      exportDocument: vi.fn().mockName('Wails.exportDocument'),
      pickDocumentImage: vi.fn().mockName('Wails.pickDocumentImage'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
      importMarkdownDocument: vi.fn().mockName('Wails.importMarkdownDocument'),
      importDOCXDocument: vi.fn().mockName('Wails.importDOCXDocument'),
    } as unknown as MockedObject<Wails>;
    wails.openDocument.mockResolvedValue(openResponse({ canceled: true }));
    wails.saveDocument.mockResolvedValue(saveResponse({ canceled: true }));
    wails.exportDocument.mockResolvedValue(exportResponse({ canceled: true }));
    wails.pickDocumentImage.mockResolvedValue(
      imageResponse({ canceled: true }),
    );
    wails.revealInFolder.mockResolvedValue({ success: true, message: 'ok' });
    wails.importMarkdownDocument.mockResolvedValue(
      openResponse({ canceled: true }),
    );
    wails.importDOCXDocument.mockResolvedValue(
      openResponse({ canceled: true }),
    );

    await TestBed.configureTestingModule({
      imports: [DocumentEditor],
      providers: [{ provide: Wails, useValue: wails }],
    }).compileComponents();

    fixture = TestBed.createComponent(DocumentEditor);
    detectChanges(fixture);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    fixture.destroy();
    localStorage.removeItem(DOCUMENT_DRAFT_KEY);
  });

  function editor(): Editor {
    const instance = component.editor();
    expect(instance, 'editor instance').not.toBeNull();
    return instance as Editor;
  }

  function click(selector: string): void {
    const element = fixture.nativeElement.querySelector(
      selector,
    ) as HTMLElement | null;
    expect(element, selector).not.toBeNull();
    element?.click();
    detectChanges(fixture);
  }

  function topNodes(): JSONContent[] {
    return component.currentJson().content.content ?? [];
  }

  function marksOfFirstText(): string[] {
    return (topNodes()[0]?.content?.[0]?.marks ?? []).map(
      (mark) => mark.type ?? '',
    );
  }

  function setDocText(text: string): void {
    const instance = editor();
    instance.commands.setContent(paragraph(text));
    instance.commands.selectAll();
    detectChanges(fixture);
  }

  function selectBlockType(value: string): void {
    const select = fixture.nativeElement.querySelector(
      '[data-testid="block-type"]',
    ) as HTMLSelectElement;
    select.value = value;
    select.dispatchEvent(new Event('change'));
    detectChanges(fixture);
  }

  function typeFootnoteText(value: string): void {
    const input = fixture.nativeElement.querySelector(
      '[data-testid="footnote-input"]',
    ) as HTMLInputElement;
    expect(input, 'footnote input').not.toBeNull();
    input.value = value;
    input.dispatchEvent(new Event('input'));
    detectChanges(fixture);
  }

  function query<T extends HTMLElement>(testId: string): T {
    const element = fixture.nativeElement.querySelector(
      `[data-testid="${testId}"]`,
    ) as T | null;
    expect(element, testId).not.toBeNull();
    return element as T;
  }

  function setInput(testId: string, value: string): void {
    const input = query<HTMLInputElement>(testId);
    input.value = value;
    input.dispatchEvent(new Event('input'));
    detectChanges(fixture);
  }

  function setSelect(testId: string, value: string): void {
    const select = query<HTMLSelectElement>(testId);
    select.value = value;
    select.dispatchEvent(new Event('change'));
    detectChanges(fixture);
  }

  function setCheckbox(testId: string, checked: boolean): void {
    const input = query<HTMLInputElement>(testId);
    input.checked = checked;
    input.dispatchEvent(new Event('change'));
    detectChanges(fixture);
  }

  it('mounts with an empty autofocused document', () => {
    expect(component.editor()).not.toBeNull();
    expect(topNodes()[0]?.type).toBe('paragraph');
    expect(component.dirty()).toBe(false);
    expect(component.draftRestored()).toBe(false);
    expect(component.zoom()).toBe(100);
  });

  it('toggles bold, italic and underline marks in the JSON', () => {
    setDocText('Marks');

    click('[data-action="bold"]');
    expect(marksOfFirstText()).toEqual(['bold']);

    click('[data-action="bold"]');
    expect(marksOfFirstText()).toEqual([]);

    click('[data-action="italic"]');
    click('[data-action="underline"]');
    expect(marksOfFirstText()).toEqual(['italic', 'underline']);
  });

  it('changes the block type from the select', () => {
    setDocText('Heading');

    selectBlockType('2');

    expect(topNodes()[0]?.type).toBe('heading');
    expect(topNodes()[0]?.attrs?.['level']).toBe(2);

    selectBlockType('paragraph');
    expect(topNodes()[0]?.type).toBe('paragraph');
  });

  it('applies alignment as a textAlign attribute', () => {
    setDocText('Aligned');

    click('[data-action="align-center"]');
    expect(topNodes()[0]?.attrs?.['textAlign']).toBe('center');

    click('[data-action="align-right"]');
    expect(topNodes()[0]?.attrs?.['textAlign']).toBe('right');
  });

  it('creates bullet, ordered and task lists', () => {
    setDocText('Item');
    click('[data-action="bullet-list"]');
    expect(topNodes()[0]?.type).toBe('bulletList');

    setDocText('Item');
    click('[data-action="ordered-list"]');
    expect(topNodes()[0]?.type).toBe('orderedList');

    setDocText('Item');
    click('[data-action="task-list"]');
    expect(topNodes()[0]?.type).toBe('taskList');
    expect(topNodes()[0]?.content?.[0]?.type).toBe('taskItem');
  });

  it('creates blockquotes, code blocks and horizontal rules', () => {
    setDocText('Quote');
    click('[data-action="blockquote"]');
    expect(topNodes()[0]?.type).toBe('blockquote');

    setDocText('code');
    click('[data-action="code-block"]');
    expect(topNodes()[0]?.type).toBe('codeBlock');

    editor().commands.setTextSelection(1);
    click('[data-action="horizontal-rule"]');
    expect(topNodes().map((node) => node.type)).toContain('horizontalRule');
  });

  it('inserts a 3x3 table through the table menu', () => {
    setDocText('Table');
    click('[data-action="table-menu"]');
    click('[data-action="insert-table"]');

    const table = topNodes()[0];
    expect(table?.type).toBe('table');
    expect(table?.content?.length).toBe(3);
    expect(table?.content?.[0]?.content?.length).toBe(3);
    expect(table?.content?.[0]?.content?.[0]?.type).toBe('tableCell');
  });

  it('merges cells and exports colspan without colwidth', () => {
    component.loadDocument({
      settings: defaultSettings(),
      content: {
        type: 'doc',
        content: [
          {
            type: 'table',
            content: [
              {
                type: 'tableRow',
                content: [
                  {
                    type: 'tableCell',
                    content: [
                      {
                        type: 'paragraph',
                        content: [{ type: 'text', text: 'A' }],
                      },
                    ],
                  },
                  {
                    type: 'tableCell',
                    content: [
                      {
                        type: 'paragraph',
                        content: [{ type: 'text', text: 'B' }],
                      },
                    ],
                  },
                ],
              },
            ],
          },
        ],
      },
    });

    const instance = editor();
    const positions: number[] = [];
    instance.state.doc.descendants((node, position) => {
      if (node.type.name === 'tableCell') {
        positions.push(position);
      }
    });
    expect(positions.length).toBe(2);

    instance.view.dispatch(
      instance.state.tr.setSelection(
        new CellSelection(
          instance.state.doc.resolve(positions[0]),
          instance.state.doc.resolve(positions[1]),
        ),
      ),
    );
    detectChanges(fixture);

    click('[data-action="table-menu"]');
    click('[data-action="merge-cells"]');

    const row = topNodes()[0]?.content?.[0];
    expect(row?.content?.length).toBe(1);
    expect(row?.content?.[0]?.attrs?.['colspan']).toBe(2);
    expect(row?.content?.[0]?.attrs?.['colwidth']).toBeUndefined();
  });

  it('accepts only valid URLs in the link dialog', () => {
    setDocText('A link');
    click('[data-action="link"]');

    const input = fixture.nativeElement.querySelector(
      '[data-testid="link-input"]',
    ) as HTMLInputElement;
    input.value = 'javascript:alert(1)';
    input.dispatchEvent(new Event('input'));
    detectChanges(fixture);
    click('[data-action="apply-link"]');

    expect(
      fixture.nativeElement.querySelector('.tb-link-error'),
    ).not.toBeNull();
    expect(marksOfFirstText()).toEqual([]);

    input.value = 'https://example.com/docs';
    input.dispatchEvent(new Event('input'));
    detectChanges(fixture);
    click('[data-action="apply-link"]');

    const marks = topNodes()[0]?.content?.[0]?.marks ?? [];
    expect(marks.map((mark) => mark.type)).toEqual(['link']);
    expect(marks[0]?.attrs?.['href']).toBe('https://example.com/docs');
  });

  it('inserts a page break at the top level', () => {
    setDocText('Before the break');
    editor().commands.setTextSelection(7);
    click('[data-action="page-break"]');

    const types = topNodes().map((node) => node.type);
    expect(types).toContain('pageBreak');
    expect(types[0]).toBe('paragraph');
  });

  it('inserts a page break on Ctrl+Enter', () => {
    setDocText('Keyboard');
    editor().view.dom.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Enter',
        ctrlKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);

    expect(topNodes().map((node) => node.type)).toContain('pageBreak');
  });

  it('inserts an image from a data URL', () => {
    component.insertImage('data:image/png;base64,iVBORw0KGgo=');
    detectChanges(fixture);

    const image = topNodes().find((node) => node.type === 'image');
    expect(image).toBeDefined();
    expect(image?.attrs?.['src']).toBe('data:image/png;base64,iVBORw0KGgo=');
  });

  it('rejects remote image sources', () => {
    component.insertImage('https://example.com/remote.png');
    detectChanges(fixture);

    expect(topNodes().some((node) => node.type === 'image')).toBe(false);
  });

  it('updates the word and character counters', () => {
    setDocText('Hello world');
    expect(component.words()).toBe(2);
    expect(component.characters()).toBe(11);
    expect(component.readingTime()).toBe(1);

    setDocText('Café 你好');
    expect(component.words()).toBe(3);
    expect(component.characters()).toBe(7);
  });

  it('applies settings to the paper CSS variables and the JSON', () => {
    const next: DocumentSettings = {
      ...defaultSettings(),
      title: 'Field notes',
      pageSize: 'letter',
      fontFamily: 'mono',
      fontSizePT: 14,
      lineHeight: 1.8,
    };

    component.updateSettings(next);
    detectChanges(fixture);

    const paper = fixture.nativeElement.querySelector(
      '[data-testid="paper"]',
    ) as HTMLElement;
    expect(paper.style.getPropertyValue('--doc-font-size')).toBe('14pt');
    expect(paper.style.getPropertyValue('--doc-font-family')).toContain(
      'IBM Plex Mono',
    );
    expect(paper.style.getPropertyValue('--doc-line-height')).toBe('1.8');
    expect(paper.style.getPropertyValue('--paper-width')).toBeTruthy();
    expect(component.currentJson().settings.fontSizePT).toBe(14);
    expect(component.currentJson().settings.pageSize).toBe('letter');
    expect(component.dirty()).toBe(true);
  });

  it('updates the paper when the page setup panel changes', () => {
    const paper = fixture.nativeElement.querySelector(
      '[data-testid="paper"]',
    ) as HTMLElement;
    const before = paper.style.getPropertyValue('--paper-width');

    const select = fixture.nativeElement.querySelector(
      '[data-testid="setting-page-size"]',
    ) as HTMLSelectElement;
    select.value = 'legal';
    select.dispatchEvent(new Event('change'));
    detectChanges(fixture);

    expect(component.settings().pageSize).toBe('legal');
    expect(paper.style.getPropertyValue('--paper-width')).not.toBe(before);
    expect(component.currentJson().settings.pageSize).toBe('legal');
    expect(component.dirty()).toBe(true);
  });

  it('updates numbering, table of contents and cover from the panel', () => {
    setCheckbox('setting-section-numbering', true);
    expect(component.settings().sectionNumbering).toBe(true);
    expect(component.currentJson().settings.sectionNumbering).toBe(true);

    setCheckbox('setting-toc-enabled', true);
    setInput('setting-toc-title', 'Index');
    setSelect('setting-toc-level', '2');
    expect(component.settings().tableOfContents).toEqual({
      enabled: true,
      title: 'Index',
      maxLevel: 2,
    });
    expect(component.currentJson().settings.tableOfContents.maxLevel).toBe(2);

    // A cover cannot be enabled until it has a title to show.
    const coverToggle = query<HTMLInputElement>('setting-cover-enabled');
    expect(coverToggle.disabled).toBe(true);

    setInput('setting-title', 'Annual report');
    expect(coverToggle.disabled).toBe(false);
    setCheckbox('setting-cover-enabled', true);
    expect(component.settings().cover.enabled).toBe(true);
    expect(component.settings().cover.title).toBe('Annual report');

    setInput('setting-cover-title', 'Cover page');
    setInput('setting-cover-subtitle', 'Subtitle');
    setInput('setting-cover-author', 'Ada');
    setInput('setting-cover-date', '2026-11-30');

    expect(component.currentJson().settings.cover).toEqual({
      enabled: true,
      title: 'Cover page',
      subtitle: 'Subtitle',
      author: 'Ada',
      date: '2026-11-30',
    });
  });

  it('applies a template preset only to its own scope', () => {
    component.updateSettings({
      ...defaultSettings(),
      title: 'Keep me',
      headerText: 'Header',
      footerText: 'Footer',
      orientation: 'landscape',
    });
    detectChanges(fixture);

    setSelect('setting-template', 'report');

    expect(component.settings().template).toBe('report');
    expect(component.settings().fontFamily).toBe('serif');
    expect(component.settings().sectionNumbering).toBe(true);
    expect(component.settings().tableOfContents.enabled).toBe(true);
    expect(component.settings().pageSize).toBe('a4');
    // Outside the preset scope.
    expect(component.settings().title).toBe('Keep me');
    expect(component.settings().headerText).toBe('Header');
    expect(component.settings().footerText).toBe('Footer');
    expect(component.settings().orientation).toBe('landscape');

    const json = component.currentJson();
    expect(json.settings.template).toBe('report');
    expect(json.settings.tableOfContents.enabled).toBe(true);
    expect(json.settings.fontFamily).toBe('serif');
  });

  it('renders header and footer previews with placeholders', () => {
    component.updateSettings({
      ...defaultSettings(),
      title: 'Report',
      headerText: '{title}',
      footerText: 'Page {page} of {pages}',
    });
    detectChanges(fixture);

    const header = fixture.nativeElement.querySelector(
      '[data-testid="paper-header"]',
    ) as HTMLElement;
    const footer = fixture.nativeElement.querySelector(
      '[data-testid="paper-footer"]',
    ) as HTMLElement;
    expect(header.textContent?.trim()).toBe('Report');
    expect(footer.textContent?.trim()).toBe('Page 1 of 1');
  });

  it('renders the cover band from the cover settings', () => {
    component.updateSettings({
      ...defaultSettings(),
      cover: {
        enabled: true,
        title: 'Aurora',
        subtitle: 'A field guide',
        author: 'Ada Lovelace',
        date: '2026-11-30',
      },
    });
    detectChanges(fixture);

    const cover = fixture.nativeElement.querySelector(
      '[data-testid="cover-preview"]',
    ) as HTMLElement;
    expect(cover).not.toBeNull();
    expect(cover.textContent).toContain('Aurora');
    expect(cover.textContent).toContain('A field guide');
    expect(cover.textContent).toContain('Ada Lovelace');
    expect(cover.textContent).toContain('2026-11-30');
    expect(cover.querySelector('[contenteditable]')).toBeNull();
    expect(cover.isContentEditable).toBe(false);

    component.updateSettings({
      ...component.settings(),
      cover: { ...component.settings().cover, enabled: false },
    });
    detectChanges(fixture);
    expect(
      fixture.nativeElement.querySelector('[data-testid="cover-preview"]'),
    ).toBeNull();
  });

  it('lists the headings in the table-of-contents preview', () => {
    component.loadDocument({
      version: 2,
      settings: {
        tableOfContents: { enabled: true, title: 'Index', maxLevel: 2 },
      },
      content: {
        type: 'doc',
        content: [
          {
            type: 'heading',
            attrs: { level: 1 },
            content: [{ type: 'text', text: 'Chapter one' }],
          },
          {
            type: 'heading',
            attrs: { level: 2 },
            content: [{ type: 'text', text: 'Section one' }],
          },
          {
            type: 'heading',
            attrs: { level: 3 },
            content: [{ type: 'text', text: 'Too deep' }],
          },
        ],
      },
    });
    detectChanges(fixture);

    const toc = fixture.nativeElement.querySelector(
      '[data-testid="toc-preview"]',
    ) as HTMLElement;
    expect(toc.textContent).toContain('Index');
    expect(toc.textContent).toContain('Chapter one');
    expect(toc.textContent).toContain('Section one');
    // maxLevel 2 hides the third level.
    expect(toc.textContent).not.toContain('Too deep');
    expect(toc.textContent).toContain(
      'Preview · page numbers are added on export',
    );

    const items = toc.querySelectorAll<HTMLElement>('.toc-item');
    expect(items.length).toBe(2);
    expect(items[0].style.paddingLeft).toBe('0px');
    expect(items[1].style.paddingLeft).toBe('18px');

    // The preview is not part of the editor: nothing inside is editable.
    expect(toc.querySelectorAll('[contenteditable]').length).toBe(0);
    expect(toc.isContentEditable).toBe(false);

    editor().commands.setContent({
      type: 'doc',
      content: [
        {
          type: 'heading',
          attrs: { level: 1 },
          content: [{ type: 'text', text: 'Live heading' }],
        },
      ],
    });
    detectChanges(fixture);
    expect(toc.textContent).toContain('Live heading');
  });

  it('applies a footnote mark to the current selection', () => {
    setDocText('Important claim');

    click('[data-action="footnote"]');
    typeFootnoteText('Source: the archive');
    click('[data-action="apply-footnote"]');

    expect(marksOfFirstText()).toEqual(['footnote']);
    const mark = topNodes()[0]?.content?.[0]?.marks?.[0];
    expect(mark?.attrs?.['text']).toBe('Source: the archive');
    const html = editor().getHTML();
    expect(html).toContain('class="doc-footnote"');
    expect(html).toContain('data-footnote="Source: the archive"');
  });

  it('inserts a numbered reference when there is no selection', () => {
    setDocText('Body text');
    editor().commands.setTextSelection(editor().state.doc.content.size - 1);
    detectChanges(fixture);

    click('[data-action="footnote"]');
    typeFootnoteText('First note');
    click('[data-action="apply-footnote"]');

    const content = topNodes()[0]?.content ?? [];
    expect(content.length).toBe(2);
    expect(content[1]?.text).toBe('1');
    expect(content[1]?.marks).toEqual([
      { type: 'footnote', attrs: { text: 'First note' } },
    ]);

    editor().commands.setTextSelection(editor().state.doc.content.size - 1);
    detectChanges(fixture);
    click('[data-action="footnote"]');
    typeFootnoteText('Second note');
    click('[data-action="apply-footnote"]');
    const updated = topNodes()[0]?.content ?? [];
    expect(updated[2]?.text).toBe('2');
  });

  it('rejects an empty footnote and keeps the dialog open', () => {
    setDocText('Body');
    click('[data-action="footnote"]');
    click('[data-action="apply-footnote"]');

    expect(
      fixture.nativeElement.querySelector('[data-testid="footnote-dialog"]'),
    ).not.toBeNull();
    expect(
      fixture.nativeElement.querySelector('.tb-link-error')?.textContent,
    ).toContain('Write the note text first.');
    expect(marksOfFirstText()).toEqual([]);
  });

  it('edits the footnote at the cursor', () => {
    setDocText('Reference');
    click('[data-action="footnote"]');
    typeFootnoteText('First note');
    click('[data-action="apply-footnote"]');

    editor().commands.setTextSelection(2);
    detectChanges(fixture);
    click('[data-action="footnote"]');

    const input = fixture.nativeElement.querySelector(
      '[data-testid="footnote-input"]',
    ) as HTMLInputElement;
    expect(input.value).toBe('First note');

    input.value = 'Updated note';
    input.dispatchEvent(new Event('input'));
    detectChanges(fixture);
    click('[data-action="apply-footnote"]');

    const mark = topNodes()[0]?.content?.[0]?.marks?.[0];
    expect(mark?.type).toBe('footnote');
    expect(mark?.attrs?.['text']).toBe('Updated note');
  });

  it('parses and renders footnote HTML round trips', () => {
    editor().commands.setContent(
      '<p><sup class="doc-footnote" data-footnote="Parsed note">1</sup></p>',
    );
    detectChanges(fixture);

    const mark = topNodes()[0]?.content?.[0]?.marks?.[0];
    expect(mark).toEqual({ type: 'footnote', attrs: { text: 'Parsed note' } });

    const html = editor().getHTML();
    expect(html).toContain('doc-footnote');
    expect(html).toContain('data-footnote="Parsed note"');
  });

  it('applies a paragraph style and disables it on headings', () => {
    setDocText('Lead paragraph');

    const select = fixture.nativeElement.querySelector(
      '[data-testid="paragraph-style"]',
    ) as HTMLSelectElement;
    expect(select.disabled).toBe(false);

    select.value = 'lead';
    select.dispatchEvent(new Event('change'));
    detectChanges(fixture);

    expect(topNodes()[0]?.attrs?.['style']).toBe('lead');
    expect(component.currentJson().content.content?.[0]?.attrs?.['style']).toBe(
      'lead',
    );
    expect(editor().getHTML()).toContain('doc-p-lead');
    expect(
      fixture.nativeElement.querySelector('.doc-prose .doc-p-lead'),
    ).not.toBeNull();

    selectBlockType('2');
    editor().commands.setTextSelection(2);
    detectChanges(fixture);
    const headingSelect = fixture.nativeElement.querySelector(
      '[data-testid="paragraph-style"]',
    ) as HTMLSelectElement;
    expect(headingSelect.disabled).toBe(true);
  });

  it('clamps the zoom at 50 and 150 percent', () => {
    component.setZoom(10);
    expect(component.zoom()).toBe(50);

    component.setZoom(999);
    expect(component.zoom()).toBe(150);

    component.setZoom(100);
    detectChanges(fixture);
    click('[data-action="zoom-in"]');
    expect(component.zoom()).toBe(110);
    expect(
      (
        fixture.nativeElement.querySelector(
          '[data-testid="zoom-label"]',
        ) as HTMLElement
      ).textContent,
    ).toContain('110%');

    component.setZoom(150);
    detectChanges(fixture);
    const zoomIn = fixture.nativeElement.querySelector(
      '[data-action="zoom-in"]',
    ) as HTMLButtonElement;
    expect(zoomIn.disabled).toBe(true);
  });

  it('marks the document dirty on edits and emits dirtyChange', () => {
    const changes: boolean[] = [];
    component.dirtyChange.subscribe((dirty) => changes.push(dirty));

    editor().commands.insertContent('Typed');
    detectChanges(fixture);

    expect(component.dirty()).toBe(true);
    expect(changes).toEqual([true]);
  });

  it('autosaves after the debounce and restores on the next mount', async () => {
    editor().commands.setContent(paragraph('Autosaved body'));
    await vi.advanceTimersByTimeAsync(700);
    expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();

    await vi.advanceTimersByTimeAsync(100);
    const raw = localStorage.getItem(DOCUMENT_DRAFT_KEY);
    expect(raw).toBeTruthy();
    const payload = JSON.parse(raw as string) as {
      version: number;
      savedAt: number;
      content: JSONContent;
    };
    expect(payload.version).toBe(DOCUMENT_VERSION);
    expect(payload.savedAt).toBeGreaterThan(0);

    fixture.destroy();
    fixture = TestBed.createComponent(DocumentEditor);
    detectChanges(fixture);
    component = fixture.componentInstance;
    detectChanges(fixture);

    expect(component.draftRestored()).toBe(true);
    expect(
      component.currentJson().content.content?.[0]?.content?.[0]?.text,
    ).toBe('Autosaved body');

    await vi.advanceTimersByTimeAsync(0);
  });

  it('dismisses the restored draft banner without losing content', async () => {
    editor().commands.setContent(paragraph('Keep me'));
    await vi.advanceTimersByTimeAsync(800);

    fixture.destroy();
    fixture = TestBed.createComponent(DocumentEditor);
    detectChanges(fixture);
    component = fixture.componentInstance;
    detectChanges(fixture);

    expect(component.draftRestored()).toBe(true);
    click('[data-action="dismiss-draft"]');
    expect(component.draftRestored()).toBe(false);
    expect(
      component.currentJson().content.content?.[0]?.content?.[0]?.text,
    ).toBe('Keep me');

    await vi.advanceTimersByTimeAsync(0);
  });

  it('starts a new document and clears the stored draft', async () => {
    editor().commands.setContent(paragraph('Throwaway'));
    await vi.advanceTimersByTimeAsync(800);
    expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeTruthy();

    component.newDocument();
    detectChanges(fixture);

    expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();
    expect(component.dirty()).toBe(false);
    expect(component.draftRestored()).toBe(false);
    expect(topNodes()[0]?.type).toBe('paragraph');
    expect(topNodes()[0]?.content).toBeUndefined();
    expect(component.settings().title).toBe('');
  });

  it('loads a document and reports it as saved', () => {
    component.loadDocument({
      version: DOCUMENT_VERSION,
      settings: { title: 'Loaded', pageSize: 'legal' },
      content: {
        type: 'doc',
        content: [
          {
            type: 'heading',
            attrs: { level: 1 },
            content: [{ type: 'text', text: 'Title' }],
          },
        ],
      },
    });
    detectChanges(fixture);

    expect(component.settings().title).toBe('Loaded');
    expect(topNodes()[0]?.type).toBe('heading');
    expect(component.dirty()).toBe(false);
    expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();
  });

  it('never produces nodes or marks outside the backend allowlist', () => {
    setDocText('Everything');
    click('[data-action="bold"]');
    click('[data-action="italic"]');
    click('[data-action="text-color"]');
    click('[data-color="#b45309"]');
    editor().commands.setTextSelection(editor().state.doc.content.size - 1);
    click('[data-action="table-menu"]');
    click('[data-action="insert-table"]');
    component.insertImage('data:image/png;base64,iVBORw0KGgo=');
    component.insertImage('data:image/gif;base64,R0lGODlhAQABAA==');

    const types: string[] = [];
    const marks: string[] = [];
    const walk = (node: JSONContent): void => {
      if (node.type) {
        types.push(node.type);
        expect(DOCUMENT_NODE_TYPES.has(node.type), `node ${node.type}`).toBe(
          true,
        );
      }
      for (const mark of node.marks ?? []) {
        marks.push(mark.type ?? '');
        expect(
          DOCUMENT_MARK_TYPES.has(mark.type ?? ''),
          `mark ${mark.type}`,
        ).toBe(true);
      }
      for (const child of node.content ?? []) {
        walk(child);
      }
    };
    walk(component.currentJson().content);

    expect(types).toContain('table');
    expect(types).toContain('image');
    expect(marks).toContain('bold');
    expect(marks).toContain('textStyle');
  });

  describe('file flows', () => {
    function noticeText(): string {
      return (
        fixture.nativeElement.querySelector('[data-testid="notice-text"]')
          ?.textContent ?? ''
      ).trim();
    }

    function fileName(): string {
      return (
        fixture.nativeElement.querySelector('[data-testid="file-name"]')
          ?.textContent ?? ''
      ).trim();
    }

    function docText(): string {
      return (
        component.currentJson().content.content?.[0]?.content?.[0]?.text ?? ''
      );
    }

    function makeDirty(text = 'Edited body'): void {
      editor().commands.setContent(paragraph(text));
      detectChanges(fixture);
      expect(component.dirty()).toBe(true);
    }

    it('loads an opened document and shows its file name', async () => {
      wails.openDocument.mockResolvedValue(
        openResponse({
          path: '/home/ivan/notes.ffdoc',
          content: JSON.stringify({
            version: DOCUMENT_VERSION,
            settings: { title: 'Opened notes' },
            content: paragraph('Opened body'),
          }),
        }),
      );

      await component.requestOpen();
      detectChanges(fixture);

      expect(docText()).toBe('Opened body');
      expect(component.settings().title).toBe('Opened notes');
      expect(component.filePath()).toBe('/home/ivan/notes.ffdoc');
      expect(fileName()).toBe('notes.ffdoc');
      expect(component.dirty()).toBe(false);
      expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();
      expect(noticeText()).toBe('Opened notes.ffdoc.');
    });

    it('does nothing when the open dialog is canceled', async () => {
      makeDirty('Keep this');

      await component.requestOpen();
      detectChanges(fixture);

      expect(docText()).toBe('Keep this');
      expect(component.filePath()).toBe('');
      expect(component.notice()).toBeNull();
      expect(fileName()).toBe('Untitled');
    });

    it('shows the error message when opening fails', async () => {
      wails.openDocument.mockResolvedValue(
        openResponse({ success: false, message: 'Not a document' }),
      );

      await component.requestOpen();
      detectChanges(fixture);

      expect(component.notice()?.tone).toBe('error');
      expect(noticeText()).toBe('Not a document');
      expect(component.dirty()).toBe(false);
    });

    it('saves the current JSON to the current path and clears the draft', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      makeDirty('Saved body');
      localStorage.setItem(DOCUMENT_DRAFT_KEY, '{"version":1}');
      wails.saveDocument.mockResolvedValue(
        saveResponse({ path: '/home/ivan/notes.ffdoc' }),
      );

      const saved = await component.requestSave();
      detectChanges(fixture);

      expect(saved).toBe(true);
      const request = vi.mocked(wails.saveDocument).mock.lastCall![0];
      expect(request.path).toBe('/home/ivan/notes.ffdoc');
      expect(JSON.parse(request.content)).toEqual(component.currentJson());
      expect(component.dirty()).toBe(false);
      expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();
      expect(noticeText()).toBe('Saved to notes.ffdoc.');
      expect(fileName()).toBe('notes.ffdoc');
    });

    it('save as always sends an empty path and adopts the new file', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      makeDirty();
      wails.saveDocument.mockResolvedValue(
        saveResponse({ path: '/home/ivan/copy.ffdoc' }),
      );

      await component.requestSaveAs();
      detectChanges(fixture);

      expect(vi.mocked(wails.saveDocument).mock.lastCall![0].path).toBe('');
      expect(component.filePath()).toBe('/home/ivan/copy.ffdoc');
      expect(component.dirty()).toBe(false);
    });

    it('keeps the document dirty when the save dialog is canceled', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      makeDirty();
      wails.saveDocument.mockResolvedValue(saveResponse({ canceled: true }));

      const saved = await component.requestSave();
      detectChanges(fixture);

      expect(saved).toBe(false);
      expect(component.dirty()).toBe(true);
      expect(component.notice()).toBeNull();
      expect(localStorage.getItem(DOCUMENT_DRAFT_KEY)).toBeNull();
    });

    it('wires each export menu item to its format', () => {
      const exportSpy = vi
        .spyOn(component, 'exportAs')
        .mockResolvedValue(undefined);
      const formats: Array<[string, DocumentExportFormat]> = [
        ['export-md', 'md'],
        ['export-docx', 'docx'],
        ['export-pdf', 'pdf'],
      ];

      click('[data-action="export-menu"]');
      for (const [action, format] of formats) {
        click(`[data-action="${action}"]`);
        expect(exportSpy).toHaveBeenCalledWith(format);
      }
    });

    it('shows the export path and reveals it in the folder', async () => {
      wails.exportDocument.mockResolvedValue(
        exportResponse({
          path: '/home/ivan/out/notes.md',
          assetsDir: '/home/ivan/out/notes.assets',
        }),
      );

      await component.exportAs('md');
      detectChanges(fixture);

      expect(vi.mocked(wails.exportDocument).mock.lastCall![0].format).toBe(
        'md',
      );
      expect(
        fixture.nativeElement.querySelector('[data-testid="export-path"]')
          ?.textContent,
      ).toContain('/home/ivan/out/notes.md');
      expect(
        fixture.nativeElement.querySelector('[data-testid="export-assets"]')
          ?.textContent,
      ).toContain('/home/ivan/out/notes.assets');

      click('[data-action="reveal-export"]');
      expect(wails.revealInFolder).toHaveBeenCalledWith(
        '/home/ivan/out/notes.md',
      );
    });

    it('shows the error message when an export fails', async () => {
      wails.exportDocument.mockResolvedValue(
        exportResponse({ success: false, message: 'Disk full' }),
      );

      await component.exportAs('pdf');
      detectChanges(fixture);

      expect(component.notice()?.tone).toBe('error');
      expect(noticeText()).toBe('Disk full');
      expect(component.lastExport()).toBeNull();
    });

    it('inserts the picked image with its width', async () => {
      wails.pickDocumentImage.mockResolvedValue(
        imageResponse({
          dataUrl: 'data:image/png;base64,iVBORw0KGgo=',
          width: 320,
          height: 200,
        }),
      );

      await component.pickImage();
      detectChanges(fixture);

      const image = topNodes().find((node) => node.type === 'image');
      expect(image?.attrs?.['src']).toBe('data:image/png;base64,iVBORw0KGgo=');
      expect(image?.attrs?.['width']).toBe(320);
    });

    it('leaves the document untouched when the image picker is canceled', async () => {
      makeDirty('No image');
      const before = JSON.stringify(component.currentJson().content);

      await component.pickImage();
      detectChanges(fixture);

      expect(JSON.stringify(component.currentJson().content)).toBe(before);
      expect(topNodes().some((node) => node.type === 'image')).toBe(false);
      expect(component.notice()).toBeNull();
    });

    it('opens the unsaved dialog on New and saves before starting over', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      makeDirty('Unsaved body');
      wails.saveDocument.mockResolvedValue(
        saveResponse({ path: '/home/ivan/notes.ffdoc' }),
      );

      component.requestNew();
      detectChanges(fixture);
      expect(component.unsavedOpen()).toBe(true);
      expect(
        fixture.nativeElement.querySelector('[data-testid="unsaved-dialog"]'),
      ).not.toBeNull();

      await component.confirmSaveAndContinue();
      detectChanges(fixture);

      expect(wails.saveDocument).toHaveBeenCalled();
      expect(component.unsavedOpen()).toBe(false);
      expect(component.dirty()).toBe(false);
      expect(component.filePath()).toBe('');
      expect(docText()).toBe('');
      expect(topNodes()[0]?.content).toBeUndefined();
    });

    it('discards the edits without saving when Discard is chosen', () => {
      makeDirty('Discard me');

      component.requestNew();
      detectChanges(fixture);
      expect(component.unsavedOpen()).toBe(true);

      component.discardAndContinue();
      detectChanges(fixture);

      expect(wails.saveDocument).not.toHaveBeenCalled();
      expect(component.unsavedOpen()).toBe(false);
      expect(component.dirty()).toBe(false);
      expect(docText()).toBe('');
    });

    it('keeps the document and the dirty state when Cancel is chosen', async () => {
      makeDirty('Stay here');

      await component.requestOpen();
      detectChanges(fixture);
      expect(component.unsavedOpen()).toBe(true);

      click('[data-action="unsaved-cancel"]');
      detectChanges(fixture);

      expect(component.unsavedOpen()).toBe(false);
      expect(component.dirty()).toBe(true);
      expect(docText()).toBe('Stay here');
      expect(wails.openDocument).not.toHaveBeenCalled();
    });

    it('resolves the route guard after saving from the dialog', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      makeDirty('Leaving');
      wails.saveDocument.mockResolvedValue(
        saveResponse({ path: '/home/ivan/notes.ffdoc' }),
      );

      const leaving = component.canLeave();
      detectChanges(fixture);
      expect(component.unsavedOpen()).toBe(true);

      await component.confirmSaveAndContinue();

      expect(await leaving).toBe(true);
      expect(wails.saveDocument).toHaveBeenCalled();
    });

    it('resolves the route guard as false when the dialog is canceled', async () => {
      makeDirty('Not leaving');

      const leaving = component.canLeave();
      detectChanges(fixture);
      expect(component.unsavedOpen()).toBe(true);

      document.dispatchEvent(
        new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }),
      );
      detectChanges(fixture);

      expect(component.unsavedOpen()).toBe(false);
      expect(await leaving).toBe(false);
      expect(component.dirty()).toBe(true);
    });

    it('routes Ctrl+S, Ctrl+Shift+S and Ctrl+O to their flows', async () => {
      component.filePath.set('/home/ivan/notes.ffdoc');
      wails.saveDocument.mockResolvedValue(
        saveResponse({ path: '/home/ivan/notes.ffdoc' }),
      );
      wails.openDocument.mockResolvedValue(openResponse({ canceled: true }));

      document.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 's',
          ctrlKey: true,
          bubbles: true,
        }),
      );
      await Promise.resolve();
      expect(vi.mocked(wails.saveDocument).mock.lastCall![0].path).toBe(
        '/home/ivan/notes.ffdoc',
      );

      document.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 's',
          ctrlKey: true,
          shiftKey: true,
          bubbles: true,
        }),
      );
      await Promise.resolve();
      expect(vi.mocked(wails.saveDocument).mock.lastCall![0].path).toBe('');

      document.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'o',
          ctrlKey: true,
          bubbles: true,
        }),
      );
      await Promise.resolve();
      expect(wails.openDocument).toHaveBeenCalled();

      wails.saveDocument.mockClear();
      wails.openDocument.mockClear();
      document.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'n',
          ctrlKey: true,
          bubbles: true,
        }),
      );
      await Promise.resolve();
      expect(wails.saveDocument).not.toHaveBeenCalled();
      expect(wails.openDocument).not.toHaveBeenCalled();
    });

    it('loads a Markdown import, clears the path and keeps it dirty', async () => {
      component.filePath.set('/home/ivan/old.ffdoc');
      wails.importMarkdownDocument.mockResolvedValue(
        openResponse({
          path: '/home/ivan/notes.md',
          content: JSON.stringify({
            version: DOCUMENT_VERSION,
            settings: { title: 'Imported title' },
            content: paragraph('Imported body'),
          }),
        }),
      );

      await component.importMarkdown();
      detectChanges(fixture);

      expect(wails.importDOCXDocument).not.toHaveBeenCalled();
      expect(docText()).toBe('Imported body');
      expect(component.settings().title).toBe('Imported title');
      expect(component.filePath()).toBe('');
      expect(component.dirty()).toBe(true);
      expect(noticeText()).toBe('Imported notes.md.');
      expect(
        fixture.nativeElement.querySelector('[data-testid="warnings-dialog"]'),
      ).toBeNull();
    });

    it('opens the warnings dialog with every import warning', async () => {
      wails.importDOCXDocument.mockResolvedValue(
        openResponse({
          path: '/home/ivan/report.docx',
          content: JSON.stringify({
            version: DOCUMENT_VERSION,
            settings: {},
            content: paragraph('Word body'),
          }),
          warnings: [
            'Table 1 lost its borders.',
            'Image 2 uses an unsupported format.',
          ],
        }),
      );

      await component.importDocx();
      detectChanges(fixture);

      expect(docText()).toBe('Word body');
      expect(component.warningsOpen()).toBe(true);
      const dialog = query<HTMLElement>('warnings-dialog');
      expect(dialog.getAttribute('role')).toBe('dialog');
      expect(dialog.getAttribute('aria-modal')).toBe('true');
      const items = Array.from(
        dialog.querySelectorAll('[data-testid="warnings-list"] li'),
      ).map((item) => item.textContent?.trim());
      expect(items).toEqual([
        'Table 1 lost its borders.',
        'Image 2 uses an unsupported format.',
      ]);

      click('[data-action="close-warnings"]');
      expect(component.warningsOpen()).toBe(false);
      expect(component.importWarnings()).toEqual([]);
    });

    it('leaves the document alone when the import is canceled', async () => {
      makeDirty('Keep this');
      wails.importMarkdownDocument.mockResolvedValue(
        openResponse({ canceled: true }),
      );

      await component.importMarkdown();
      detectChanges(fixture);

      expect(docText()).toBe('Keep this');
      expect(component.filePath()).toBe('');
      expect(component.dirty()).toBe(true);
      expect(component.notice()).toBeNull();
    });

    it('shows the import error message when the conversion fails', async () => {
      wails.importDOCXDocument.mockResolvedValue(
        openResponse({ success: false, message: 'Not a Word file' }),
      );

      await component.importDocx();
      detectChanges(fixture);

      expect(component.notice()?.tone).toBe('error');
      expect(noticeText()).toBe('Not a Word file');
      expect(component.warningsOpen()).toBe(false);
    });
  });
});
