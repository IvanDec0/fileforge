import { beforeEach, describe, expect, it, vi } from 'vitest';
import { provideZonelessChangeDetection } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { Wails } from './wails';
import { WailsIpc } from './wails-ipc';

describe('Wails', () => {
  let service: Wails;
  let ipc: WailsIpc;

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideZonelessChangeDetection()],
    });
    service = TestBed.inject(Wails);
    ipc = TestBed.inject(WailsIpc);
  });

  it('should be created', () => {
    expect(service).toBeTruthy();
  });

  it('should return safe fallback when listTools fails', async () => {
    vi.spyOn(ipc, 'listTools').mockRejectedValue(new Error('ipc unavailable'));

    const result = await service.listTools();

    expect(result.success).toBe(false);
    expect(result.tools).toEqual([]);
    expect(result.message).toContain('ipc unavailable');
  });

  it('should return canonical coded fallback when runJob fails', async () => {
    vi.spyOn(ipc, 'runJob').mockRejectedValue(new Error('timeout'));

    const result = await service.runJob({
      toolId: 'tool.pdf.merge',
      mode: 'single',
      inputPaths: ['/tmp/input-a.pdf', '/tmp/input-b.pdf'],
      outputDir: '/tmp',
      options: { outputPath: '/tmp/out.pdf' },
    });

    expect(result.success).toBe(false);
    expect(result.status).toBe('failed');
    expect(result.message).toContain('timeout');
    expect(result.error?.code).toBe('EXEC_IO_TRANSIENT');
    expect(result.error?.detail_code).toBe('IPC_RUN_FAILED');
  });

  it('should return canonical coded fallback when getPdfPreviewSource fails', async () => {
    vi.spyOn(ipc, 'getPdfPreviewSource').mockRejectedValue(
      new Error('ipc down'),
    );

    const result = await service.getPdfPreviewSource('/tmp/in.pdf');

    expect(result.success).toBe(false);
    expect(result.error?.code).toBe('EXEC_IO_TRANSIENT');
    expect(result.error?.detail_code).toBe('PDF_PREVIEW_READ_FAILED');
    expect(result.error?.message).toContain('ipc down');
  });

  it('should return safe fallbacks when cleanup IPC calls fail', async () => {
    vi.spyOn(ipc, 'planCleanup').mockRejectedValue(new Error('ipc down'));
    vi.spyOn(ipc, 'executeCleanup').mockRejectedValue(new Error('ipc down'));

    const plan = await service.planCleanup({
      scanId: 'scan_1',
      selectedPaths: ['/tmp/a.bin'],
    });
    expect(plan.success).toBe(false);
    expect(plan.code).toBe('unavailable');
    expect(plan.items).toEqual([]);
    expect(plan.warnings).toEqual([]);

    const executed = await service.executeCleanup({
      scanId: 'scan_1',
      selectedPaths: ['/tmp/a.bin'],
    });
    expect(executed.success).toBe(false);
    expect(executed.code).toBe('unavailable');
    expect(executed.trashed).toEqual([]);
    expect(executed.skipped).toEqual([]);
    expect(executed.historyEntryId).toBeUndefined();
  });

  it('should return safe fallbacks for the plan and inspect calls', async () => {
    vi.spyOn(ipc, 'planJob').mockRejectedValue(new Error('ipc down'));
    vi.spyOn(ipc, 'inspectFiles').mockRejectedValue(new Error('ipc down'));
    vi.spyOn(ipc, 'openPath').mockRejectedValue(new Error('ipc down'));
    vi.spyOn(ipc, 'revealInFolder').mockRejectedValue(new Error('ipc down'));

    const plan = await service.planJob({
      toolId: 'tool.image.convert',
      mode: 'batch',
      inputPaths: ['/tmp/a.png'],
      outputDir: '',
      options: {},
    });
    expect(plan.success).toBe(false);
    expect(plan.outputs).toEqual([]);
    expect(plan.error?.detail_code).toBe('IPC_PLAN_FAILED');

    const inspect = await service.inspectFiles(['/tmp/a.png']);
    expect(inspect.success).toBe(false);
    expect(inspect.files).toEqual([]);

    const opened = await service.openPath('/tmp/a.png');
    expect(opened.success).toBe(false);
    expect(opened.message).toContain('ipc down');

    const revealed = await service.revealInFolder('/tmp/a.png');
    expect(revealed.success).toBe(false);
    expect(revealed.message).toContain('ipc down');
  });

  it('registers a media path and falls back safely when IPC fails', async () => {
    const call = vi.spyOn(ipc, 'registerMediaPath').mockResolvedValue({
      success: true,
      url: '/media/abc',
      message: 'ok',
    });

    const registered = await service.registerMediaPath('/tmp/a.mp4');
    expect(registered.success).toBe(true);
    expect(registered.url).toBe('/media/abc');
    expect(call).toHaveBeenCalledWith('/tmp/a.mp4');

    call.mockRejectedValue(new Error('ipc down'));
    const failed = await service.registerMediaPath('/tmp/a.mp4');
    expect(failed.success).toBe(false);
    expect(failed.url).toBe('');
    expect(failed.message).toContain('ipc down');
  });

  it('normalizes a probed link and falls back safely when IPC fails', async () => {
    const call = vi.spyOn(ipc, 'probeDownloadLink').mockResolvedValue({
      success: true,
      message: 'ok',
      url: 'https://example.test/watch',
      id: 'abc',
      title: 'Fixture',
      uploader: 'Uploader',
      thumbnailUrl: '',
      durationSeconds: 10,
      isPlaylist: false,
      entries: [],
      video: [],
      audio: [],
    });

    const probed = await service.probeDownloadLink(
      'https://example.test/watch',
    );
    expect(probed.success).toBe(true);
    expect(probed.id).toBe('abc');
    expect(probed.entries).toEqual([]);
    expect(probed.video).toEqual([]);
    expect(probed.audio).toEqual([]);
    expect(call).toHaveBeenCalledWith('https://example.test/watch');

    call.mockRejectedValue(new Error('ipc down'));
    const failed = await service.probeDownloadLink(
      'https://example.test/watch',
    );
    expect(failed.success).toBe(false);
    expect(failed.title).toBe('');
    expect(failed.message).toContain('ipc down');
  });

  it('forwards the sync editor calls and falls back safely when IPC fails', async () => {
    const peaks = vi.spyOn(ipc, 'analyzeMediaPeaks').mockResolvedValue({
      success: true,
      message: 'ok',
      durationSeconds: 10,
      startSeconds: 0,
      spanSeconds: 10,
      hasAudio: true,
      min: null,
      max: null,
    });
    const probe = vi.spyOn(ipc, 'probeMedia').mockResolvedValue({
      success: true,
      message: 'ok',
      path: '/tmp/a.mp4',
      durationSeconds: 10,
      width: 1920,
      height: 1080,
      videoCodec: 'h264',
      audioCodec: 'aac',
      frameRate: 30,
      hasVideo: true,
      hasAudio: true,
    });
    const detect = vi.spyOn(ipc, 'detectMediaSync').mockResolvedValue({
      success: true,
      message: 'ok',
      offsetSeconds: 2,
      confidence: 0.9,
      driftPpm: null,
      windows: null,
      notes: null,
      referenceDurationSeconds: 10,
      sourceDurationSeconds: 8,
    });
    const preview = vi.spyOn(ipc, 'renderSyncPreview').mockResolvedValue({
      success: true,
      url: '/media/abc',
      message: 'ok',
    });

    const peaksResult = await service.analyzeMediaPeaks({
      path: '/tmp/a.mp4',
      startSeconds: 0,
      spanSeconds: 10,
      buckets: 128,
    });
    expect(peaksResult.min).toEqual([]);
    expect(peaksResult.max).toEqual([]);
    expect(peaks).toHaveBeenCalledTimes(1);

    const probeResult = await service.probeMedia('/tmp/a.mp4');
    expect(probeResult.hasVideo).toBe(true);
    expect(probeResult.frameRate).toBe(30);

    const detectResult = await service.detectMediaSync({
      referencePath: '/tmp/a.mp4',
      sourcePath: '/tmp/a.wav',
      maxOffsetSeconds: 0,
      windowSeconds: 10,
    });
    expect(detectResult.windows).toEqual([]);
    expect(detectResult.notes).toEqual([]);

    const previewResult = await service.renderSyncPreview({
      videoPath: '/tmp/a.mp4',
      startSeconds: 0,
      spanSeconds: 5,
      mode: 'replace',
      sourcePath: '/tmp/a.wav',
      offsetSeconds: 2,
      sourceStartSeconds: 0,
      originalAudio: 'remove',
      originalGainDb: -18,
      sourceGainDb: 0,
      segments: [],
      audioBitrateKbps: 256,
      durationSeconds: 10,
    });
    expect(previewResult.url).toBe('/media/abc');

    peaks.mockRejectedValue(new Error('ipc down'));
    probe.mockRejectedValue(new Error('ipc down'));
    detect.mockRejectedValue(new Error('ipc down'));
    preview.mockRejectedValue(new Error('ipc down'));

    const failedPeaks = await service.analyzeMediaPeaks({
      path: '/tmp/a.mp4',
      startSeconds: 0,
      spanSeconds: 10,
      buckets: 128,
    });
    expect(failedPeaks.success).toBe(false);
    expect(failedPeaks.message).toContain('ipc down');

    const failedProbe = await service.probeMedia('/tmp/a.mp4');
    expect(failedProbe.success).toBe(false);
    expect(failedProbe.path).toBe('/tmp/a.mp4');

    const failedDetect = await service.detectMediaSync({
      referencePath: '/tmp/a.mp4',
      sourcePath: '/tmp/a.wav',
      maxOffsetSeconds: 0,
      windowSeconds: 10,
    });
    expect(failedDetect.success).toBe(false);
    expect(failedDetect.driftPpm).toBeNull();

    const failedPreview = await service.renderSyncPreview({
      videoPath: '/tmp/a.mp4',
      startSeconds: 0,
      spanSeconds: 5,
      mode: 'replace',
      sourcePath: '',
      offsetSeconds: 0,
      sourceStartSeconds: 0,
      originalAudio: 'remove',
      originalGainDb: -18,
      sourceGainDb: 0,
      segments: [],
      audioBitrateKbps: 256,
      durationSeconds: 10,
    });
    expect(failedPreview.success).toBe(false);
    expect(failedPreview.message).toContain('ipc down');
  });

  it('forwards the document calls and falls back safely when IPC fails', async () => {
    const open = vi.spyOn(ipc, 'openDocument').mockResolvedValue({
      success: true,
      canceled: false,
      message: 'ok',
      path: '/tmp/doc.ffdoc',
      content: '{}',
      warnings: [],
    });
    const importMarkdown = vi
      .spyOn(ipc, 'importMarkdownDocument')
      .mockResolvedValue({
        success: true,
        canceled: false,
        message: 'ok',
        path: '/tmp/notes.md',
        content: '{}',
        warnings: ['Remote image dropped.'],
      });
    const importDOCX = vi.spyOn(ipc, 'importDOCXDocument').mockResolvedValue({
      success: true,
      canceled: false,
      message: 'ok',
      path: '/tmp/doc.docx',
      content: '{}',
      warnings: [],
    });
    const save = vi.spyOn(ipc, 'saveDocument').mockResolvedValue({
      success: true,
      canceled: false,
      message: 'ok',
      path: '/tmp/doc.ffdoc',
    });
    const exportDocument = vi.spyOn(ipc, 'exportDocument').mockResolvedValue({
      success: true,
      canceled: false,
      message: 'ok',
      path: '/tmp/doc.pdf',
      assetsDir: '',
    });
    const pick = vi.spyOn(ipc, 'pickDocumentImage').mockResolvedValue({
      success: true,
      canceled: false,
      message: 'ok',
      dataUrl: 'data:image/png;base64,AAAA',
      name: 'chart.png',
      mimeType: 'image/png',
      width: 2,
      height: 2,
      sizeBytes: 4,
    });

    expect((await service.openDocument()).path).toBe('/tmp/doc.ffdoc');
    expect((await service.importMarkdownDocument()).warnings).toEqual([
      'Remote image dropped.',
    ]);
    expect((await service.importDOCXDocument()).path).toBe('/tmp/doc.docx');
    expect(
      (
        await service.saveDocument({
          content: '{}',
          path: '/tmp/doc.ffdoc',
        })
      ).path,
    ).toBe('/tmp/doc.ffdoc');
    expect(
      (
        await service.exportDocument({
          content: '{}',
          format: 'pdf',
          outputPath: '/tmp/doc.pdf',
          title: 'Doc',
        })
      ).path,
    ).toBe('/tmp/doc.pdf');
    expect((await service.pickDocumentImage()).width).toBe(2);

    open.mockRejectedValue(new Error('ipc down'));
    importMarkdown.mockRejectedValue(new Error('ipc down'));
    importDOCX.mockRejectedValue(new Error('ipc down'));
    save.mockRejectedValue(new Error('ipc down'));
    exportDocument.mockRejectedValue(new Error('ipc down'));
    pick.mockRejectedValue(new Error('ipc down'));

    const failedOpen = await service.openDocument();
    expect(failedOpen.success).toBe(false);
    expect(failedOpen.content).toBe('');
    expect(failedOpen.message).toContain('ipc down');

    const failedImportMarkdown = await service.importMarkdownDocument();
    expect(failedImportMarkdown.success).toBe(false);
    expect(failedImportMarkdown.warnings).toEqual([]);
    expect(failedImportMarkdown.message).toContain('ipc down');

    const failedImportDOCX = await service.importDOCXDocument();
    expect(failedImportDOCX.success).toBe(false);
    expect(failedImportDOCX.content).toBe('');
    expect(failedImportDOCX.message).toContain('ipc down');

    const failedSave = await service.saveDocument({ content: '{}', path: '' });
    expect(failedSave.success).toBe(false);
    expect(failedSave.path).toBe('');

    const failedExport = await service.exportDocument({
      content: '{}',
      format: 'md',
      outputPath: '',
      title: 'Doc',
    });
    expect(failedExport.success).toBe(false);
    expect(failedExport.assetsDir).toBe('');

    const failedPick = await service.pickDocumentImage();
    expect(failedPick.success).toBe(false);
    expect(failedPick.dataUrl).toBe('');
  });

  it('returns a data URL thumbnail when the preview succeeds', async () => {
    vi.spyOn(service, 'StartPreview').mockResolvedValue({
      success: true,
      jobID: 'preview-1',
    });
    vi.spyOn(service, 'GetPreviewStatus').mockResolvedValue({
      status: 'succeeded',
    });
    vi.spyOn(service, 'GetPreview').mockResolvedValue({
      success: true,
      data: 'YWJj',
      contentType: 'image/webp',
    });

    const thumbnail = await service.getThumbnail('/tmp/a.png', 64);

    expect(thumbnail).toBe('data:image/webp;base64,YWJj');
  });

  it('returns null and caches failed thumbnail previews', async () => {
    const start = vi
      .spyOn(service, 'StartPreview')
      .mockResolvedValue({ success: false });

    expect(await service.getThumbnail('/tmp/a.png')).toBeNull();
    expect(await service.getThumbnail('/tmp/a.png')).toBeNull();

    expect(start).toHaveBeenCalledTimes(1);
  });

  it('returns a safe fallback when the update status cannot be read', async () => {
    vi.spyOn(ipc, 'getUpdateStatus').mockRejectedValue(new Error('ipc down'));

    const status = await service.getUpdateStatus();

    expect(status.success).toBe(false);
    expect(status.state).toBe('error');
    expect(status.updatesEnabled).toBe(false);
    // The panel renders a translated error; no English IPC detail leaks in.
    expect(status.message).toBe('');
  });

  it('forwards every update action to the generated bindings', async () => {
    const check = vi.spyOn(ipc, 'checkForUpdates').mockResolvedValue({
      success: true,
      message: '',
      state: 'available',
      currentVersion: '1.2.0',
      updatesEnabled: true,
      updateAvailable: true,
      consentGranted: false,
    });
    const download = vi.spyOn(ipc, 'downloadUpdate').mockResolvedValue({
      success: true,
      message: '',
      state: 'downloading',
      currentVersion: '1.2.0',
      updatesEnabled: true,
      updateAvailable: true,
      consentGranted: false,
    });
    const consent = vi.spyOn(ipc, 'grantInstallConsent').mockResolvedValue({
      success: true,
      message: '',
      state: 'ready',
      currentVersion: '1.2.0',
      updatesEnabled: true,
      updateAvailable: true,
      consentGranted: true,
    });
    const install = vi.spyOn(ipc, 'installUpdate').mockResolvedValue({
      success: true,
      message: '',
      state: 'installing',
      currentVersion: '1.2.0',
      updatesEnabled: true,
      updateAvailable: true,
      consentGranted: false,
    });

    expect((await service.checkForUpdates()).state).toBe('available');
    expect((await service.downloadUpdate()).state).toBe('downloading');
    expect((await service.grantInstallConsent()).consentGranted).toBe(true);
    expect((await service.installUpdate()).state).toBe('installing');

    expect(check).toHaveBeenCalledTimes(1);
    expect(download).toHaveBeenCalledTimes(1);
    expect(consent).toHaveBeenCalledTimes(1);
    expect(install).toHaveBeenCalledTimes(1);
  });

  it('normalizes disk usage children and falls back when IPC fails', async () => {
    const call = vi.spyOn(ipc, 'getDiskUsageChildren').mockResolvedValue({
      success: true,
      message: 'children listed',
      path: '/tmp/lib',
      children: [
        {
          path: '/tmp/lib/a.txt',
          name: 'a.txt',
          kind: 'file',
          sizeBytes: 12,
          fileCount: 1,
        },
      ],
    });

    const children = await service.getDiskUsageChildren('scan_1', '/tmp/lib');
    expect(call).toHaveBeenCalledWith('scan_1', '/tmp/lib');
    expect(children.success).toBe(true);
    expect(children.children).toHaveLength(1);
    expect(children.children[0].name).toBe('a.txt');

    call.mockRejectedValue(new Error('ipc down'));
    const failed = await service.getDiskUsageChildren('scan_1', '/tmp/lib');
    expect(failed.success).toBe(false);
    expect(failed.code).toBe('unavailable');
    expect(failed.children).toEqual([]);
    expect(failed.message).toContain('ipc down');
  });

  it('normalizes disk usage payloads in scan snapshots', async () => {
    vi.spyOn(ipc, 'getDuplicateScan').mockResolvedValue({
      success: true,
      message: 'scan found',
      found: true,
      scan: {
        scanId: 'scan_1',
        kind: 'duplicates',
        mode: 'diskUsage',
        success: true,
        message: 'Measured 1 file using 12 B',
        status: 'success',
        progress: { current: 1, total: 1, stage: 'done', message: '' },
        groups: [],
        similarGroups: [],
        bigFiles: [],
        folderRollup: [],
        brokenFiles: [],
        emptyFiles: [],
        emptyFolders: [],
        temporaryFiles: [],
        invalidSymlinks: [],
        badExtensions: [],
        diskUsage: {
          root: {
            path: '/tmp/lib',
            name: 'lib',
            kind: 'directory',
            sizeBytes: 12,
            fileCount: 1,
            childCount: 1,
            children: [
              {
                path: '/tmp/lib/a.txt',
                name: 'a.txt',
                kind: 'file',
                sizeBytes: 12,
                fileCount: 1,
              },
            ],
          },
          totalBytes: 12,
          totalFiles: 1,
          totalFolders: 1,
          maxNodes: 200000,
          maxChildren: 100,
        },
        totals: {
          filesScanned: 1,
          filesHashed: 0,
          filesProbed: 0,
          groups: 0,
          wastedBytes: 0,
          bytesScanned: 12,
          bytesHashed: 0,
          comparisons: 0,
          foldersScanned: 1,
        },
        warnings: [],
        startedAt: 1,
        endedAt: 2,
      },
    });

    const response = await service.getDuplicateScan('scan_1');
    expect(response.scan?.diskUsage?.root.children).toHaveLength(1);
    expect(response.scan?.diskUsage?.root.children?.[0].name).toBe('a.txt');
  });
});
