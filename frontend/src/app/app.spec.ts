import {
  beforeEach,
  describe,
  expect,
  it,
  type MockedObject,
  vi,
} from 'vitest';
import {
  Component,
  provideZonelessChangeDetection,
  ChangeDetectionStrategy,
} from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { EMPTY } from 'rxjs';

import { App, RAIL_GROUP_STORAGE_KEY } from './app';
import { findShortcutById, formatShortcutLabel } from './config/shortcuts';
import { GlobalDropService } from './services/global-drop.service';
import { ShortcutService } from './services/shortcut.service';
import { ToolchainStatus, Wails } from './services/wails';
import { detectChanges } from '../testing/fixture';

@Component({
  selector: 'app-test-deep-link',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.Eager,
  template: '',
})
class TestDeepLinkPage {}

const TEST_ROUTES = [{ path: 'image-crop', component: TestDeepLinkPage }];

const TOOLCHAIN_FALLBACK: ToolchainStatus = {
  success: false,
  message: 'Toolchain IPC unavailable in the test shell.',
  ready: false,
  installing: false,
  percent: 0,
  storageDir: '',
  components: [],
  model: 'small',
  ocrLanguages: [],
};

function createWailsStub(): MockedObject<Wails> {
  const stub = {
    isRuntimeAvailable: vi.fn().mockName('Wails.isRuntimeAvailable'),
    getToolchainStatus: vi.fn().mockName('Wails.getToolchainStatus'),
    getToolchainInstallState: vi
      .fn()
      .mockName('Wails.getToolchainInstallState'),
    startToolchainInstall: vi.fn().mockName('Wails.startToolchainInstall'),
    cancelToolchainInstall: vi.fn().mockName('Wails.cancelToolchainInstall'),
  } as unknown as MockedObject<Wails>;
  stub.isRuntimeAvailable.mockReturnValue(false);
  stub.getToolchainStatus.mockResolvedValue(TOOLCHAIN_FALLBACK);
  stub.getToolchainInstallState.mockResolvedValue(TOOLCHAIN_FALLBACK);
  stub.startToolchainInstall.mockResolvedValue(TOOLCHAIN_FALLBACK);
  stub.cancelToolchainInstall.mockResolvedValue(TOOLCHAIN_FALLBACK);
  (
    stub as unknown as {
      toolchainInstall$: unknown;
    }
  ).toolchainInstall$ = EMPTY;
  return stub;
}

describe('App', () => {
  let globalDrop: GlobalDropService;

  beforeEach(async () => {
    localStorage.removeItem('ff-recent-tools');
    localStorage.removeItem(RAIL_GROUP_STORAGE_KEY);

    await TestBed.configureTestingModule({
      imports: [App],
      providers: [
        provideZonelessChangeDetection(),
        provideRouter(TEST_ROUTES),
        { provide: Wails, useValue: createWailsStub() },
      ],
    }).compileComponents();

    globalDrop = TestBed.inject(GlobalDropService);
  });

  it('creates the app shell', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    expect(fixture.componentInstance).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.app-frame')).toBeTruthy();
  });

  it('renders a skip link to the main content as the first focusable element', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const compiled = fixture.nativeElement as HTMLElement;
    const firstFocusable = compiled.querySelector(
      'a[href], button, input, select, textarea, [tabindex]:not([tabindex="-1"])',
    );
    expect(firstFocusable?.classList.contains('skip-link')).toBe(true);
    expect(firstFocusable?.getAttribute('href')).toBe('#main-content');
    expect(firstFocusable?.textContent?.trim()).toBe('Skip to content');

    const main = compiled.querySelector('main#main-content');
    expect(main?.getAttribute('tabindex')).toBe('-1');
  });

  it('renders the FileForge brand block', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const compiled = fixture.nativeElement as HTMLElement;
    expect(
      compiled.querySelector('.rail-brand-wordmark')?.textContent,
    ).toContain('FILEFORGE');
    expect(compiled.querySelector('.rail-brand-mark')).toBeTruthy();
  });

  it('pins Home, Settings, Status, Automations, Duplicates and Search in order', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const labels = (
      Array.from(
        fixture.nativeElement.querySelectorAll('.rail-primary .nav-item-label'),
      ) as HTMLElement[]
    ).map((label) => label.textContent?.trim());

    expect(labels).toEqual([
      'Home',
      'Settings',
      'Status',
      'Automations',
      'Duplicates',
      'Search',
    ]);
  });

  it('renders every collapsible group closed by default', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const headers = Array.from(
      fixture.nativeElement.querySelectorAll('.rail-group-toggle'),
    ) as HTMLButtonElement[];

    expect(
      headers.map((header) =>
        header.querySelector('.rail-group-label')?.textContent?.trim(),
      ),
    ).toEqual([
      'Image',
      'PDF',
      'Documents',
      'Files',
      'Video',
      'Audio',
      'Insights',
      'Recipes',
    ]);
    expect(
      headers.every(
        (header) => header.getAttribute('aria-expanded') === 'false',
      ),
    ).toBe(true);
    expect(
      headers.every((header) => header.getAttribute('aria-controls')),
    ).toBe(true);
  });

  it('toggles a rail group, persists the choice and restores it', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const header = (): HTMLButtonElement =>
      fixture.nativeElement.querySelector(
        '.rail-group-toggle',
      ) as HTMLButtonElement;
    const region = (): HTMLElement =>
      fixture.nativeElement.querySelector('#rail-group-image') as HTMLElement;

    expect(region().hidden).toBe(true);

    header().click();
    detectChanges(fixture);

    expect(header().getAttribute('aria-expanded')).toBe('true');
    expect(region().hidden).toBe(false);
    expect(
      JSON.parse(localStorage.getItem(RAIL_GROUP_STORAGE_KEY) ?? '{}'),
    ).toEqual({
      image: true,
    });

    header().click();
    detectChanges(fixture);

    expect(header().getAttribute('aria-expanded')).toBe('false');
    expect(region().hidden).toBe(true);
    expect(
      JSON.parse(localStorage.getItem(RAIL_GROUP_STORAGE_KEY) ?? '{}'),
    ).toEqual({
      image: false,
    });

    header().click();
    detectChanges(fixture);
    fixture.destroy();

    const reloaded = TestBed.createComponent(App);
    detectChanges(reloaded);
    const reloadedHeader = reloaded.nativeElement.querySelector(
      '.rail-group-toggle',
    ) as HTMLButtonElement;
    expect(reloadedHeader.getAttribute('aria-expanded')).toBe('true');
  });

  it('opens the group that owns a deep link on load', async () => {
    const router = TestBed.inject(Router);
    await router.navigateByUrl('/image-crop');

    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const header = fixture.nativeElement.querySelector(
      '.rail-group-toggle',
    ) as HTMLButtonElement;
    expect(header.getAttribute('aria-expanded')).toBe('true');
    expect(
      (fixture.nativeElement.querySelector('#rail-group-image') as HTMLElement)
        .hidden,
    ).toBe(false);
    // The reveal is a default, not a manual choice: it must not be persisted.
    expect(localStorage.getItem(RAIL_GROUP_STORAGE_KEY)).toBeNull();
  });

  it('does not render an empty rail group', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const groups = Array.from(
      fixture.nativeElement.querySelectorAll('.rail-group'),
    ) as HTMLElement[];

    expect(groups.length).toBeGreaterThan(0);
    for (const group of groups) {
      expect(group.querySelectorAll('.nav-item').length).toBeGreaterThan(0);
    }
    const labels = groups.map((group) =>
      group.querySelector('.rail-group-label')?.textContent?.trim(),
    );
    expect(labels).not.toContain('Workspace');
    expect(labels).not.toContain('System');
  });

  it('renders each pinned destination exactly once', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const links = Array.from(
      fixture.nativeElement.querySelectorAll('.rail-nav .nav-item'),
    ) as HTMLElement[];
    const labels = links.map((link) =>
      link.querySelector('.nav-item-label')?.textContent?.trim(),
    );

    for (const pinned of [
      'Home',
      'Settings',
      'Status',
      'Automations',
      'Duplicates',
      'Search',
    ]) {
      expect(labels.filter((label) => label === pinned).length).toBe(1);
    }
  });

  it('uses a native button for the group header so keyboard activation works', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const header = fixture.nativeElement.querySelector(
      '.rail-group-toggle',
    ) as HTMLButtonElement;

    // A real button is focusable and leaves Enter/Space activation to the
    // browser; the component installs no key handler that could swallow it.
    expect(header.tagName).toBe('BUTTON');
    expect(header.type).toBe('button');
    expect(header.disabled).toBe(false);
    expect(header.tabIndex).toBe(0);

    const enter = new KeyboardEvent('keydown', {
      key: 'Enter',
      bubbles: true,
      cancelable: true,
    });
    header.dispatchEvent(enter);
    expect(enter.defaultPrevented).toBe(false);

    // The click the browser synthesises for Enter/Space toggles the group and
    // the header node survives the re-render, so focus is not lost.
    header.click();
    detectChanges(fixture);

    expect(header.getAttribute('aria-expanded')).toBe('true');
    expect(fixture.nativeElement.querySelector('.rail-group-toggle')).toBe(
      header,
    );
  });

  it('renders the Audio group in the rail', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const groups = Array.from(
      fixture.nativeElement.querySelectorAll('.rail-group'),
    ) as HTMLElement[];
    const audio = groups.find(
      (group) =>
        group.querySelector('.rail-group-label')?.textContent?.trim() ===
        'Audio',
    );

    expect(audio).toBeTruthy();
    const labels = Array.from(
      audio?.querySelectorAll('.nav-item-label') ?? [],
    ).map((label) => label.textContent?.trim());
    expect(labels).toEqual([
      'Extract',
      'Convert',
      'Normalize',
      'Cleanup',
      'Trim Silence',
      'Merge',
      'Chapters',
      'Tags',
    ]);
  });

  it('opens the command palette with Ctrl+K', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'k',
        ctrlKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);

    expect(fixture.nativeElement.querySelector('.palette')).toBeTruthy();
  });

  it('opens the command palette with Meta+K', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'K',
        metaKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);

    expect(fixture.nativeElement.querySelector('.palette')).toBeTruthy();
  });

  it('closes the command palette with Escape', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'k',
        ctrlKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);
    expect(fixture.nativeElement.querySelector('.palette')).toBeTruthy();

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Escape',
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);

    expect(fixture.nativeElement.querySelector('.palette')).toBeNull();
  });

  it('shows the registry label in the palette trigger', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const shortcuts = TestBed.inject(ShortcutService);
    const expected = formatShortcutLabel(
      findShortcutById('palette.open'),
      shortcuts.platform,
    );

    expect(
      (
        fixture.nativeElement.querySelector(
          '.palette-trigger-kbd',
        ) as HTMLElement
      ).textContent?.trim(),
    ).toBe(expected);
  });

  it('opens settings with Ctrl+,', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);
    const navigate = vi
      .spyOn(TestBed.inject(Router), 'navigateByUrl')
      .mockResolvedValue(true);

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: ',',
        ctrlKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );

    expect(navigate).toHaveBeenCalledWith('/settings');
  });

  it('opens the shortcut sheet with ?', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: '?',
        shiftKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);

    expect(fixture.nativeElement.querySelector('.shortcut-sheet')).toBeTruthy();
  });

  it('closes the shortcut sheet with Escape', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: '?',
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);
    expect(fixture.nativeElement.querySelector('.shortcut-sheet')).toBeTruthy();

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Escape',
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);

    expect(fixture.nativeElement.querySelector('.shortcut-sheet')).toBeNull();
  });

  it('ignores shell shortcuts typed into a form field', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);
    const input = document.createElement('input');
    document.body.appendChild(input);

    input.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'k',
        ctrlKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);

    expect(fixture.nativeElement.querySelector('.palette')).toBeNull();
    input.remove();
  });

  it('ignores shell shortcuts while a dialog is open', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'k',
        ctrlKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);

    const navigate = vi
      .spyOn(TestBed.inject(Router), 'navigateByUrl')
      .mockResolvedValue(true);

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: ',',
        ctrlKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );
    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: '?',
        shiftKey: true,
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);

    expect(navigate).not.toHaveBeenCalled();
    expect(
      fixture.nativeElement.querySelectorAll('[role="dialog"]').length,
    ).toBe(1);
  });

  it('ignores a default-prevented shell shortcut', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const event = new KeyboardEvent('keydown', {
      key: 'k',
      ctrlKey: true,
      bubbles: true,
      cancelable: true,
    });
    event.preventDefault();
    document.dispatchEvent(event);
    detectChanges(fixture);

    expect(fixture.nativeElement.querySelector('.palette')).toBeNull();
  });

  it('routes page shortcuts to the registered controller', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const shortcuts = TestBed.inject(ShortcutService);
    const page = {
      toolId: 'tool.test',
      requestOpenFiles: vi
        .fn()
        .mockName('requestOpenFiles')
        .mockReturnValue(true),
      requestRun: vi.fn().mockName('requestRun').mockReturnValue(true),
    };
    shortcuts.registerPage(page);

    const event = new KeyboardEvent('keydown', {
      key: 'Enter',
      ctrlKey: true,
      bubbles: true,
      cancelable: true,
    });
    document.dispatchEvent(event);

    expect(page.requestRun).toHaveBeenCalledTimes(1);
    expect(event.defaultPrevented).toBe(true);
    shortcuts.unregisterPage(page);
  });

  it('opens the activity drawer from the topbar trigger', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    const trigger = fixture.nativeElement.querySelector(
      '.activity-trigger',
    ) as HTMLButtonElement;
    trigger.click();
    detectChanges(fixture);

    expect(
      fixture.nativeElement.querySelector('.activity-drawer'),
    ).toBeTruthy();
  });

  it('ignores a shell drop event owned by a local file drop target', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    fixture.componentInstance.handleNativeDrop({
      data: {
        droppedFiles: ['/tmp/photo.png'],
        dropTargetDetails: { id: 'ff-drop-2' },
      },
    });
    detectChanges(fixture);

    expect(globalDrop.open()).toBe(false);
    expect(fixture.nativeElement.querySelector('.drop-backdrop')).toBeNull();
  });

  it('opens the global drop overlay for an app shell drop', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    fixture.componentInstance.handleNativeDrop({
      data: {
        droppedFiles: ['/tmp/photo.png'],
        dropTargetDetails: { id: 'app-shell-drop' },
      },
    });
    detectChanges(fixture);

    expect(globalDrop.open()).toBe(true);
    expect(fixture.nativeElement.querySelector('.drop-backdrop')).toBeTruthy();
    expect(
      fixture.nativeElement.querySelector('.drop-card-name')?.textContent,
    ).toContain('Image Convert');
  });

  it('opens the global drop overlay for a drop without a target', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    fixture.componentInstance.handleNativeDrop({
      data: { files: ['/tmp/notes.md'] },
    });
    detectChanges(fixture);

    expect(globalDrop.open()).toBe(true);
    expect(
      fixture.nativeElement.querySelector('.drop-card-name')?.textContent,
    ).toContain('Markdown → PDF');
  });

  it('ignores malformed shell drop payloads', () => {
    const fixture = TestBed.createComponent(App);
    detectChanges(fixture);

    fixture.componentInstance.handleNativeDrop({ data: { files: [42, ''] } });
    fixture.componentInstance.handleNativeDrop(null);
    detectChanges(fixture);

    expect(globalDrop.open()).toBe(false);
  });
});
