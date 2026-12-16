import {
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  type MockedObject,
  vi,
} from 'vitest';
import { TestBed } from '@angular/core/testing';

import {
  ClipboardService,
  RUNTIME_CLIPBOARD,
  RuntimeClipboard,
} from './clipboard.service';

describe('ClipboardService', () => {
  let runtime: MockedObject<RuntimeClipboard>;
  let service: ClipboardService;
  const originalClipboard = Object.getOwnPropertyDescriptor(
    navigator,
    'clipboard',
  );

  function configure(): ClipboardService {
    TestBed.configureTestingModule({
      providers: [{ provide: RUNTIME_CLIPBOARD, useValue: runtime }],
    });

    return TestBed.inject(ClipboardService);
  }

  function setBrowserClipboard(value: unknown): void {
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value,
    });
  }

  beforeEach(() => {
    runtime = {
      SetText: vi.fn().mockName('RuntimeClipboard.SetText'),
    } as unknown as MockedObject<RuntimeClipboard>;
    runtime.SetText.mockResolvedValue(undefined);
    service = configure();
  });

  afterEach(() => {
    TestBed.resetTestingModule();
    if (originalClipboard) {
      Object.defineProperty(navigator, 'clipboard', originalClipboard);
    } else {
      delete (
        navigator as unknown as {
          clipboard?: unknown;
        }
      ).clipboard;
    }
  });

  it('copies through the Wails runtime first', async () => {
    const browserWriteText = vi
      .fn()
      .mockName('browserWriteText')
      .mockResolvedValue(undefined);
    setBrowserClipboard({ writeText: browserWriteText });

    await expect(service.writeText('/tmp/photos/a.bin')).resolves.toEqual(true);

    expect(runtime.SetText).toHaveBeenCalledWith('/tmp/photos/a.bin');
    expect(browserWriteText).not.toHaveBeenCalled();
  });

  it('falls back to navigator.clipboard when the runtime fails', async () => {
    runtime.SetText.mockRejectedValue(new Error('runtime unavailable'));
    const browserWriteText = vi
      .fn()
      .mockName('browserWriteText')
      .mockResolvedValue(undefined);
    setBrowserClipboard({ writeText: browserWriteText });

    await expect(service.writeText('/tmp/photos/a.bin')).resolves.toEqual(true);

    expect(runtime.SetText).toHaveBeenCalledWith('/tmp/photos/a.bin');
    expect(browserWriteText).toHaveBeenCalledWith('/tmp/photos/a.bin');
  });

  it('returns false when the runtime and the browser API both fail', async () => {
    runtime.SetText.mockRejectedValue(new Error('runtime unavailable'));
    const browserWriteText = vi
      .fn()
      .mockName('browserWriteText')
      .mockRejectedValue(new Error('clipboard unavailable'));
    setBrowserClipboard({ writeText: browserWriteText });

    await expect(service.writeText('/tmp/photos/a.bin')).resolves.toEqual(
      false,
    );

    expect(browserWriteText).toHaveBeenCalled();
  });

  it('returns false when the runtime fails and no browser API exists', async () => {
    runtime.SetText.mockRejectedValue(new Error('runtime unavailable'));
    setBrowserClipboard(undefined);

    await expect(service.writeText('/tmp/photos/a.bin')).resolves.toEqual(
      false,
    );
  });

  it('rejects empty text without touching either clipboard', async () => {
    const browserWriteText = vi
      .fn()
      .mockName('browserWriteText')
      .mockResolvedValue(undefined);
    setBrowserClipboard({ writeText: browserWriteText });

    await expect(service.writeText('')).resolves.toEqual(false);

    expect(runtime.SetText).not.toHaveBeenCalled();
    expect(browserWriteText).not.toHaveBeenCalled();
  });
});
