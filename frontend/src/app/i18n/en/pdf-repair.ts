/**
 * PDF repair page: recover damaged PDFs into a new copy.
 */
export const pdfRepairEn = {
  'pdfRepair.page.eyebrow': 'PDF · Repair',
  'pdfRepair.page.titleLead': 'Recover damaged',
  'pdfRepair.page.titleTail': 'PDF files',
  'pdfRepair.page.sub':
    'Open a damaged PDF with bounded recovery, report the recovered pages and warnings, and save a new copy. The original file is never modified.',
  'pdfRepair.output.sub':
    'Writes <name>_repaired.pdf next to the PDF. Clean files are copied unchanged.',
  'pdfRepair.action.idle': 'Add PDFs to continue',
  'pdfRepair.action.one': 'Repair PDF',
  'pdfRepair.action.many': 'Repair {count} PDFs',
  'pdfRepair.action.busy': 'Repairing…',
  'pdfRepair.helper.addOne': 'Add at least one PDF.',

  'pdfRepair.badge': 'Copy saved',
  'pdfRepair.note.honesty':
    'Clean files are copied unchanged. Damaged files are recovered with go-pdfgen bounded repair; if that fails and Ghostscript is installed, a pdfwrite rewrite is the last resort.',
  'pdfRepair.note.validation':
    'FileForge reopens the result and verifies it has pages before publishing it. Encrypted and zero-page PDFs are refused with a typed error.',

  'pdfRepair.strategy.copy': 'Already readable',
  'pdfRepair.strategy.native': 'Repaired',
  'pdfRepair.strategy.ghostscript': 'Ghostscript fallback',

  'pdfRepair.results.title': 'Recovery results',
  'pdfRepair.results.sub':
    'What was recovered from each damaged file before the copy was saved.',
  'pdfRepair.results.pages': '{count} page(s)',
  'pdfRepair.results.pagesRecovered': 'Pages recovered',
  'pdfRepair.results.objectsRecovered': 'Objects recovered',
  'pdfRepair.results.objectsSkipped': 'Objects skipped',
  'pdfRepair.results.compressedObjects': 'Compressed objects',
  'pdfRepair.results.streamLengthsFixed': 'Stream lengths fixed',
  'pdfRepair.results.warnings': 'Warnings',
  'pdfRepair.results.libraryError': 'Built-in repair could not be used:',
} as const;
