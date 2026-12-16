import {
  beforeEach,
  describe,
  expect,
  it,
  type MockedObject,
  vi,
} from 'vitest';
import { TestBed } from '@angular/core/testing';

import { I18nService } from './i18n.service';
import { ToastService } from './toast.service';
import { Wails } from './wails';
import { WindowLauncher } from './window-launcher.service';

/** Mirrors the backend contract: one window per route, reuse focuses it. */
function createWindowBackend(): MockedObject<Wails> {
  const open = new Set<string>();
  const stub = {
    openToolWindow: vi.fn().mockName('Wails.openToolWindow'),
  } as unknown as MockedObject<Wails>;
  stub.openToolWindow.mockImplementation((route: string) => {
    const created = !open.has(route);
    open.add(route);
    return Promise.resolve({
      success: true,
      message: created ? 'opened' : 'focused',
      route,
      windowName: `tool:${route.replace(/^\//, '')}`,
      created,
    });
  });
  return stub;
}

describe('WindowLauncher', () => {
  let wails: MockedObject<Wails>;

  beforeEach(() => {
    localStorage.removeItem('ff-preferences');
    wails = createWindowBackend();

    TestBed.configureTestingModule({
      providers: [{ provide: Wails, useValue: wails }],
    });
  });

  it('forwards the route to the window service', async () => {
    const launcher = TestBed.inject(WindowLauncher);

    const response = await launcher.open('/image-crop');

    expect(wails.openToolWindow).toHaveBeenCalledTimes(1);

    expect(wails.openToolWindow).toHaveBeenCalledWith('/image-crop');
    expect(response.success).toBe(true);
    expect(response.created).toBe(true);
  });

  it('reuses the existing window for the same route', async () => {
    const launcher = TestBed.inject(WindowLauncher);

    const first = await launcher.open('/image-crop');
    const second = await launcher.open('/image-crop');

    expect(first.created).toBe(true);
    expect(second.created).toBe(false);
    expect(second.windowName).toBe(first.windowName);
    expect(wails.openToolWindow).toHaveBeenCalledTimes(2);
  });

  it('shows a toast when the window cannot be opened', async () => {
    wails.openToolWindow.mockResolvedValue({
      success: false,
      message: 'open tool window: "/settings" is not an openable tool page',
      route: '/settings',
      windowName: '',
      created: false,
    });
    const launcher = TestBed.inject(WindowLauncher);
    const toast = TestBed.inject(ToastService);
    const i18n = TestBed.inject(I18nService);

    const response = await launcher.open('/settings');

    expect(response.success).toBe(false);
    expect(toast.toasts().length).toBe(1);
    expect(toast.toasts()[0].tone).toBe('danger');
    expect(toast.toasts()[0].body).toContain('is not an openable tool page');
    expect(toast.toasts()[0].title).toBe(i18n.t('window.open.failedTitle'));
  });
});
