/**
 * PDF flatten page: field locking and native annotation flattening.
 */
export const pdfFlattenEn = {
  'pdfFlatten.page.eyebrow': 'PDF · Flatten',
  'pdfFlatten.page.titleLead': 'Lock fields or',
  'pdfFlatten.page.titleTail': 'flatten annotations',
  'pdfFlatten.page.sub':
    'Choose exactly what happens: fields become read-only, or annotation and widget appearances become page content and the annotation objects are removed.',
  'pdfFlatten.output.sub': 'Writes <name>_flattened.pdf. The page count and dimensions are verified.',
  'pdfFlatten.action.idle': 'Add PDFs to continue',
  'pdfFlatten.action.one': 'Flatten PDF',
  'pdfFlatten.action.many': 'Flatten {count} PDFs',
  'pdfFlatten.action.busy': 'Flattening…',
  'pdfFlatten.helper.addOne': 'Add at least one PDF.',

  'pdfFlatten.mode.label': 'Mode',
  'pdfFlatten.mode.lock': 'Lock fields',
  'pdfFlatten.mode.lock.help':
    'Marks every AcroForm field read-only. The fields remain interactive containers; nothing is baked into the page. Requires a PDF with form fields.',
  'pdfFlatten.mode.annotations': 'Visual flatten',
  'pdfFlatten.mode.annotations.help':
    'Draws annotation and widget appearances into the page content and removes the annotation objects. Link and widget annotations are not preserved. This is a visual/print flatten.',
  'pdfFlatten.mode.both': 'Lock and visual flatten',
  'pdfFlatten.mode.both.help':
    'Locks the fields first, then runs the visual flatten. The final PDF has no interactive fields and no annotation objects.',

  'pdfFlatten.note.honesty':
    '"Lock fields" never claims to flatten. "Visual flatten" draws annotation appearances into page content, so it is a visual/print flatten rather than an editable AcroForm.',
  'pdfFlatten.note.verification':
    'FileForge verifies the page count and dimensions, that the annotation count is zero in a visual flatten, and that locked fields reopen as read-only. It does not OCR the result.',
  'pdfFlatten.badge.lock': 'Fields read-only',
  'pdfFlatten.badge.annotations': 'Visual flatten',
  'pdfFlatten.badge.both': 'Lock + visual flatten',

  'pdfFlatten.result.method.lock': 'Fields locked',
  'pdfFlatten.result.method.native': 'Annotations flattened visually',
  'pdfFlatten.result.method.lock+native': 'Fields locked, annotations flattened visually',
  'pdfFlatten.result.annotations': '{count} annotation objects left',
  'pdfFlatten.result.fields': '{count} form fields',
} as const;
