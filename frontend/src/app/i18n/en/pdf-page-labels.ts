/**
 * PDF page labels page: set or clear viewer page numbering with a range builder.
 */
export const pdfPageLabelsEn = {
  'pdfPageLabels.page.eyebrow': 'PDF · Page labels',
  'pdfPageLabels.page.titleLead': 'Label',
  'pdfPageLabels.page.titleTail': 'PDF pages',
  'pdfPageLabels.page.sub':
    'Set or clear the page numbers PDF viewers display: roman, alpha or decimal styles, prefixes and starting numbers. The PDF is copied; content and bookmarks are unchanged.',
  'pdfPageLabels.page.localBadge': 'Local only',

  'pdfPageLabels.intake.title': 'PDF',
  'pdfPageLabels.intake.sub':
    'Add one PDF. Each run writes a collision-safe <name>_labels.pdf copy.',
  'pdfPageLabels.intake.dropTitle': 'Drop a PDF here',
  'pdfPageLabels.intake.dropHint': 'One PDF file',
  'pdfPageLabels.intake.dropAria': 'Drop or choose a PDF to label',
  'pdfPageLabels.intake.actionsAria': 'PDF selection actions',
  'pdfPageLabels.intake.choose': 'Choose PDF',
  'pdfPageLabels.intake.clear': 'Clear',
  'pdfPageLabels.notice.rejectedOne':
    "{name} wasn't added because it isn't a PDF.",
  'pdfPageLabels.notice.rejectedMany':
    "{names} weren't added because they aren't PDFs.",
  'pdfPageLabels.notice.duplicateOne': '{name} is already in the queue.',
  'pdfPageLabels.notice.duplicateMany': '{count} PDFs are already in the queue.',

  'pdfPageLabels.output.title': 'Page labels',
  'pdfPageLabels.output.sub':
    'Choose set or clear, then check where the labeled copy will go.',
  'pdfPageLabels.output.useOriginalFolder': "Use original PDF's folder",
  'pdfPageLabels.destination.default': 'Next to the original PDF',
  'pdfPageLabels.mode.label': 'Mode',
  'pdfPageLabels.mode.set': 'Set labels',
  'pdfPageLabels.mode.clear': 'Clear labels',
  'pdfPageLabels.mode.help.set':
    'Writes a new labels range tree. Ranges start at a 1-based page and run until the next range or the end of the document.',
  'pdfPageLabels.mode.help.clear':
    'Removes the catalog page labels so viewers fall back to plain page numbers.',
  'pdfPageLabels.badge.set': 'Set · {count} range(s)',
  'pdfPageLabels.badge.clear': 'Clear labels',
  'pdfPageLabels.rows.title': 'Label ranges',
  'pdfPageLabels.rows.sub':
    'Each range covers from its start page to the next range. Start pages must be unique and ascending.',
  'pdfPageLabels.rows.empty': 'Add at least one range.',
  'pdfPageLabels.rows.count': '{count} range(s)',
  'pdfPageLabels.rows.add': 'Add range',
  'pdfPageLabels.rows.remove': 'Remove range',
  'pdfPageLabels.rows.removeAria': 'Remove range {index}',
  'pdfPageLabels.rows.startPage': 'Start page',
  'pdfPageLabels.rows.style': 'Style',
  'pdfPageLabels.rows.prefix': 'Prefix',
  'pdfPageLabels.rows.startNumber': 'Start number',
  'pdfPageLabels.rows.startPagePlaceholder': '1',
  'pdfPageLabels.rows.prefixPlaceholder': 'Page ',
  'pdfPageLabels.rows.startNumberPlaceholder': '1',
  'pdfPageLabels.rows.defaultPrefix': '—',

  'pdfPageLabels.style.label': 'Style',
  'pdfPageLabels.style.empty': 'Prefix only',
  'pdfPageLabels.style.D': '1, 2, 3 (decimal)',
  'pdfPageLabels.style.R': 'I, II, III (roman upper)',
  'pdfPageLabels.style.r': 'i, ii, iii (roman lower)',
  'pdfPageLabels.style.A': 'A, B, C (alpha upper)',
  'pdfPageLabels.style.a': 'a, b, c (alpha lower)',

  'pdfPageLabels.note.policy':
    'Page labels change only the page numbers viewers display; page content, bookmarks and links are not modified. Every output is reopened to verify the labels before it is published.',
  'pdfPageLabels.clear.note':
    'Clear mode removes any existing page labels; the range rows are not sent.',
  'pdfPageLabels.action.label': 'Update page labels',
  'pdfPageLabels.action.busy': 'Updating…',
  'pdfPageLabels.action.cancel': 'Cancel',
  'pdfPageLabels.helper.addOne': 'Add one PDF to label.',
  'pdfPageLabels.helper.tooMany':
    'Remove extra PDFs: page labels works on one PDF at a time.',
  'pdfPageLabels.progress.aria': 'Page labels progress',
  'pdfPageLabels.status.waiting': 'Waiting to start',
  'pdfPageLabels.error.start': 'The page labels update could not start.',
  'pdfPageLabels.error.plan': 'The page labels update could not be planned.',
  'pdfPageLabels.error.cancel': 'The job could not be cancelled.',
  'pdfPageLabels.error.openFile': 'The file could not be opened.',
  'pdfPageLabels.error.openFolder': 'The folder could not be opened.',
  'pdfPageLabels.error.status': 'The job status could not be read.',
  'pdfPageLabels.error.inspect': 'File sizes could not be read.',
  'pdfPageLabels.error.empty': 'Add at least one label range.',
  'pdfPageLabels.error.startPage':
    'Start page must be a whole number of 1 or greater.',
  'pdfPageLabels.error.startPageBounds':
    'Start pages must not exceed the PDF page count ({count}).',
  'pdfPageLabels.error.styleOrPrefix':
    'Each range needs a style or a prefix.',
  'pdfPageLabels.error.startNumber':
    'Start number must be empty or a whole number of 0 or greater.',
  'pdfPageLabels.error.order':
    'Start pages must be unique and in ascending order.',

  'pdfPageLabels.results.title': 'Page labels result',
  'pdfPageLabels.results.sub':
    'What the verified output copy now stores for viewer page numbers.',
  'pdfPageLabels.results.outputPath': 'Output: {path}',
  'pdfPageLabels.results.meta.set': '{ranges} range(s) across {pages} page(s)',
  'pdfPageLabels.results.meta.clear': 'Labels cleared across {pages} page(s)',
  'pdfPageLabels.results.verdict.set': 'Labels set',
  'pdfPageLabels.results.verdict.clear': 'Labels cleared',
  'pdfPageLabels.results.rangesTitle': 'Stored ranges',
  'pdfPageLabels.results.rangeRow':
    'Page {startPage} · {style} · prefix "{prefix}" · starts at {startNumber}',
  'pdfPageLabels.results.rangeRowNoPrefix':
    'Page {startPage} · {style} · starts at {startNumber}',
  'pdfPageLabels.results.noLabels': 'No page labels remain in the output.',
} as const;
