/**
 * PDF sign page: local certificate signing with PKCS#12 or PEM material.
 */
export const pdfSignEn = {
  'pdfSign.page.eyebrow': 'PDF · Sign',
  'pdfSign.page.titleLead': 'Sign PDFs with',
  'pdfSign.page.titleTail': 'a local certificate',
  'pdfSign.page.sub':
    'Add a PAdES B-B cryptographic signature with a PKCS#12 (.p12/.pfx) certificate or a PEM certificate and private key, invisible or with a visible box. Everything runs on this machine.',
  'pdfSign.output.sub':
    'Writes <name>_signed.pdf next to the PDF. The input PDF is never modified.',
  'pdfSign.action.idle': 'Add PDFs to continue',
  'pdfSign.action.one': 'Sign PDF',
  'pdfSign.action.many': 'Sign {count} PDFs',
  'pdfSign.action.busy': 'Signing…',
  'pdfSign.helper.addOne': 'Add at least one PDF.',
  'pdfSign.helper.certificate': 'Choose a certificate file to sign.',
  'pdfSign.helper.page': 'The visible page must be 1 or higher.',
  'pdfSign.helper.rect': 'The visible box needs a positive width and height.',
  'pdfSign.helper.fontSize': 'The visible font size must be greater than 0.',

  'pdfSign.badge.visible': 'Visible signature',
  'pdfSign.badge.invisible': 'Invisible signature',

  'pdfSign.field.certificate.label': 'Certificate file',
  'pdfSign.field.certificate.placeholder': '/path/to/certificate.p12 or .pem',
  'pdfSign.field.certificate.help':
    'A PKCS#12/PFX bundle, or a PEM certificate chain when you also choose a private key.',
  'pdfSign.field.key.label': 'Private key file (optional)',
  'pdfSign.field.key.placeholder': '/path/to/private-key.pem',
  'pdfSign.field.key.help':
    'Required when the certificate is PEM. Leave empty for PKCS#12/PFX. Supported keys: PKCS#8, PKCS#1 (RSA) and SEC 1 (EC).',
  'pdfSign.field.password.label': 'Certificate password',
  'pdfSign.field.password.help':
    'Used only to open the PKCS#12/PFX file. Leave empty for a container without a password.',
  'pdfSign.field.chooseFile': 'Choose file',
  'pdfSign.field.reason.label': 'Reason',
  'pdfSign.field.reason.placeholder': 'Approval',
  'pdfSign.field.location.label': 'Location',
  'pdfSign.field.location.placeholder': 'Buenos Aires',
  'pdfSign.field.name.label': 'Signer name',
  'pdfSign.field.name.placeholder': 'Ada Lovelace',
  'pdfSign.field.contact.label': 'Contact info',
  'pdfSign.field.contact.placeholder': 'ada@example.test',
  'pdfSign.field.visible.label': 'Add a visible signature box',
  'pdfSign.field.visible.help':
    'When off, the signature is invisible and stored in a hidden field on page 1.',
  'pdfSign.field.page.label': 'Page (1-based)',
  'pdfSign.field.x.label': 'X (pt)',
  'pdfSign.field.y.label': 'Y (pt)',
  'pdfSign.field.width.label': 'Width (pt)',
  'pdfSign.field.height.label': 'Height (pt)',
  'pdfSign.field.fontSize.label': 'Font size (pt)',
  'pdfSign.field.fontSize.help':
    'Text in the appearance box uses Helvetica.',
  'pdfSign.field.rect.help':
    'Coordinates are PDF points from the bottom-left corner of the page.',

  'pdfSign.password.notStored':
    'The password is used for this run only. FileForge does not store it, remember it between runs, or write it to logs, history, job events or the MCP audit log.',
  'pdfSign.note.limitations':
    'PAdES B-B signatures carry no trusted timestamp or revocation check. FileForge verifies the signed bytes before publishing, but it does not prove trust in the certificate chain; use Verify signature with a trust bundle to check trust.',
} as const;
