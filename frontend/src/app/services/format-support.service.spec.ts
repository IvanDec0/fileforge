import {
  beforeEach,
  describe,
  expect,
  it,
  type MockedObject,
  vi,
} from 'vitest';
import { TestBed } from '@angular/core/testing';

import { FormatSupportService } from './format-support.service';
import { Wails } from './wails';

describe('FormatSupportService', () => {
  let wailsSpy: MockedObject<Wails>;
  let service: FormatSupportService;

  function capability(id: string, available: boolean) {
    return {
      id,
      label: id,
      available,
      required: false,
      detail: '',
    };
  }

  function response(checks: ReturnType<typeof capability>[]) {
    return {
      success: true,
      message: '',
      checks,
      ocrLanguages: [],
    };
  }

  beforeEach(() => {
    wailsSpy = {
      getLocalCapabilities: vi.fn().mockName('Wails.getLocalCapabilities'),
    } as unknown as MockedObject<Wails>;
    TestBed.configureTestingModule({
      providers: [{ provide: Wails, useValue: wailsSpy }],
    });
    service = TestBed.inject(FormatSupportService);
  });

  it('maps the capability rows to the three format signals', async () => {
    wailsSpy.getLocalCapabilities.mockResolvedValue(
      response([
        capability('heif-read', true),
        capability('avif-read', true),
        capability('avif-write', false),
      ]),
    );

    await service.ensureLoaded();

    expect(service.readHEIF()).toBe(true);
    expect(service.readAVIF()).toBe(true);
    expect(service.writeAVIF()).toBe(false);
    expect(service.loading()).toBe(false);
  });

  it('probes the backend only once', async () => {
    wailsSpy.getLocalCapabilities.mockResolvedValue(
      response([capability('avif-write', true)]),
    );

    await Promise.all([service.ensureLoaded(), service.ensureLoaded()]);
    await service.ensureLoaded();

    expect(wailsSpy.getLocalCapabilities).toHaveBeenCalledTimes(1);
  });

  it('leaves every format unavailable when the capability read fails', async () => {
    wailsSpy.getLocalCapabilities.mockRejectedValue(new Error('ipc down'));

    await service.ensureLoaded();

    expect(service.readHEIF()).toBe(false);
    expect(service.readAVIF()).toBe(false);
    expect(service.writeAVIF()).toBe(false);
    expect(service.loading()).toBe(false);
  });
});
