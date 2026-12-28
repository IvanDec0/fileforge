import {
  PDF_PAGE_OPS_SHARED_COPY,
  type PdfPageOpsCopy,
} from '../pdf-page-ops/pdf-page-ops-config';

/** Copy block for the PDF sign page. */
export const PDF_SIGN_COPY: PdfPageOpsCopy = {
  ...PDF_PAGE_OPS_SHARED_COPY,
  eyebrow: 'pdfSign.page.eyebrow',
  titleLead: 'pdfSign.page.titleLead',
  titleTail: 'pdfSign.page.titleTail',
  sub: 'pdfSign.page.sub',
  outputSub: 'pdfSign.output.sub',
  actionIdle: 'pdfSign.action.idle',
  actionOne: 'pdfSign.action.one',
  actionMany: 'pdfSign.action.many',
  actionBusy: 'pdfSign.action.busy',
  helperAddOne: 'pdfSign.helper.addOne',
};
