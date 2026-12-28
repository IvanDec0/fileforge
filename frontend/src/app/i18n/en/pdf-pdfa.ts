/**
 * PDF/A converter page: Ghostscript conversion plus conformance validation.
 */
export const pdfPdfaEn = {
  'pdfPdfa.page.eyebrow': 'PDF · Archival',
  'pdfPdfa.page.titleLead': 'Convert PDF to',
  'pdfPdfa.page.titleTail': 'PDF/A',
  'pdfPdfa.page.sub':
    'Rewrite a PDF as PDF/A-1b, PDF/A-2b or PDF/A-3b with Ghostscript, then validate the output with the built-in conformance checks and veraPDF when it is installed.',
  'pdfPdfa.output.sub':
    'Writes <name>_pdfa.pdf next to the PDF. The input PDF is never modified.',
  'pdfPdfa.action.idle': 'Add PDFs to continue',
  'pdfPdfa.action.one': 'Convert to PDF/A',
  'pdfPdfa.action.many': 'Convert {count} PDFs to PDF/A',
  'pdfPdfa.action.busy': 'Converting…',
  'pdfPdfa.helper.addOne': 'Add at least one PDF.',

  'pdfPdfa.profile.label': 'Profile',
  'pdfPdfa.profile.help':
    'PDF/A-1b targets PDF 1.4; PDF/A-2b and PDF/A-3b target PDF 1.7. Every profile embeds an sRGB output intent.',
  'pdfPdfa.profile.pdfa-1b': 'PDF/A-1b',
  'pdfPdfa.profile.pdfa-2b': 'PDF/A-2b',
  'pdfPdfa.profile.pdfa-3b': 'PDF/A-3b',

  'pdfPdfa.note.rewrite':
    'Conversion rewrites the PDF with Ghostscript. Interactive forms, comments, JavaScript and some annotations may be dropped.',
  'pdfPdfa.note.validation':
    'The output must pass the built-in PDF/A readiness checks before it is published; veraPDF authoritative validation runs when available. Readiness alone is not a certificate.',

  'pdfPdfa.mode.readiness': 'Readiness',
  'pdfPdfa.mode.authoritative': 'veraPDF',

  'pdfPdfa.results.title': 'Validation results',
  'pdfPdfa.results.sub':
    'The output passed these checks before it was written.',
  'pdfPdfa.results.meta': '{profile} · {mode}',
  'pdfPdfa.results.check': 'Check',
  'pdfPdfa.results.status': 'Status',
  'pdfPdfa.results.reason': 'Reason',
  'pdfPdfa.results.warnings': 'Warnings',
  'pdfPdfa.results.failedRules': '{count} failed rules',
  'pdfPdfa.results.noFailedRules': 'No failed rules.',
  'pdfPdfa.results.verdict.compliant': 'Compliant (veraPDF)',
  'pdfPdfa.results.verdict.ready': 'Ready (readiness)',
  'pdfPdfa.results.ruleContext': 'Context: {context}',

  'pdfPdfa.status.pass': 'Pass',
  'pdfPdfa.status.fail': 'Fail',
  'pdfPdfa.status.warn': 'Warn',
  'pdfPdfa.status.unknown': 'Unknown',
} as const;
