import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  type MockedObject,
  vi,
} from 'vitest';
import { provideZonelessChangeDetection } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { DuplicatesTreemap } from './treemap';
import { PREFERENCES_STORAGE_KEY } from '../../services/preferences.service';
import {
  DuplicateScanDiskUsage,
  DuplicateScanDiskUsageNode,
  Wails,
} from '../../services/wails';
import { detectChanges, whenStable } from '../../../testing/fixture';

function sampleNode(
  overrides: Partial<DuplicateScanDiskUsageNode> = {},
): DuplicateScanDiskUsageNode {
  return {
    path: '/tmp/lib',
    name: 'lib',
    kind: 'directory',
    sizeBytes: 2048,
    fileCount: 6,
    childCount: 0,
    truncated: false,
    otherBytes: 0,
    otherFileCount: 0,
    otherChildren: 0,
    ...overrides,
  };
}

function sampleUsage(
  rootOverrides: Partial<DuplicateScanDiskUsageNode> = {},
  usageOverrides: Partial<DuplicateScanDiskUsage> = {},
): DuplicateScanDiskUsage {
  const children: DuplicateScanDiskUsageNode[] = [
    sampleNode({
      path: '/tmp/lib/photos',
      name: 'photos',
      sizeBytes: 1024,
      fileCount: 3,
      childCount: 2,
    }),
    sampleNode({
      path: '/tmp/lib/notes.txt',
      name: 'notes.txt',
      kind: 'file',
      sizeBytes: 640,
      fileCount: 1,
    }),
    sampleNode({
      path: '/tmp/lib/photo.jpg',
      name: 'photo.jpg',
      kind: 'file',
      sizeBytes: 384,
      fileCount: 1,
    }),
  ];
  const root = sampleNode({
    childCount: children.length,
    children,
    ...rootOverrides,
  });
  return {
    root,
    totalBytes: root.sizeBytes,
    totalFiles: root.fileCount,
    totalFolders: 2,
    partial: false,
    maxNodes: 200_000,
    maxChildren: 100,
    ...usageOverrides,
  };
}

function childrenResponse(
  path: string,
  children: DuplicateScanDiskUsageNode[],
  overrides: Partial<{
    childCount: number;
    truncated: boolean;
    otherBytes: number;
    otherFileCount: number;
    otherChildren: number;
  }> = {},
) {
  return {
    success: true,
    message: 'children listed',
    path,
    children,
    childCount: children.length,
    truncated: false,
    otherBytes: 0,
    otherFileCount: 0,
    otherChildren: 0,
    ...overrides,
  };
}

describe('DuplicatesTreemap', () => {
  let fixture: ComponentFixture<DuplicatesTreemap>;
  let component: DuplicatesTreemap;
  let wailsSpy: MockedObject<Wails>;

  function query<T extends Element>(selector: string): T | null {
    return fixture.nativeElement.querySelector(selector) as T | null;
  }

  function queryAll<T extends Element>(selector: string): T[] {
    return Array.from(
      fixture.nativeElement.querySelectorAll(selector),
    ) as T[];
  }

  function text(selector: string): string {
    return (query(selector)?.textContent ?? '').replace(/\s+/g, ' ').trim();
  }

  async function open(usage: DuplicateScanDiskUsage | null = sampleUsage()): Promise<void> {
    fixture = TestBed.createComponent(DuplicatesTreemap);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('scanId', 'scan_1');
    fixture.componentRef.setInput('diskUsage', usage);
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);
  }

  async function setUsage(usage: DuplicateScanDiskUsage | null): Promise<void> {
    fixture.componentRef.setInput('diskUsage', usage);
    detectChanges(fixture);
    await whenStable(fixture);
    detectChanges(fixture);
  }

  beforeEach(async () => {
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);

    wailsSpy = {
      getDiskUsageChildren: vi.fn().mockName('Wails.getDiskUsageChildren'),
    } as unknown as MockedObject<Wails>;
    wailsSpy.getDiskUsageChildren.mockResolvedValue({
      success: false,
      message: 'not mocked',
      code: 'unavailable',
      children: [],
    });

    await TestBed.configureTestingModule({
      imports: [DuplicatesTreemap],
      providers: [
        provideZonelessChangeDetection(),
        { provide: Wails, useValue: wailsSpy },
      ],
    }).compileComponents();
  });

  afterEach(() => {
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
  });

  it('renders treemap rectangles, tooltips, the child list and the read-only note', async () => {
    await open();

    const rects = queryAll<SVGRectElement>('rect.treemap-rect');
    expect(rects).toHaveLength(3);
    const tooltips = rects.map((rect) => rect.querySelector('title')?.textContent?.trim());
    expect(tooltips).toContain('photos: 1 KB (50% of folder)');
    expect(tooltips).toContain('notes.txt: 640 B (31% of folder)');
    expect(tooltips).toContain('photo.jpg: 384 B (19% of folder)');

    const photoRect = rects.find(
      (rect) => rect.getAttribute('aria-label')?.startsWith('photos:') ?? false,
    );
    expect(photoRect?.getAttribute('role')).toBe('button');
    expect(photoRect?.getAttribute('class')).toContain('treemap-family-dir');
    expect(photoRect?.getAttribute('class')).toContain('treemap-depth-0');
    const imageRect = rects.find(
      (rect) => rect.getAttribute('aria-label')?.startsWith('photo.jpg:') ?? false,
    );
    expect(imageRect?.getAttribute('class')).toContain('treemap-family-image');
    expect(imageRect?.getAttribute('role')).toBe('img');

    expect(text('.treemap-current-size')).toBe('2 KB');
    expect(text('.treemap-meta')).toContain('6 files');
    expect(text('.treemap-scan-total')).toContain('Scan total: 2 KB');
    expect(queryAll('.treemap-list-row')).toHaveLength(3);
    expect(queryAll('.treemap-list-link')).toHaveLength(1);
    expect(text('.treemap-list')).toContain('photos');
    expect(text('.treemap-list')).toContain('1 KB');
    expect(text('.treemap-note')).toContain('Read-only');
    expect(text('.treemap-note')).toContain('apparent file sizes');
    expect(text('.treemap-note')).toContain('hardlinks');
    expect(query('.treemap-up')).not.toBeNull();
    expect(query<HTMLButtonElement>('.treemap-up')?.disabled).toBe(true);
    expect(query<HTMLButtonElement>('.treemap-root')?.disabled).toBe(true);
  });

  it('drills into a folder through the backend, then navigates with breadcrumbs, up and root', async () => {
    wailsSpy.getDiskUsageChildren.mockResolvedValue(
      childrenResponse('/tmp/lib/photos', [
        sampleNode({
          path: '/tmp/lib/photos/a.png',
          name: 'a.png',
          kind: 'file',
          sizeBytes: 768,
          fileCount: 1,
        }),
        sampleNode({
          path: '/tmp/lib/photos/b.png',
          name: 'b.png',
          kind: 'file',
          sizeBytes: 256,
          fileCount: 1,
        }),
      ]),
    );
    await open();

    const photosRect = queryAll<SVGRectElement>('rect.treemap-rect').find(
      (rect) => rect.getAttribute('aria-label')?.startsWith('photos:') ?? false,
    );
    photosRect?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.getDiskUsageChildren).toHaveBeenCalledWith('scan_1', '/tmp/lib/photos');
    expect(text('.treemap-path')).toBe('/tmp/lib/photos');
    expect(queryAll('rect.treemap-rect')).toHaveLength(2);
    expect(text('.treemap-list')).toContain('a.png');
    expect(queryAll('.treemap-crumb')).toHaveLength(2);
    expect(query('.treemap-crumb.is-current')?.textContent?.trim()).toBe('photos');
    expect(query<HTMLButtonElement>('.treemap-up')?.disabled).toBe(false);
    expect(query<HTMLButtonElement>('.treemap-root')?.disabled).toBe(false);

    query<HTMLButtonElement>('.treemap-up')?.click();
    detectChanges(fixture);
    expect(text('.treemap-path')).toBe('/tmp/lib');
    expect(queryAll('rect.treemap-rect')).toHaveLength(3);
    expect(wailsSpy.getDiskUsageChildren).toHaveBeenCalledTimes(1);

    // Drill through the accessible list button instead of the rectangle.
    query<HTMLButtonElement>('.treemap-list-link')?.click();
    await whenStable(fixture);
    detectChanges(fixture);
    expect(text('.treemap-path')).toBe('/tmp/lib/photos');
    expect(wailsSpy.getDiskUsageChildren).toHaveBeenCalledTimes(2);

    query<HTMLButtonElement>('.treemap-root')?.click();
    detectChanges(fixture);
    expect(text('.treemap-path')).toBe('/tmp/lib');

    // Breadcrumb jump from a deeper view.
    query<HTMLButtonElement>('.treemap-list-link')?.click();
    await whenStable(fixture);
    detectChanges(fixture);
    const crumbs = queryAll<HTMLButtonElement>('button.treemap-crumb');
    expect(crumbs).toHaveLength(1);
    crumbs[0].click();
    detectChanges(fixture);
    expect(text('.treemap-path')).toBe('/tmp/lib');
  });

  it('supports keyboard activation on directory rectangles', async () => {
    wailsSpy.getDiskUsageChildren.mockResolvedValue(
      childrenResponse('/tmp/lib/photos', []),
    );
    await open();

    const photosRect = queryAll<SVGRectElement>('rect.treemap-rect').find(
      (rect) => rect.getAttribute('aria-label')?.startsWith('photos:') ?? false,
    );
    expect(photosRect?.getAttribute('tabindex')).toBe('0');
    photosRect?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    await whenStable(fixture);
    detectChanges(fixture);

    expect(wailsSpy.getDiskUsageChildren).toHaveBeenCalledWith('scan_1', '/tmp/lib/photos');
    expect(text('.treemap-path')).toBe('/tmp/lib/photos');
  });

  it('shows the aggregated other bucket, the truncation warning and the list summary', async () => {
    const usage = sampleUsage(
      {
        sizeBytes: 2048,
        childCount: 10,
        truncated: true,
        otherChildren: 7,
        otherBytes: 256,
        otherFileCount: 4,
      },
    );
    usage.root.children = [
      sampleNode({
        path: '/tmp/lib/photos',
        name: 'photos',
        sizeBytes: 1024,
        fileCount: 3,
        childCount: 2,
      }),
      sampleNode({
        path: '/tmp/lib/notes.txt',
        name: 'notes.txt',
        kind: 'file',
        sizeBytes: 640,
        fileCount: 1,
      }),
      sampleNode({
        path: '/tmp/lib/photo.jpg',
        name: 'photo.jpg',
        kind: 'file',
        sizeBytes: 128,
        fileCount: 1,
      }),
    ];
    await open(usage);

    const rects = queryAll<SVGRectElement>('rect.treemap-rect');
    expect(rects).toHaveLength(4);
    const otherRect = rects.find((rect) =>
      (rect.getAttribute('class') ?? '').includes('treemap-other'),
    );
    expect(otherRect).toBeDefined();
    expect(otherRect?.querySelector('title')?.textContent).toContain(
      'Other: 7 more items',
    );
    expect(text('.treemap-banner-info')).toContain('Showing the 3 largest children');
    expect(text('.treemap-banner-info')).toContain('7 more are aggregated');
    expect(text('.treemap-banner-info')).toContain('256 B');
    expect(text('.treemap-list-other')).toContain('Other (7)');
    expect(text('.treemap-list-other')).toContain('256 B');
  });

  it('shows a partial-scan warning when the backend capped the walk', async () => {
    await open(sampleUsage({}, { partial: true }));

    expect(text('.treemap-banner-warning')).toContain('hit a cap and is partial');
  });

  it('shows empty and zero-size folder states', async () => {
    const emptyRoot = sampleNode({
      sizeBytes: 0,
      fileCount: 0,
      childCount: 0,
      children: [],
    });
    await open({
      root: emptyRoot,
      totalBytes: 0,
      totalFiles: 0,
      totalFolders: 1,
      partial: false,
      maxNodes: 200_000,
      maxChildren: 100,
    });

    expect(queryAll('rect.treemap-rect')).toHaveLength(0);
    expect(text('.treemap-empty')).toContain('This folder has no measured files.');
    expect(text('.treemap-sidebar')).toContain('This folder has no measured files.');

    const zeroRoot = sampleNode({
      sizeBytes: 0,
      fileCount: 1,
      childCount: 1,
      children: [
        sampleNode({
          path: '/tmp/lib/empty.txt',
          name: 'empty.txt',
          kind: 'file',
          sizeBytes: 0,
          fileCount: 1,
        }),
      ],
    });
    await setUsage({
      root: zeroRoot,
      totalBytes: 0,
      totalFiles: 1,
      totalFolders: 1,
      partial: false,
      maxNodes: 200_000,
      maxChildren: 100,
    });

    expect(queryAll('rect.treemap-rect')).toHaveLength(0);
    expect(text('.treemap-empty')).toContain('only contains 0-byte files');
    expect(text('.treemap-list')).toContain('empty.txt');
  });

  it('reports a typed lazy-loading error and keeps the current folder visible', async () => {
    wailsSpy.getDiskUsageChildren.mockResolvedValue({
      success: false,
      message: 'scan not found',
      code: 'scan_not_found',
      children: [],
    });
    await open();

    const photosRect = queryAll<SVGRectElement>('rect.treemap-rect').find(
      (rect) => rect.getAttribute('aria-label')?.startsWith('photos:') ?? false,
    );
    photosRect?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await whenStable(fixture);
    detectChanges(fixture);

    const banner = query('.treemap-banner-danger');
    expect(banner?.getAttribute('role')).toBe('alert');
    expect(text('.treemap-banner-danger')).toContain('no longer available');
    expect(text('.treemap-path')).toBe('/tmp/lib');
    expect(queryAll('rect.treemap-rect')).toHaveLength(3);
    expect(component.current()?.path).toBe('/tmp/lib');
  });

  it('resets navigation when the parent switches scans', async () => {
    wailsSpy.getDiskUsageChildren.mockResolvedValue(
      childrenResponse('/tmp/lib/photos', []),
    );
    await open();

    queryAll<SVGRectElement>('rect.treemap-rect')
      .find((rect) => rect.getAttribute('aria-label')?.startsWith('photos:') ?? false)
      ?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await whenStable(fixture);
    detectChanges(fixture);
    expect(text('.treemap-path')).toBe('/tmp/lib/photos');

    fixture.componentRef.setInput('scanId', 'scan_2');
    await setUsage(
      sampleUsage({
        path: '/tmp/other',
        name: 'other',
        children: [
          sampleNode({
            path: '/tmp/other/movie.mp4',
            name: 'movie.mp4',
            kind: 'file',
            sizeBytes: 2048,
            fileCount: 1,
          }),
        ],
      }),
    );

    expect(text('.treemap-path')).toBe('/tmp/other');
    expect(queryAll('rect.treemap-rect')).toHaveLength(1);
    expect(query('.treemap-banner-danger')).toBeNull();
  });
});
