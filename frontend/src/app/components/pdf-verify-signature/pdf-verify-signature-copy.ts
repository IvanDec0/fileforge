import {
  PDF_PAGE_OPS_SHARED_COPY,
  type PdfPageOpsCopy,
} from '../pdf-page-ops/pdf-page-ops-config';

/** Copy block for the PDF verify-signature page. */
export const PDF_VERIFY_SIGNATURE_COPY: PdfPageOpsCopy = {
  ...PDF_PAGE_OPS_SHARED_COPY,
  eyebrow: 'pdfVerifySignature.page.eyebrow',
  titleLead: 'pdfVerifySignature.page.titleLead',
  titleTail: 'pdfVerifySignature.page.titleTail',
  sub: 'pdfVerifySignature.page.sub',
  outputSub: 'pdfVerifySignature.output.sub',
  actionIdle: 'pdfVerifySignature.action.idle',
  actionOne: 'pdfVerifySignature.action.one',
  actionMany: 'pdfVerifySignature.action.many',
  actionBusy: 'pdfVerifySignature.action.busy',
  helperAddOne: 'pdfVerifySignature.helper.addOne',
};
