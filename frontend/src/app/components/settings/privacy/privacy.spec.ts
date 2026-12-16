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

import { SettingsPrivacy } from './privacy';
import { I18nService } from '../../../services/i18n.service';
import { PrivacyState, Wails } from '../../../services/wails';
import { detectChanges } from '../../../../testing/fixture';

describe('SettingsPrivacy', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<SettingsPrivacy>;
  let component: SettingsPrivacy;
  let wailsSpy: MockedObject<Wails>;

  function state(overrides: Partial<PrivacyState> = {}): PrivacyState {
    return {
      offline: false,
      retentionDays: 90,
      entries: [
        {
          host: 'api.github.com',
          purpose: 'update',
          bytes: 0,
          at: Date.UTC(2026, 0, 2, 3, 4, 5),
          source: 'go',
        },
      ],
      queuedDownloads: 0,
      ...overrides,
    };
  }

  beforeEach(async () => {
    wailsSpy = {
      getPrivacyState: vi.fn().mockName('Wails.getPrivacyState'),
      setOffline: vi.fn().mockName('Wails.setOffline'),
      clearEgressLog: vi.fn().mockName('Wails.clearEgressLog'),
    } as unknown as MockedObject<Wails>;
    wailsSpy.getPrivacyState.mockResolvedValue(state());
    wailsSpy.setOffline.mockImplementation((enabled: boolean) =>
      Promise.resolve(state({ offline: enabled })),
    );
    wailsSpy.clearEgressLog.mockResolvedValue(state({ entries: [] }));

    await TestBed.configureTestingModule({
      imports: [SettingsPrivacy],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    TestBed.inject(I18nService).setLocale('en');
    fixture = TestBed.createComponent(SettingsPrivacy);
    component = fixture.componentInstance;
    detectChanges(fixture);
  });

  afterEach(() => {
    TestBed.inject(I18nService).setLocale('en');
  });

  function toggle(): HTMLInputElement {
    return fixture.nativeElement.querySelector(
      '#settings-privacy-offline',
    ) as HTMLInputElement;
  }

  function setChecked(input: HTMLInputElement, checked: boolean): void {
    input.checked = checked;
    input.dispatchEvent(new Event('change'));
  }

  it('renders the explanation and the log without URL leakage', async () => {
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    const element = fixture.nativeElement as HTMLElement;
    expect(element.textContent).toContain(
      'FileForge makes no network request during a job unless it updates itself, installs a tool or model, downloads media from a link you added, or fetches a remote image referenced by a Markdown document.',
    );
    expect(element.textContent).toContain('api.github.com');
    expect(element.textContent).toContain('Update check');
    expect(element.textContent).toContain('FileForge');

    // The model has no URL fields; assert the rendered log cannot leak one.
    expect(element.textContent).not.toContain('?');
    expect(element.textContent).not.toContain('https://');
    expect(element.textContent).not.toContain('/watch');
  });

  it('enables Offline mode immediately when no download is queued', async () => {
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    setChecked(toggle(), true);
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.setOffline).toHaveBeenCalledTimes(1);

    expect(wailsSpy.setOffline).toHaveBeenCalledWith(true);
    expect(component.confirmOpen()).toBe(false);
    expect(component.offline()).toBe(true);
  });

  it('asks for confirmation when a download is queued', async () => {
    wailsSpy.getPrivacyState.mockResolvedValue(state({ queuedDownloads: 2 }));
    component.refresh();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    setChecked(toggle(), true);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(component.confirmOpen()).toBe(true);
    expect(wailsSpy.setOffline).not.toHaveBeenCalled();

    const dialog = (fixture.nativeElement as HTMLElement).querySelector(
      '[role="dialog"]',
    );
    expect(dialog?.textContent).toContain('A download is queued');

    component.cancelConfirm();
    detectChanges(fixture);
    expect(component.confirmOpen()).toBe(false);
    expect(wailsSpy.setOffline).not.toHaveBeenCalled();
    expect(toggle().checked).toBe(false);

    setChecked(toggle(), true);
    await vi.advanceTimersByTimeAsync(0);
    component.confirmOffline();
    await vi.advanceTimersByTimeAsync(0);

    expect(wailsSpy.setOffline).toHaveBeenCalledTimes(1);

    expect(wailsSpy.setOffline).toHaveBeenCalledWith(true);
  });

  it('clears the log', async () => {
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    component.clearLog();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.clearEgressLog).toHaveBeenCalled();
    expect(component.entries()).toEqual([]);
  });
});
