/**
 * PDF verify-signature page: read-only signature inspection report.
 */
export const pdfVerifySignatureEn = {
  'pdfVerifySignature.page.eyebrow': 'PDF · Verify signature',
  'pdfVerifySignature.page.titleLead': 'Inspect PDF',
  'pdfVerifySignature.page.titleTail': 'signatures',
  'pdfVerifySignature.page.sub':
    'Check every signature in a PDF: signer, digest, signing certificate, document coverage and chain trust against an optional PEM trust bundle. The input PDF is never modified.',
  'pdfVerifySignature.output.sub':
    'Writes <name>_signatures.json next to the PDF with the full per-signature report.',
  'pdfVerifySignature.action.idle': 'Add PDFs to continue',
  'pdfVerifySignature.action.one': 'Verify signatures',
  'pdfVerifySignature.action.many': 'Verify signatures on {count} PDFs',
  'pdfVerifySignature.action.busy': 'Inspecting…',
  'pdfVerifySignature.helper.addOne': 'Add at least one PDF.',
  'pdfVerifySignature.badge': 'JSON report',

  'pdfVerifySignature.trust.label': 'Trust bundle (optional)',
  'pdfVerifySignature.trust.placeholder': '/path/to/roots.pem',
  'pdfVerifySignature.trust.help':
    'PEM bundle with root and intermediate certificates. Without a bundle, chain trust is reported as untrusted; the signature cryptograms are still checked.',
  'pdfVerifySignature.trust.chooseFile': 'Choose file',
  'pdfVerifySignature.trust.clear': 'Clear',

  'pdfVerifySignature.note.limitations':
    'PAdES B-B has no trusted timestamp or network revocation check. Verification is structural and cryptographic; chain trust is only asserted when you provide a trust bundle.',

  'pdfVerifySignature.results.title': 'Signature results',
  'pdfVerifySignature.results.sub':
    'Per-signature status, coverage and warnings.',
  'pdfVerifySignature.results.bundleUsed': 'Trust bundle provided',
  'pdfVerifySignature.results.bundleNotUsed': 'No trust bundle provided',
  'pdfVerifySignature.results.verdict.unsigned': 'No signatures',
  'pdfVerifySignature.results.verdict.valid': 'Signatures valid',
  'pdfVerifySignature.results.verdict.invalid': 'Signature issues',
  'pdfVerifySignature.results.total': 'Total',
  'pdfVerifySignature.results.trusted': 'Trusted',
  'pdfVerifySignature.results.warnings': 'Warnings',
  'pdfVerifySignature.results.noSignatures': 'No signatures found in this PDF.',

  'pdfVerifySignature.signature.unnamed': 'Signature',
  'pdfVerifySignature.signature.meta': '{digest} · page {page}',
  'pdfVerifySignature.signature.signer': 'Signer',
  'pdfVerifySignature.signature.issuer': 'Issuer',
  'pdfVerifySignature.signature.serial': 'Serial number',
  'pdfVerifySignature.signature.signingTime': 'Signing time',
  'pdfVerifySignature.signature.subFilter': 'SubFilter',
  'pdfVerifySignature.signature.name': 'Name',
  'pdfVerifySignature.signature.reason': 'Reason',
  'pdfVerifySignature.signature.location': 'Location',
  'pdfVerifySignature.signature.contact': 'Contact info',
  'pdfVerifySignature.signature.trailingChanges':
    '{count} byte(s) follow the signed range',
  'pdfVerifySignature.signature.warnings': 'Warnings',

  'pdfVerifySignature.check.signatureValid': 'Signature',
  'pdfVerifySignature.check.digestValid': 'Digest',
  'pdfVerifySignature.check.signedAttributesValid': 'Signed attributes',
  'pdfVerifySignature.check.certValidAtSigningTime':
    'Certificate at signing time',
  'pdfVerifySignature.check.chainTrusted': 'Chain trust',
  'pdfVerifySignature.check.coversWholeDocument': 'Covers whole document',

  'pdfVerifySignature.flag.valid': 'Valid',
  'pdfVerifySignature.flag.invalid': 'Invalid',
  'pdfVerifySignature.flag.trusted': 'Trusted',
  'pdfVerifySignature.flag.untrusted': 'Untrusted',
} as const;
