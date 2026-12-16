import { beforeEach, describe, expect, it, type Mock, vi } from 'vitest';
import { PageShortcutTarget, ShortcutService } from './shortcut.service';

function target(
  answers: {
    openFiles?: boolean;
    run?: boolean;
  } = {},
): PageShortcutTarget & {
  requestOpenFiles: Mock;
  requestRun: Mock;
} {
  return {
    toolId: 'tool.test',
    requestOpenFiles: vi
      .fn()
      .mockName('requestOpenFiles')
      .mockReturnValue(answers.openFiles ?? true),
    requestRun: vi
      .fn()
      .mockName('requestRun')
      .mockReturnValue(answers.run ?? true),
  };
}

function keydown(
  key: string,
  modifiers: Partial<{
    ctrlKey: boolean;
    metaKey: boolean;
    shiftKey: boolean;
    altKey: boolean;
  }> = {},
): KeyboardEvent {
  return new KeyboardEvent('keydown', {
    key,
    cancelable: true,
    ...modifiers,
  });
}

describe('ShortcutService', () => {
  let service: ShortcutService;

  beforeEach(() => {
    service = new ShortcutService();
  });

  it('routes Ctrl+Enter and Ctrl+O to the active page', () => {
    const page = target();
    service.registerPage(page);

    const run = keydown('Enter', { ctrlKey: true });
    expect(service.handlePageShortcut(run)).toBe(true);
    expect(page.requestRun).toHaveBeenCalledTimes(1);
    expect(run.defaultPrevented).toBe(true);

    const open = keydown('o', { metaKey: true });
    expect(service.handlePageShortcut(open)).toBe(true);
    expect(page.requestOpenFiles).toHaveBeenCalledTimes(1);
    expect(open.defaultPrevented).toBe(true);
  });

  it('does not consume the key when the page cannot honour it', () => {
    const page = target({ run: false });
    service.registerPage(page);

    const event = keydown('Enter', { ctrlKey: true });
    expect(service.handlePageShortcut(event)).toBe(false);
    expect(event.defaultPrevented).toBe(false);
  });

  it('ignores page shortcuts when no page is active', () => {
    const event = keydown('Enter', { ctrlKey: true });
    expect(service.handlePageShortcut(event, document)).toBe(false);
    expect(event.defaultPrevented).toBe(false);
  });

  it('ignores the shortcut while focus is in a form control', () => {
    const page = target();
    service.registerPage(page);
    const input = document.createElement('input');
    document.body.appendChild(input);

    let handled: boolean | null = null;
    input.addEventListener('keydown', (event) => {
      handled = service.handlePageShortcut(event as KeyboardEvent);
    });
    input.dispatchEvent(keydown('Enter', { ctrlKey: true }));

    expect(handled).toBe(false);
    expect(page.requestRun).not.toHaveBeenCalled();
    input.remove();
  });

  it('ignores the shortcut while a dialog is open', () => {
    const page = target();
    service.registerPage(page);
    const dialog = document.createElement('div');
    dialog.setAttribute('role', 'dialog');
    document.body.appendChild(dialog);

    expect(
      service.handlePageShortcut(keydown('Enter', { ctrlKey: true })),
    ).toBe(false);
    expect(page.requestRun).not.toHaveBeenCalled();
    dialog.remove();
  });

  it('ignores a default-prevented event', () => {
    const page = target();
    service.registerPage(page);
    const event = keydown('Enter', { ctrlKey: true });
    event.preventDefault();

    expect(service.handlePageShortcut(event, document)).toBe(false);
    expect(page.requestRun).not.toHaveBeenCalled();
  });

  it('ignores key repeat for non-idempotent page actions', () => {
    const page = target();
    service.registerPage(page);

    const event = new KeyboardEvent('keydown', {
      key: 'Enter',
      ctrlKey: true,
      repeat: true,
      cancelable: true,
    });

    expect(service.handlePageShortcut(event, document)).toBe(false);
    expect(page.requestRun).not.toHaveBeenCalled();
  });

  it('keeps the most recently registered page and never lets a stale one clear it', () => {
    const first = target();
    const second = target();

    service.registerPage(first);
    service.registerPage(second);
    expect(service.activePageTarget()).toBe(second);

    service.unregisterPage(first);
    expect(service.activePageTarget()).toBe(second);

    service.unregisterPage(second);
    expect(service.activePageTarget()).toBeNull();
  });
});
