import {
  PDF_PAGE_OPS_SHARED_COPY,
  type PdfPageOpsCopy,
} from '../pdf-page-ops/pdf-page-ops-config';

/** Copy block for the PDF repair page. */
export const PDF_REPAIR_COPY: PdfPageOpsCopy = {
  ...PDF_PAGE_OPS_SHARED_COPY,
  eyebrow: 'pdfRepair.page.eyebrow',
  titleLead: 'pdfRepair.page.titleLead',
  titleTail: 'pdfRepair.page.titleTail',
  sub: 'pdfRepair.page.sub',
  outputSub: 'pdfRepair.output.sub',
  actionIdle: 'pdfRepair.action.idle',
  actionOne: 'pdfRepair.action.one',
  actionMany: 'pdfRepair.action.many',
  actionBusy: 'pdfRepair.action.busy',
  helperAddOne: 'pdfRepair.helper.addOne',
};
