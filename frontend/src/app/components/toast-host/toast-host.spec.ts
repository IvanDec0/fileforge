import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ComponentFixture, TestBed } from '@angular/core/testing';

import { ToastHost } from './toast-host';
import { I18nService } from '../../services/i18n.service';
import { PREFERENCES_STORAGE_KEY } from '../../services/preferences.service';
import { ToastService } from '../../services/toast.service';
import { detectChanges } from '../../../testing/fixture';

describe('ToastHost', () => {
  let fixture: ComponentFixture<ToastHost>;
  let toastService: ToastService;

  beforeEach(async () => {
    localStorage.setItem(
      PREFERENCES_STORAGE_KEY,
      JSON.stringify({ language: 'en' }),
    );

    await TestBed.configureTestingModule({
      imports: [ToastHost],
    }).compileComponents();

    toastService = TestBed.inject(ToastService);
    toastService.clear();
    fixture = TestBed.createComponent(ToastHost);
    detectChanges(fixture);
  });

  afterEach(() => {
    TestBed.inject(I18nService).setLocale('en');
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
    toastService.clear();
    fixture.destroy();
  });

  function push(
    overrides: Partial<Parameters<ToastService['push']>[0]> = {},
    ttlMs = 0,
  ): void {
    toastService.push(
      {
        tone: 'success',
        title: 'Merge finished',
        body: '3 files ready',
        ...overrides,
      },
      ttlMs,
    );
    detectChanges(fixture);
  }

  function text(selector: string): string {
    return (
      (
        fixture.nativeElement.querySelector(selector) as HTMLElement | null
      )?.textContent?.trim() ?? ''
    );
  }

  it('renders the toast title and body', () => {
    push();

    expect(
      (
        fixture.nativeElement.querySelector('.toast-host') as HTMLElement
      ).getAttribute('role'),
    ).toBe('status');
    expect(text('.toast-title')).toBe('Merge finished');
    expect(text('.toast-body')).toBe('3 files ready');
  });

  it('runs the action and dismisses the toast', () => {
    const action = vi.fn().mockName('action');
    push({ actionLabel: 'View activity', action });

    (
      fixture.nativeElement.querySelector('.toast-action') as HTMLButtonElement
    ).click();
    detectChanges(fixture);

    expect(action).toHaveBeenCalled();
    expect(toastService.toasts().length).toBe(0);
    expect(fixture.nativeElement.querySelector('.toast')).toBeNull();
  });

  it('labels the dismiss button in Spanish', async () => {
    push();
    TestBed.inject(I18nService).setLocale('es');
    await TestBed.inject(I18nService).ensureSpanishLoaded();
    detectChanges(fixture);

    expect(
      (
        fixture.nativeElement.querySelector('.toast-close') as HTMLElement
      ).getAttribute('aria-label'),
    ).toBe('Descartar notificación');
  });

  it('dismisses from the close button', () => {
    push();

    (
      fixture.nativeElement.querySelector('.toast-close') as HTMLButtonElement
    ).click();
    detectChanges(fixture);

    expect(toastService.toasts().length).toBe(0);
    expect(fixture.nativeElement.querySelector('.toast')).toBeNull();
  });
});
