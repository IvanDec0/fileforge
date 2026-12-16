import {
  beforeEach,
  describe,
  expect,
  it,
  type MockedObject,
  vi,
} from 'vitest';
import { Component, ChangeDetectionStrategy } from '@angular/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { ToolWindowResponse } from '../../services/wails';
import { WindowLauncher } from '../../services/window-launcher.service';
import { OpenWindowAction } from './open-window-action';
import { detectChanges, whenStable } from '../../../testing/fixture';

@Component({ changeDetection: ChangeDetectionStrategy.Eager, template: '' })
class BlankPage {}

describe('OpenWindowAction', () => {
  let fixture: ComponentFixture<OpenWindowAction>;
  let launcher: MockedObject<WindowLauncher>;
  let router: Router;

  function stubResponse(route: string): ToolWindowResponse {
    return {
      success: true,
      message: 'opened',
      route,
      windowName: `tool:${route.replace(/^\//, '')}`,
      created: true,
    };
  }

  beforeEach(async () => {
    launcher = {
      open: vi.fn().mockName('WindowLauncher.open'),
    } as unknown as MockedObject<WindowLauncher>;
    launcher.open.mockImplementation((route: string) =>
      Promise.resolve(stubResponse(route)),
    );

    await TestBed.configureTestingModule({
      imports: [OpenWindowAction],
      providers: [
        provideRouter([
          { path: 'image-crop', component: BlankPage },
          { path: 'settings', component: BlankPage },
        ]),
        { provide: WindowLauncher, useValue: launcher },
      ],
    }).compileComponents();

    router = TestBed.inject(Router);
  });

  async function renderAt(url: string): Promise<void> {
    await router.navigateByUrl(url);
    fixture = TestBed.createComponent(OpenWindowAction);
    detectChanges(fixture);
  }

  function button(): HTMLButtonElement | null {
    return fixture.nativeElement.querySelector('.open-window');
  }

  it('opens the tool of the current route', async () => {
    await renderAt('/image-crop');

    button()?.click();
    await whenStable(fixture);

    expect(launcher.open).toHaveBeenCalledTimes(1);

    expect(launcher.open).toHaveBeenCalledWith('/image-crop');
  });

  it('renders the action on a tool page', async () => {
    await renderAt('/image-crop');

    expect(button()).not.toBeNull();
    expect(button()?.textContent).toContain('Open in new window');
  });

  it('renders nothing outside a tool page', async () => {
    await renderAt('/settings');

    expect(button()).toBeNull();
    expect(fixture.nativeElement.textContent?.trim()).toBe('');
  });

  it('disables the button while the window request is in flight', async () => {
    await renderAt('/image-crop');

    let release: (response: ToolWindowResponse) => void = () => undefined;
    launcher.open.mockReturnValue(
      new Promise<ToolWindowResponse>((resolve) => {
        release = resolve;
      }),
    );

    button()?.click();
    detectChanges(fixture);
    expect(button()?.disabled).toBe(true);

    release(stubResponse('/image-crop'));
    await whenStable(fixture);
    detectChanges(fixture);

    expect(button()?.disabled).toBe(false);
    expect(launcher.open).toHaveBeenCalledTimes(1);
    expect(launcher.open).toHaveBeenCalledWith('/image-crop');
  });
});
