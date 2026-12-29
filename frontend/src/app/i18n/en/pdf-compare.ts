/**
 * PDF compare page: two-input text and visual comparison with a JSON report.
 */
export const pdfCompareEn = {
  'pdfCompare.page.eyebrow': 'PDF · Compare',
  'pdfCompare.page.titleLead': 'Compare',
  'pdfCompare.page.titleTail': 'PDFs',
  'pdfCompare.page.sub':
    'Compare an original and a revised PDF page by page with a text line diff, visual pixel metrics and highlighted diff images. Everything runs on this machine.',
  'pdfCompare.page.localBadge': 'Local only',

  'pdfCompare.intake.title': 'PDFs',
  'pdfCompare.intake.sub':
    'Add exactly two PDFs: the original first and the revised second.',
  'pdfCompare.intake.dropTitle': 'Drop PDFs here',
  'pdfCompare.intake.dropHint': 'Two PDF files: original, then revised',
  'pdfCompare.intake.dropAria': 'Drop or choose two PDFs to compare',
  'pdfCompare.intake.actionsAria': 'PDF selection actions',
  'pdfCompare.intake.choose': 'Choose PDFs',
  'pdfCompare.intake.clear': 'Clear',
  'pdfCompare.intake.orderHint':
    'The first PDF is the original (base); the second is the revised copy. Drag or use the arrows to swap them.',
  'pdfCompare.role.original': 'Original',
  'pdfCompare.role.revised': 'Revised',
  'pdfCompare.notice.rejectedOne':
    "{name} wasn't added because it isn't a PDF.",
  'pdfCompare.notice.rejectedMany':
    "{names} weren't added because they aren't PDFs.",
  'pdfCompare.notice.duplicateOne': '{name} is already in the queue.',
  'pdfCompare.notice.duplicateMany': '{count} PDFs are already in the queue.',

  'pdfCompare.output.title': 'Comparison',
  'pdfCompare.output.sub':
    'Choose the comparison mode and options, then check where the report folder will go.',
  'pdfCompare.output.useOriginalFolder': "Use original PDF's folder",
  'pdfCompare.destination.default': 'Next to the original PDF',
  'pdfCompare.mode.label': 'Mode',
  'pdfCompare.mode.text': 'Text',
  'pdfCompare.mode.visual': 'Visual',
  'pdfCompare.mode.both': 'Text + visual',
  'pdfCompare.mode.help.text':
    'Extract page text with pdftotext -layout and diff lines; no rendering.',
  'pdfCompare.mode.help.visual':
    'Render pages with pdftoppm and compare pixels with go-vips; no text extraction.',
  'pdfCompare.mode.help.both':
    'Run both the text line diff and the visual pixel comparison.',
  'pdfCompare.field.dpi': 'Visual DPI',
  'pdfCompare.field.dpiHelp':
    'Rendering resolution for visual comparison (72–200 DPI). Default: 120.',
  'pdfCompare.field.threshold': 'Pixel threshold',
  'pdfCompare.field.thresholdHelp':
    'Per-channel difference ignored by the visual diff (0–255). Default: 24.',
  'pdfCompare.field.ignoreWhitespace': 'Ignore whitespace differences',
  'pdfCompare.field.ignoreWhitespaceHelp':
    'Collapse runs of whitespace and trim line ends before comparing text lines.',
  'pdfCompare.error.dpi':
    'Visual DPI must be a whole number between 72 and 200.',
  'pdfCompare.error.threshold':
    'Pixel threshold must be a whole number between 0 and 255.',
  'pdfCompare.note.policy':
    'Pages are matched by page number. Different page sizes are padded with white at the top-left before pixel comparison; extra pages are reported as added or removed. Diff PNGs are written only for pages with changed pixels.',
  'pdfCompare.badge.mode.text': 'Text diff',
  'pdfCompare.badge.mode.visual': 'Visual diff',
  'pdfCompare.badge.mode.both': 'Text + visual',
  'pdfCompare.action.idle': 'Compare PDFs',
  'pdfCompare.action.compare': 'Compare PDFs',
  'pdfCompare.action.busy': 'Comparing…',
  'pdfCompare.action.cancel': 'Cancel',
  'pdfCompare.helper.addTwo': 'Add the original PDF and the revised PDF.',
  'pdfCompare.helper.addOneMore': 'Add the revised PDF to compare.',
  'pdfCompare.helper.tooMany':
    'Remove extra PDFs: comparison takes exactly two.',
  'pdfCompare.progress.aria': 'PDF comparison progress',
  'pdfCompare.status.waiting': 'Waiting to start',
  'pdfCompare.error.start': 'The comparison could not start.',
  'pdfCompare.error.plan': 'The comparison could not be planned.',
  'pdfCompare.error.cancel': 'The job could not be cancelled.',
  'pdfCompare.error.openFile': 'The file could not be opened.',
  'pdfCompare.error.openFolder': 'The folder could not be opened.',
  'pdfCompare.error.status': 'The job status could not be read.',
  'pdfCompare.error.inspect': 'File sizes could not be read.',

  'pdfCompare.results.title': 'Comparison report',
  'pdfCompare.results.sub':
    'Per-page text hunks and visual metrics from the generated report.json.',
  'pdfCompare.results.meta': '{mode} · {dpi} DPI · pages {pages}',
  'pdfCompare.results.originalFallback': 'Original PDF',
  'pdfCompare.results.revisedFallback': 'Revised PDF',
  'pdfCompare.results.verdict.identical': 'Identical',
  'pdfCompare.results.verdict.different': 'Differences found',
  'pdfCompare.results.reportPath': 'Report: {path}',
  'pdfCompare.results.summary.compared': '{count} compared',
  'pdfCompare.results.summary.added': '{count} added',
  'pdfCompare.results.summary.removed': '{count} removed',
  'pdfCompare.results.summary.textChanged': '{count} text pages',
  'pdfCompare.results.summary.visualChanged': '{count} visual pages',
  'pdfCompare.results.summary.sizeMismatch': '{count} size mismatches',
  'pdfCompare.results.summary.diffImages': '{count} diff images',
  'pdfCompare.results.warnings': 'Warnings',

  'pdfCompare.page.title': 'Page {page}',
  'pdfCompare.page.status.identical': 'Identical',
  'pdfCompare.page.status.changed': 'Changed',
  'pdfCompare.page.status.added': 'Added in revised',
  'pdfCompare.page.status.removed': 'Removed from original',
  'pdfCompare.page.unchangedNote': 'No text or visual differences.',
  'pdfCompare.page.addedNote':
    'This page exists only in the revised PDF; it was not compared.',
  'pdfCompare.page.removedNote':
    'This page exists only in the original PDF; it was not compared.',
  'pdfCompare.page.textTitle': 'Text diff',
  'pdfCompare.page.visualTitle': 'Visual diff',
  'pdfCompare.page.textLines':
    '{base} original lines · {revised} revised lines',
  'pdfCompare.page.truncated':
    'The report stored only part of this diff because it exceeded the size caps.',
  'pdfCompare.page.warnings': 'Page warnings',

  'pdfCompare.hunk.kind.added': 'Added',
  'pdfCompare.hunk.kind.removed': 'Removed',
  'pdfCompare.hunk.kind.changed': 'Changed',
  'pdfCompare.hunk.range.revised': 'Revised {range}',
  'pdfCompare.hunk.range.original': 'Original {range}',
  'pdfCompare.hunk.range.both': 'Original {original} · Revised {revised}',
  'pdfCompare.hunk.originalColumn': 'Original',
  'pdfCompare.hunk.revisedColumn': 'Revised',

  'pdfCompare.metrics.mae': 'MAE',
  'pdfCompare.metrics.rmse': 'RMSE',
  'pdfCompare.metrics.psnr': 'PSNR',
  'pdfCompare.metrics.ssim': 'SSIM',
  'pdfCompare.metrics.diffPixels': 'Diff pixels',
  'pdfCompare.metrics.diffRatio': 'Diff ratio',
  'pdfCompare.metrics.bounds': 'Diff bounds',
  'pdfCompare.metrics.boundsValue': 'x {x}, y {y}, {width}×{height} px',
  'pdfCompare.metrics.infinite': '∞ (identical)',
  'pdfCompare.metrics.sizeMismatch':
    'Page sizes differ: original {baseWidth}×{baseHeight} px, revised {revisedWidth}×{revisedHeight} px; compared on a {width}×{height} px white canvas.',
  'pdfCompare.metrics.diffImage': 'Diff image: {path}',
} as const;
