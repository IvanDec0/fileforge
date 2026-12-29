import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import { routes } from './app.routes';
import { Wails } from './services/wails';
import { clearToolStorage } from '../testing/tool-storage';

interface LazyRouteSample {
  readonly path: string;
  readonly tag: string;
  readonly selector: string;
  /** Defaults to true; set false when the anchor is a form control. */
  readonly expectText?: boolean;
}

/**
 * One representative route per tool group plus the system pages. The router
 * only activates a `loadComponent` route after the dynamic import settles, so
 * the component tag being present proves the chunk resolved and mounted, and
 * the anchor proves its template rendered.
 *
 * `system.status` routes to `/tool-catalog`, so one navigation covers both the
 * ToolCatalog and Status entries. Home stays eager and is not exercised here;
 * `app.spec.ts` covers it.
 */
const LAZY_ROUTES: readonly LazyRouteSample[] = [
  { path: '/image-crop', tag: 'app-image-crop', selector: 'h1.page-title' },
  { path: '/pdf-merge', tag: 'app-pdf-merge', selector: 'h1.page-title' },
  {
    path: '/pdf-compare',
    tag: 'app-pdf-compare',
    selector: 'h1.page-title',
  },
  {
    path: '/pdf-redact',
    tag: 'app-pdf-redact',
    selector: '#pdf-redact-terms',
    expectText: false,
  },
  {
    path: '/image-compare',
    tag: 'app-image-compare',
    selector: '#image-compare-threshold',
    expectText: false,
  },
  {
    path: '/pdf-page-labels',
    tag: 'app-pdf-page-labels',
    selector: 'h1.page-title',
  },
  {
    path: '/pdf-sign',
    tag: 'app-pdf-sign',
    selector: '#pdf-sign-certificate',
    expectText: false,
  },
  {
    path: '/pdf-verify-signature',
    tag: 'app-pdf-verify-signature',
    selector: '#pdf-verify-trust-bundle',
    expectText: false,
  },
  { path: '/video-trim', tag: 'app-video-trim', selector: 'h1.page-title' },
  {
    path: '/video-enhance',
    tag: 'app-video-enhance',
    selector: 'h1.page-title',
  },
  {
    path: '/video-subtitles',
    tag: 'app-video-subtitles',
    selector: '#video-subtitles-format',
    expectText: false,
  },
  {
    path: '/video-remux',
    tag: 'app-video-remux',
    selector: '#video-remux-container',
    expectText: false,
  },
  {
    path: '/video-gif',
    tag: 'app-video-gif',
    selector: '#video-gif-duration',
    expectText: false,
  },
  {
    path: '/video-contact-sheet',
    tag: 'app-video-contact-sheet',
    selector: '#video-contact-rows',
    expectText: false,
  },

  {
    path: '/doc-md-to-pdf',
    tag: 'app-doc-md-to-pdf',
    selector: 'h1.page-title',
  },
  {
    path: '/doc-to-markdown',
    tag: 'app-doc-to-markdown',
    selector: 'h1.page-title',
  },
  {
    path: '/audio-convert',
    tag: 'app-audio-convert',
    selector: 'h1.page-title',
  },
  {
    path: '/audio-cleanup',
    tag: 'app-audio-cleanup',
    selector: 'h1.page-title',
  },
  {
    path: '/audio-trim-silence',
    tag: 'app-audio-trim-silence',
    selector: '#audio-trim-threshold',
    expectText: false,
  },
  {
    path: '/audio-merge',
    tag: 'app-audio-merge',
    selector: 'h1.page-title',
  },
  {
    path: '/audio-chapters',
    tag: 'app-audio-chapters',
    selector: 'h1.page-title',
  },
  {
    path: '/audio-tags',
    tag: 'app-audio-tags',
    selector: 'h1.page-title',
  },
  {
    path: '/pdf-rotate',
    tag: 'app-pdf-rotate',
    selector: '#pdf-rotate-pages',
    // The anchor is a bare input, so presence is the meaningful assertion.
    expectText: false,
  },
  { path: '/checksum', tag: 'app-checksum', selector: 'h1.page-title' },
  {
    path: '/metadata-scrub',
    tag: 'app-metadata-scrub',
    selector: 'h1.page-title',
  },
  {
    path: '/rename',
    tag: 'app-rename',
    selector: '#rename-template',
    expectText: false,
  },
  {
    path: '/file-shred',
    tag: 'app-file-shred',
    selector: 'h1.page-title',
  },
  {
    path: '/file-encrypt',
    tag: 'app-file-encrypt',
    selector: '#file-encrypt-password',
    expectText: false,
  },
  {
    path: '/file-decrypt',
    tag: 'app-file-decrypt',
    selector: '#file-decrypt-password',
    expectText: false,
  },
  {
    path: '/file-split',
    tag: 'app-file-split',
    selector: '#file-split-part-size',
    expectText: false,
  },
  {
    path: '/file-join',
    tag: 'app-file-join',
    selector: 'h1.page-title',
  },
  {
    path: '/image-restore',
    tag: 'app-image-restore',
    selector: '#image-restore-blend',
    expectText: false,
  },
  {
    path: '/image-erase',
    tag: 'app-image-erase',
    selector: '#image-erase-clear-regions',
    expectText: false,
  },
  {
    path: '/image-resize',
    tag: 'app-image-resize',
    selector: '#image-resize-longest-edge',
    expectText: false,
  },
  {
    path: '/pdf-to-images',
    tag: 'app-pdf-to-images',
    selector: '#pdf-to-images-pages',
    expectText: false,
  },
  { path: '/duplicates', tag: 'app-duplicates', selector: '.page-readonly' },
  { path: '/search', tag: 'app-content-search', selector: '.page-local' },
  { path: '/insights', tag: 'app-insights', selector: 'h1.page-title' },
  {
    path: '/settings',
    tag: 'app-settings',
    selector: '#settings-output-title',
  },
  {
    path: '/automations',
    tag: 'app-automations',
    selector: '#automation-summary-title',
  },
  {
    path: '/tool-catalog',
    tag: 'app-tool-catalog',
    selector: '#catalog-runtime-title',
  },
];

/**
 * Minimal Wails double. Known init calls get explicit empty successes so the
 * pages settle into their empty state; every other method resolves to a
 * failure response the components already handle, and event streams (`$`
 * properties) read as absent, exactly like the browser preview.
 */
function createWailsStub(): Wails {
  const known: Record<string, unknown> = {
    isRuntimeAvailable: () => false,
    listDuplicateScans: () =>
      Promise.resolve({ success: true, message: 'ok', scans: [] }),
    getSearchStatus: () =>
      Promise.resolve({
        success: true,
        message: 'ok',
        running: false,
        summary: {
          roots: 0,
          files: 0,
          indexedFiles: 0,
          skippedFiles: 0,
          errorFiles: 0,
          totalTextBytes: 0,
        },
        warnings: [],
      }),
    listSearchRoots: () =>
      Promise.resolve({ success: true, message: 'ok', roots: [] }),
    listTools: () =>
      Promise.resolve({ success: true, message: 'ok', tools: [] }),
    listRecipes: () =>
      Promise.resolve({ success: true, message: 'ok', recipes: [] }),
    listAutomationRules: () =>
      Promise.resolve({ success: true, message: 'ok', rules: [] }),
    getAutomationStatus: () =>
      Promise.resolve({
        success: true,
        message: 'ok',
        totalRules: 0,
        activeRules: 0,
      }),
    listAutomationRuns: () =>
      Promise.resolve({ success: true, message: 'ok', runs: [] }),
    inspectMetadata: () =>
      Promise.resolve({ success: true, message: 'ok', results: [] }),
  };

  const unavailable = () =>
    Promise.resolve({ success: false, message: 'unavailable' });

  return new Proxy(known, {
    get(target, property) {
      if (Reflect.has(target, property)) {
        return Reflect.get(target, property);
      }
      if (typeof property === 'string' && property.endsWith('$')) {
        return undefined;
      }
      return unavailable;
    },
  }) as unknown as Wails;
}

describe('lazy workbench routes', () => {
  beforeEach(() => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  afterEach(() => {
    localStorage.removeItem('ff-preferences');
    clearToolStorage();
  });

  it('renders each lazily loaded page on navigation', async () => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter(routes),
        { provide: Wails, useValue: createWailsStub() },
      ],
    });

    const harness = await RouterTestingHarness.create(LAZY_ROUTES[0].path);

    for (const route of LAZY_ROUTES) {
      if (route.path !== LAZY_ROUTES[0].path) {
        await harness.navigateByUrl(route.path);
      }

      const element = harness.routeNativeElement;
      expect(
        element,
        `${route.path} activates its routed component`,
      ).not.toBeNull();
      expect(
        element?.tagName.toLowerCase(),
        `${route.path} lazy chunk mounted ${route.tag}`,
      ).toBe(route.tag);

      const anchor = element?.querySelector(route.selector);
      expect(anchor, `${route.path} renders ${route.selector}`).not.toBeNull();

      if (route.expectText !== false) {
        expect(
          (anchor?.textContent ?? '').trim().length,
          `${route.path} renders page content`,
        ).toBeGreaterThan(0);
      }
    }
  });
});
