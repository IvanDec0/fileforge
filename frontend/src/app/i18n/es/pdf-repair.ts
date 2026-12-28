/**
 * Página de reparación PDF: recupera PDF dañados en una copia nueva.
 */
export const pdfRepairEs = {
  'pdfRepair.page.eyebrow': 'PDF · Reparación',
  'pdfRepair.page.titleLead': 'Recuperar archivos',
  'pdfRepair.page.titleTail': 'PDF dañados',
  'pdfRepair.page.sub':
    'Abre un PDF dañado con recuperación acotada, informa las páginas recuperadas y las advertencias, y guarda una copia nueva. El archivo original nunca se modifica.',
  'pdfRepair.output.sub':
    'Escribe <nombre>_repaired.pdf junto al PDF. Los archivos sanos se copian sin cambios.',
  'pdfRepair.action.idle': 'Agrega PDFs para continuar',
  'pdfRepair.action.one': 'Reparar PDF',
  'pdfRepair.action.many': 'Reparar {count} PDFs',
  'pdfRepair.action.busy': 'Reparando…',
  'pdfRepair.helper.addOne': 'Agrega al menos un PDF.',

  'pdfRepair.badge': 'Copia guardada',
  'pdfRepair.note.honesty':
    'Los archivos sanos se copian sin cambios. Los archivos dañados se recuperan con la reparación acotada de go-pdfgen; si falla y Ghostscript está instalado, una reescritura con pdfwrite es el último recurso.',
  'pdfRepair.note.validation':
    'FileForge vuelve a abrir el resultado y verifica que tenga páginas antes de publicarlo. Los PDF cifrados y los que no tienen páginas se rechazan con un error tipado.',

  'pdfRepair.strategy.copy': 'Ya era legible',
  'pdfRepair.strategy.native': 'Reparado',
  'pdfRepair.strategy.ghostscript': 'Respaldo con Ghostscript',

  'pdfRepair.results.title': 'Resultados de recuperación',
  'pdfRepair.results.sub':
    'Qué se recuperó de cada archivo dañado antes de guardar la copia.',
  'pdfRepair.results.pages': '{count} página(s)',
  'pdfRepair.results.pagesRecovered': 'Páginas recuperadas',
  'pdfRepair.results.objectsRecovered': 'Objetos recuperados',
  'pdfRepair.results.objectsSkipped': 'Objetos omitidos',
  'pdfRepair.results.compressedObjects': 'Objetos comprimidos',
  'pdfRepair.results.streamLengthsFixed': 'Longitudes de flujo corregidas',
  'pdfRepair.results.warnings': 'Advertencias',
  'pdfRepair.results.libraryError': 'No se pudo usar la reparación integrada:',
} as const;
