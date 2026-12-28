import {
  PDF_PAGE_OPS_SHARED_COPY,
  type PdfPageOpsCopy,
} from '../pdf-page-ops/pdf-page-ops-config';

/** Copy block for the PDF/A converter page. */
export const PDF_PDFA_COPY: PdfPageOpsCopy = {
  ...PDF_PAGE_OPS_SHARED_COPY,
  eyebrow: 'pdfPdfa.page.eyebrow',
  titleLead: 'pdfPdfa.page.titleLead',
  titleTail: 'pdfPdfa.page.titleTail',
  sub: 'pdfPdfa.page.sub',
  outputSub: 'pdfPdfa.output.sub',
  actionIdle: 'pdfPdfa.action.idle',
  actionOne: 'pdfPdfa.action.one',
  actionMany: 'pdfPdfa.action.many',
  actionBusy: 'pdfPdfa.action.busy',
  helperAddOne: 'pdfPdfa.helper.addOne',
};
