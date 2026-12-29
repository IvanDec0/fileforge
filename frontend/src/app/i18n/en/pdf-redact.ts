/**
 * PDF redact page: true content redaction with preview and irreversible confirmation.
 */
export const pdfRedactEn = {
  'pdfRedact.page.eyebrow': 'PDF · Redact',
  'pdfRedact.page.titleLead': 'Redact PDF',
  'pdfRedact.page.titleTail': 'permanently',
  'pdfRedact.page.sub':
    'Remove terms, regex matches and page regions from a new PDF copy. Previews show what will be removed, and every output is verified before it is published. Everything runs on this machine.',
  'pdfRedact.page.localBadge': 'Local only',

  'pdfRedact.intake.title': 'PDFs',
  'pdfRedact.intake.sub':
    'Add one or more PDFs. Each file gets the same targets; regions keep their own page.',
  'pdfRedact.intake.dropTitle': 'Drop PDFs here',
  'pdfRedact.intake.dropHint': 'One or more PDF files',
  'pdfRedact.intake.dropAria': 'Drop or choose PDFs to redact',
  'pdfRedact.intake.actionsAria': 'PDF selection actions',
  'pdfRedact.intake.choose': 'Choose PDFs',
  'pdfRedact.intake.clear': 'Clear',
  'pdfRedact.intake.limit':
    'Redaction is permanent on the output copy. Up to {limit} PDFs per run.',
  'pdfRedact.intake.overLimit':
    'Too many PDFs: {selected} selected; remove {over} to stay within {limit}.',
  'pdfRedact.notice.rejectedOne': '{name} was skipped because it is not a PDF.',
  'pdfRedact.notice.rejectedMany':
    '{names} were skipped because they are not PDFs.',
  'pdfRedact.notice.duplicateOne': '{name} is already in the queue.',
  'pdfRedact.notice.duplicateMany': '{count} PDFs are already in the queue.',

  'pdfRedact.targets.title': 'Redaction targets',
  'pdfRedact.targets.sub':
    'Enter at least one term, regex or region. Lines are trimmed and blank lines are ignored.',
  'pdfRedact.targets.terms.label': 'Terms',
  'pdfRedact.targets.terms.placeholder': 'One term or regex per line',
  'pdfRedact.targets.terms.helpLiteral':
    'Each non-empty line is a literal term matched against extracted page text.',
  'pdfRedact.targets.terms.helpRegex':
    'Each non-empty line is a Go RE2 regular expression matched against extracted page text.',
  'pdfRedact.targets.terms.count': '{count} term line(s)',
  'pdfRedact.targets.regex.label': 'Treat terms as regular expressions',
  'pdfRedact.targets.regex.help':
    'Each line must be a valid RE2 regex; patterns that match empty text are rejected.',
  'pdfRedact.targets.regions.label': 'Regions (optional)',
  'pdfRedact.targets.regions.placeholder': 'page,x,y,width,height',
  'pdfRedact.targets.regions.help':
    'One region per line: 1-based page, then x, y, width and height in points in unrotated page user space (origin bottom-left). Regions apply to every PDF.',
  'pdfRedact.targets.pages.label': 'Pages (optional)',
  'pdfRedact.targets.pages.placeholder': '1-3,5',
  'pdfRedact.targets.pages.help':
    'Restricts term and regex targets to these pages. Leave empty for all pages; regions keep their own page.',

  'pdfRedact.options.advanced': 'Advanced options',
  'pdfRedact.options.advancedHelp':
    'Unsupported structures fail closed by default. Enable these only when you accept removing the whole unsupported image or hidden layer.',
  'pdfRedact.options.stripHiddenLayers.label': 'Strip hidden layers',
  'pdfRedact.options.stripHiddenLayers.help':
    'Remove hidden optional-content layers instead of refusing the PDF. Undetermined visibility still fails closed.',
  'pdfRedact.options.removeUnsupportedImages.label': 'Remove unsupported images',
  'pdfRedact.options.removeUnsupportedImages.help':
    'Remove a whole intersecting image whose codec cannot be blanked safely instead of failing.',
  'pdfRedact.options.removeUnsupportedInlineImages.label': 'Remove inline images',
  'pdfRedact.options.removeUnsupportedInlineImages.help':
    'Remove intersecting inline images instead of failing.',

  'pdfRedact.preview.title': 'Preview',
  'pdfRedact.preview.sub':
    'Preview matches are read-only. Regions list text glyph matches only; vector graphics, images and shadings are checked during redaction.',
  'pdfRedact.preview.loading': 'Checking matches…',
  'pdfRedact.preview.refresh': 'Refresh preview',
  'pdfRedact.preview.empty': 'Add PDFs and at least one target to preview matches.',
  'pdfRedact.preview.waiting': 'Preview pending…',
  'pdfRedact.preview.noTargets':
    'Add terms, regexes or regions to preview matches.',
  'pdfRedact.preview.fileMatches': '{count} match(es) on page(s) {pages}',
  'pdfRedact.preview.noMatches': 'No text matches found',
  'pdfRedact.preview.truncated': 'Showing the first {shown} of {total} matches',
  'pdfRedact.preview.targets': '{count} target(s)',
  'pdfRedact.preview.matchesAria': 'Preview matches for {name}',
  'pdfRedact.preview.matchMeta': 'Page {page} · target {target}',
  'pdfRedact.preview.warnings': 'Warnings',
  'pdfRedact.preview.errorTitle': 'Preview error',
  'pdfRedact.preview.more': '{count} more match(es)',

  'pdfRedact.helper.addFiles': 'Add at least one PDF.',
  'pdfRedact.helper.targets': 'Add terms, regexes or regions.',
  'pdfRedact.helper.overLimit': 'Remove PDFs until the queue is within the limit.',
  'pdfRedact.helper.previewLoading': 'Waiting for the preview to finish…',
  'pdfRedact.helper.previewBlocked':
    'Fix the preview errors or adjust the targets before running.',
  'pdfRedact.helper.noMatches':
    'No selected PDF has a text match for these targets.',
  'pdfRedact.helper.noEligible':
    'No selected PDF can be redacted with these targets.',

  'pdfRedact.action.idle': 'Add PDFs to continue',
  'pdfRedact.action.one': 'Redact PDF',
  'pdfRedact.action.many': 'Redact {count} PDFs',
  'pdfRedact.action.busy': 'Redacting…',
  'pdfRedact.action.cancel': 'Cancel',
  'pdfRedact.destination.each': 'Next to each original PDF',
  'pdfRedact.plan.title': 'Output copy',
  'pdfRedact.plan.sub':
    'Writes <name>_redacted.pdf next to the PDF. The input PDF is untouched.',

  'pdfRedact.confirm.title': 'Redact this PDF permanently?',
  'pdfRedact.confirm.body':
    'This permanently removes the targeted text and page regions from the new <name>_redacted.pdf copy, and the copy also loses metadata, annotations, forms, attachments, JavaScript and thumbnails. Redaction cannot be undone on the output. The original PDF is not modified.',
  'pdfRedact.confirm.cancel': 'Cancel',
  'pdfRedact.confirm.confirm': 'Redact permanently',

  'pdfRedact.results.title': 'Redaction reports',
  'pdfRedact.results.sub': 'Counts from the verified redaction engine.',
  'pdfRedact.results.verified': 'Verified',
  'pdfRedact.results.unverified': 'Not verified',
  'pdfRedact.results.glyphs': 'Glyphs removed',
  'pdfRedact.results.textOps': 'Text ops rewritten',
  'pdfRedact.results.paths': 'Paths neutralized',
  'pdfRedact.results.images': 'Images blanked/removed',
  'pdfRedact.results.forms': 'Forms redacted',
  'pdfRedact.results.sanitization': 'Removed document data',
  'pdfRedact.results.sanitizationSummary':
    '{annotations} annotations · {attachments} attachments · {forms} form fields · {javascript} JavaScript · {thumbnails} thumbnails',
  'pdfRedact.results.warnings': 'Warnings',
  'pdfRedact.results.secondaryCheck': 'Secondary text check',
  'pdfRedact.results.secondary.passed': 'Passed',
  'pdfRedact.results.secondary.skipped': 'Skipped (pdftotext not available)',
  'pdfRedact.results.secondary.warning': 'Warning',
  'pdfRedact.results.secondary.failed': 'Failed',
  'pdfRedact.results.secondary.notApplicable': 'Not applicable',
  'pdfRedact.results.output': 'Output: {path}',
  'pdfRedact.results.meta': '{pages} page(s) · {targets} target(s) · {matched} match(es)',
  'pdfRedact.results.aria': 'Redaction progress',

  'pdfRedact.error.start': 'Redaction could not start.',
  'pdfRedact.error.plan': 'The redaction plan could not be prepared.',
  'pdfRedact.error.waiting': 'Waiting for the redaction job…',
  'pdfRedact.error.inspect': 'Some files could not be inspected.',
  'pdfRedact.error.status': 'Redaction status is unavailable.',
  'pdfRedact.error.cancel': 'The redaction job could not be cancelled.',
  'pdfRedact.error.openFile': 'The output file could not be opened.',
  'pdfRedact.error.openFolder': 'The output folder could not be opened.',
  'pdfRedact.error.preview': 'The redaction preview could not be refreshed.',
} as const;
