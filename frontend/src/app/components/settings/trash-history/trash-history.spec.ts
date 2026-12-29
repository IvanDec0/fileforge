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

import { I18nService } from '../../../services/i18n.service';
import { PREFERENCES_STORAGE_KEY } from '../../../services/preferences.service';
import {
  JobHistoryEntry,
  JobOutputRecord,
  ListJobHistoryResponse,
  TrashInfoResponse,
  Wails,
} from '../../../services/wails';
import { TrashHistory } from './trash-history';
import { detectChanges } from '../../../../testing/fixture';

function output(overrides: Partial<JobOutputRecord> = {}): JobOutputRecord {
  return {
    path: '/tmp/out/a.webp',
    sizeBytes: 1024,
    modifiedAt: 1,
    ...overrides,
  };
}

function historyEntry(
  overrides: Partial<JobHistoryEntry> = {},
): JobHistoryEntry {
  return {
    jobId: 'job-1',
    toolId: 'tool.image.convert',
    createdAt: Date.now() - 1000,
    outputs: [output()],
    ...overrides,
  };
}

function historyResponse(entries: JobHistoryEntry[]): ListJobHistoryResponse {
  return { success: true, message: '', entries };
}

function trashResponse(files = 0, bytes = 0): TrashInfoResponse {
  return { success: true, message: '', files, bytes };
}

describe('TrashHistory', () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });
  let fixture: ComponentFixture<TrashHistory>;
  let wailsSpy: MockedObject<Wails>;
  let i18n: I18nService;

  function element(): HTMLElement {
    return fixture.nativeElement as HTMLElement;
  }

  function button(selector: string): HTMLButtonElement {
    const found = element().querySelector<HTMLButtonElement>(selector);
    if (!found) {
      throw new Error(`Missing button: ${selector}`);
    }
    return found;
  }

  async function render(
    entries: JobHistoryEntry[],
    trashFiles = 0,
    trashBytes = 0,
  ): Promise<void> {
    wailsSpy.listJobHistory.mockResolvedValue(historyResponse(entries));
    wailsSpy.trashInfo.mockResolvedValue(trashResponse(trashFiles, trashBytes));
    fixture = TestBed.createComponent(TrashHistory);
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);
  }

  beforeEach(async () => {
    localStorage.setItem(
      PREFERENCES_STORAGE_KEY,
      JSON.stringify({ language: 'en' }),
    );

    wailsSpy = {
      listJobHistory: vi.fn().mockName('Wails.listJobHistory'),
      trashInfo: vi.fn().mockName('Wails.trashInfo'),
      undoJob: vi.fn().mockName('Wails.undoJob'),
      restoreJob: vi.fn().mockName('Wails.restoreJob'),
      emptyTrash: vi.fn().mockName('Wails.emptyTrash'),
      shredTrash: vi.fn().mockName('Wails.shredTrash'),
      revealInFolder: vi.fn().mockName('Wails.revealInFolder'),
    } as unknown as MockedObject<Wails>;
    wailsSpy.listJobHistory.mockResolvedValue(historyResponse([]));
    wailsSpy.trashInfo.mockResolvedValue(trashResponse());
    wailsSpy.undoJob.mockResolvedValue({
      success: true,
      message: 'moved',
      moved: ['/tmp/out/a.webp'],
      skipped: [],
    });
    wailsSpy.restoreJob.mockResolvedValue({
      success: true,
      message: 'restored',
      moved: ['/tmp/out/a.webp'],
      skipped: [],
    });
    wailsSpy.emptyTrash.mockResolvedValue({
      success: true,
      message: 'trash emptied',
    });
    wailsSpy.shredTrash.mockResolvedValue({
      success: true,
      message: 'trash shredded',
      stats: {
        files: 1,
        bytesOverwritten: 5,
        symlinks: 0,
        directories: 1,
        failed: 0,
      },
    });
    wailsSpy.revealInFolder.mockResolvedValue({
      success: true,
      message: 'opened',
    });

    await TestBed.configureTestingModule({
      imports: [TrashHistory],
      providers: [{ provide: Wails, useValue: wailsSpy }],
    }).compileComponents();

    i18n = TestBed.inject(I18nService);
  });

  afterEach(() => {
    fixture?.destroy();
    i18n.setLocale('en');
    localStorage.removeItem(PREFERENCES_STORAGE_KEY);
  });

  it('shows empty states for an empty history and an empty trash', async () => {
    await render([]);

    expect(
      element().querySelector('.job-history-empty')?.textContent,
    ).toContain('No finished jobs yet.');
    expect(element().querySelector('.trash-empty')?.textContent).toContain(
      'The trash is empty.',
    );
    expect(element().querySelector('.trash-empty-action')).toBeNull();
  });

  it('lists jobs newest first with a resolved tool name, date, count, size and state', async () => {
    const older = historyEntry({
      jobId: 'job-older',
      toolId: 'tool.pdf.merge',
      createdAt: Date.now() - 3600000,
      outputs: [
        output({
          path: '/tmp/out/merged.pdf',
          sizeBytes: 2048,
          trashedPath: '/tmp/trash/job-older/0-merged.pdf',
          undone: true,
        }),
      ],
      undone: true,
    });
    const newer = historyEntry({
      jobId: 'job-newer',
      toolId: 'tool.image.convert',
      createdAt: Date.now() - 1000,
      outputs: [
        output({ path: '/tmp/out/a.webp', sizeBytes: 1024 }),
        output({ path: '/tmp/out/b.webp', sizeBytes: 2048 }),
      ],
    });
    await render([newer, older], 1, 2048);

    const rows = element().querySelectorAll('.job-history-row');
    expect(rows.length).toBe(2);

    const first = rows[0].textContent ?? '';
    expect(first).toContain('Image Convert');
    expect(first).toContain('2 files');
    expect(first).toContain('3 KB');
    expect(first).toContain('Done');
    expect(first).not.toContain('tool.image.convert');

    const second = rows[1].textContent ?? '';
    expect(second).toContain('PDF Merge');
    expect(second).toContain('In trash');
    expect(second).toContain('Restore');

    expect(element().querySelector('.trash-summary')?.textContent).toContain(
      '1 file · 2 KB',
    );
  });

  it('labels an organize automation move instead of calling it unknown', async () => {
    await render([
      historyEntry({
        jobId: 'auto-1',
        toolId: 'automation.organize',
        outputs: [output({ path: '/tmp/sorted/a.pdf' })],
      }),
    ]);

    const row = element().querySelector('.job-history-row');
    expect(row?.textContent).toContain('Organize files');
    expect(row?.textContent).not.toContain('Unknown tool');
    expect(row?.textContent).not.toContain('automation.organize');
  });

  it('restores an undone job and refreshes the list', async () => {
    const undone = historyEntry({
      jobId: 'job-restore',
      undone: true,
      outputs: [
        output({
          trashedPath: '/tmp/trash/job-restore/0-a.webp',
          undone: true,
        }),
      ],
    });
    await render([undone], 1, 1024);

    wailsSpy.listJobHistory.mockResolvedValue(
      historyResponse([historyEntry({ jobId: 'job-restore' })]),
    );
    wailsSpy.trashInfo.mockResolvedValue(trashResponse());

    button('.job-history-restore').click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.restoreJob).toHaveBeenCalledTimes(1);

    expect(wailsSpy.restoreJob).toHaveBeenCalledWith('job-restore');
    expect(wailsSpy.listJobHistory).toHaveBeenCalledTimes(2);
    expect(wailsSpy.trashInfo).toHaveBeenCalledTimes(2);
    expect(
      element().querySelector('.trash-history-message')?.textContent,
    ).toContain('Outputs restored.');
    expect(element().querySelector('.job-history-restore')).toBeNull();
    expect(element().querySelector('.trash-empty')).not.toBeNull();
  });

  it('surfaces a failed action in the aria-live region', async () => {
    await render([
      historyEntry({
        jobId: 'job-undo',
        outputs: [output()],
      }),
    ]);

    wailsSpy.undoJob.mockResolvedValue({
      success: false,
      message: 'job is not in history',
      moved: [],
      skipped: [],
    });

    button('.job-history-undo').click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(
      element().querySelector('.trash-history-message')?.textContent,
    ).toContain('The undo could not be completed.');
  });

  it('states the backend trash count and size before emptying and supports cancelling', async () => {
    // History reports one 1 KB output, but the trash folder really holds five
    // files: the confirmation must show the backend numbers, not the history.
    await render(
      [
        historyEntry({
          jobId: 'job-trash',
          undone: true,
          outputs: [
            output({
              trashedPath: '/tmp/trash/job-trash/0-a.webp',
              undone: true,
            }),
          ],
        }),
      ],
      5,
      5120,
    );

    button('.trash-empty-action').click();
    detectChanges(fixture);

    const dialog = element().querySelector('.trash-confirm-dialog');
    expect(dialog).not.toBeNull();
    expect(dialog?.getAttribute('aria-modal')).toBe('true');
    expect(dialog?.textContent).toContain('5 files');
    expect(dialog?.textContent).toContain('5 KB');

    button('.trash-confirm-cancel').click();
    detectChanges(fixture);

    expect(wailsSpy.emptyTrash).not.toHaveBeenCalled();
    expect(element().querySelector('.trash-confirm-dialog')).toBeNull();
  });

  it('closes the confirmation with Escape without emptying', async () => {
    await render(
      [
        historyEntry({
          jobId: 'job-escape',
          undone: true,
          outputs: [
            output({
              trashedPath: '/tmp/trash/job-escape/0-a.webp',
              undone: true,
            }),
          ],
        }),
      ],
      1,
      1024,
    );

    button('.trash-empty-action').click();
    detectChanges(fixture);

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Escape',
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);

    expect(element().querySelector('.trash-confirm-dialog')).toBeNull();
    expect(wailsSpy.emptyTrash).not.toHaveBeenCalled();
  });

  it('empties the trash from the confirmation and refreshes', async () => {
    await render(
      [
        historyEntry({
          jobId: 'job-empty',
          undone: true,
          outputs: [
            output({
              trashedPath: '/tmp/trash/job-empty/0-a.webp',
              undone: true,
            }),
          ],
        }),
      ],
      1,
      1024,
    );

    wailsSpy.listJobHistory.mockResolvedValue(
      historyResponse([
        historyEntry({
          jobId: 'job-empty',
          undone: true,
          trashEmptied: true,
          outputs: [output({ undone: true })],
        }),
      ]),
    );
    wailsSpy.trashInfo.mockResolvedValue(trashResponse());

    button('.trash-empty-action').click();
    detectChanges(fixture);
    button('.trash-confirm-submit').click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.emptyTrash).toHaveBeenCalledTimes(1);
    expect(wailsSpy.listJobHistory).toHaveBeenCalledTimes(2);
    expect(
      element().querySelector('.trash-history-message')?.textContent,
    ).toContain('Trash emptied.');
    expect(element().querySelector('.job-history-row')?.textContent).toContain(
      'Trash emptied',
    );
  });

  it('opens a distinct secure shred confirmation and supports cancelling', async () => {
    await render(
      [
        historyEntry({
          jobId: 'job-shred',
          undone: true,
          outputs: [
            output({
              trashedPath: '/tmp/trash/job-shred/0-a.webp',
              undone: true,
            }),
          ],
        }),
      ],
      5,
      5120,
    );

    button('.trash-shred-action').click();
    detectChanges(fixture);

    const dialog = element().querySelector('.trash-shred-dialog');
    expect(dialog).not.toBeNull();
    expect(dialog?.getAttribute('aria-modal')).toBe('true');
    expect(dialog?.textContent).toContain('Securely empty the trash?');
    expect(dialog?.textContent).toContain('5 files');
    expect(dialog?.textContent).toContain('5 KB');
    expect(dialog?.textContent).toContain('SSDs with TRIM');
    expect(element().querySelector('.trash-confirm-dialog')).toBeNull();
    expect(wailsSpy.emptyTrash).not.toHaveBeenCalled();
    expect(wailsSpy.shredTrash).not.toHaveBeenCalled();

    button('.trash-shred-cancel').click();
    detectChanges(fixture);

    expect(element().querySelector('.trash-shred-dialog')).toBeNull();
    expect(wailsSpy.shredTrash).not.toHaveBeenCalled();
  });

  it('closes the secure shred confirmation with Escape without shredding', async () => {
    await render(
      [
        historyEntry({
          jobId: 'job-shred-escape',
          undone: true,
          outputs: [
            output({
              trashedPath: '/tmp/trash/job-shred-escape/0-a.webp',
              undone: true,
            }),
          ],
        }),
      ],
      1,
      1024,
    );

    button('.trash-shred-action').click();
    detectChanges(fixture);

    document.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: 'Escape',
        bubbles: true,
        cancelable: true,
      }),
    );
    detectChanges(fixture);

    expect(element().querySelector('.trash-shred-dialog')).toBeNull();
    expect(wailsSpy.shredTrash).not.toHaveBeenCalled();
  });

  it('securely empties the trash from the confirmation and refreshes', async () => {
    await render(
      [
        historyEntry({
          jobId: 'job-shred-submit',
          undone: true,
          outputs: [
            output({
              trashedPath: '/tmp/trash/job-shred-submit/0-a.webp',
              undone: true,
            }),
          ],
        }),
      ],
      1,
      1024,
    );

    wailsSpy.listJobHistory.mockResolvedValue(
      historyResponse([
        historyEntry({
          jobId: 'job-shred-submit',
          undone: true,
          trashEmptied: true,
          outputs: [output({ undone: true })],
        }),
      ]),
    );
    wailsSpy.trashInfo.mockResolvedValue(trashResponse());

    button('.trash-shred-action').click();
    detectChanges(fixture);
    button('.trash-shred-submit').click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.shredTrash).toHaveBeenCalledTimes(1);
    expect(wailsSpy.emptyTrash).not.toHaveBeenCalled();
    expect(wailsSpy.listJobHistory).toHaveBeenCalledTimes(2);
    expect(
      element().querySelector('.trash-history-message')?.textContent,
    ).toContain('Trash overwritten and emptied.');
  });

  it('reports a failed secure shred and keeps the panel usable', async () => {
    await render(
      [
        historyEntry({
          jobId: 'job-shred-fail',
          undone: true,
          outputs: [
            output({
              trashedPath: '/tmp/trash/job-shred-fail/0-a.webp',
              undone: true,
            }),
          ],
        }),
      ],
      1,
      1024,
    );
    wailsSpy.shredTrash.mockResolvedValue({
      success: false,
      message: 'shred failed',
      stats: {
        files: 0,
        bytesOverwritten: 0,
        symlinks: 0,
        directories: 0,
        failed: 1,
      },
    });

    button('.trash-shred-action').click();
    detectChanges(fixture);
    button('.trash-shred-submit').click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(
      element().querySelector('.trash-history-message')?.textContent,
    ).toContain('The trash could not be securely emptied.');
  });

  it('renders a distinct error state for a rejected history load and retries', async () => {
    wailsSpy.listJobHistory.mockRejectedValue(new Error('ipc down'));
    wailsSpy.trashInfo.mockResolvedValue(trashResponse());

    fixture = TestBed.createComponent(TrashHistory);
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(
      element().querySelector('.job-history-error')?.textContent,
    ).toContain('Job history could not be loaded.');
    expect(element().querySelector('.job-history-empty')).toBeNull();
    expect(element().querySelector('.job-history-loading')).toBeNull();

    const calls = vi.mocked(wailsSpy.listJobHistory).mock.calls.length;
    wailsSpy.listJobHistory.mockResolvedValue(historyResponse([]));

    button('.job-history-retry').click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(vi.mocked(wailsSpy.listJobHistory).mock.calls.length).toBe(
      calls + 1,
    );
    expect(element().querySelector('.job-history-error')).toBeNull();
    expect(element().querySelector('.job-history-empty')).not.toBeNull();
  });

  it('labels library cleanup entries and offers restore for removed folders', async () => {
    await render([
      historyEntry({
        jobId: 'cleanup_1',
        toolId: 'library.cleanup',
        undone: true,
        outputs: [
          output({
            path: '/tmp/library/empty-folder',
            kind: 'directory',
            sizeBytes: 0,
            modifiedAt: 0,
            undone: true,
          }),
        ],
      }),
    ]);

    const row = element().querySelector('.job-history-row');
    expect(row?.textContent).toContain('Library cleanup');
    const restore = button('.job-history-restore');
    expect(restore).toBeTruthy();

    restore.click();
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(wailsSpy.restoreJob).toHaveBeenCalledWith('cleanup_1');
  });

  it('shows a trash read error instead of a false empty trash', async () => {
    wailsSpy.listJobHistory.mockResolvedValue(historyResponse([]));
    wailsSpy.trashInfo.mockRejectedValue(new Error('ipc down'));

    fixture = TestBed.createComponent(TrashHistory);
    detectChanges(fixture);
    await vi.advanceTimersByTimeAsync(0);
    detectChanges(fixture);

    expect(element().querySelector('.trash-error')?.textContent).toContain(
      'Trash contents could not be read.',
    );
    expect(element().querySelector('.trash-empty')).toBeNull();
    expect(element().querySelector('.trash-empty-action')).toBeNull();
  });
});
