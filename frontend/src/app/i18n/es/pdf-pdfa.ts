/**
 * Página de conversión a PDF/A: conversión con Ghostscript y validación.
 */
export const pdfPdfaEs = {
  'pdfPdfa.page.eyebrow': 'PDF · Archivo',
  'pdfPdfa.page.titleLead': 'Convertir PDF a',
  'pdfPdfa.page.titleTail': 'PDF/A',
  'pdfPdfa.page.sub':
    'Reescribe un PDF como PDF/A-1b, PDF/A-2b o PDF/A-3b con Ghostscript y valida el resultado con las comprobaciones integradas de conformidad y con veraPDF cuando está instalado.',
  'pdfPdfa.output.sub':
    'Escribe <nombre>_pdfa.pdf junto al PDF. El PDF de entrada nunca se modifica.',
  'pdfPdfa.action.idle': 'Agrega PDFs para continuar',
  'pdfPdfa.action.one': 'Convertir a PDF/A',
  'pdfPdfa.action.many': 'Convertir {count} PDFs a PDF/A',
  'pdfPdfa.action.busy': 'Convirtiendo…',
  'pdfPdfa.helper.addOne': 'Agrega al menos un PDF.',

  'pdfPdfa.profile.label': 'Perfil',
  'pdfPdfa.profile.help':
    'PDF/A-1b usa PDF 1.4; PDF/A-2b y PDF/A-3b usan PDF 1.7. Todos los perfiles incrustan una intención de salida sRGB.',
  'pdfPdfa.profile.pdfa-1b': 'PDF/A-1b',
  'pdfPdfa.profile.pdfa-2b': 'PDF/A-2b',
  'pdfPdfa.profile.pdfa-3b': 'PDF/A-3b',

  'pdfPdfa.note.rewrite':
    'La conversión reescribe el PDF con Ghostscript. Los formularios interactivos, comentarios, JavaScript y algunas anotaciones pueden perderse.',
  'pdfPdfa.note.validation':
    'El resultado debe superar las comprobaciones integradas de preparación PDF/A antes de publicarse; la validación autoritativa con veraPDF se ejecuta si está disponible. La preparación por sí sola no es una certificación.',

  'pdfPdfa.mode.readiness': 'Preparación',
  'pdfPdfa.mode.authoritative': 'veraPDF',

  'pdfPdfa.results.title': 'Resultados de validación',
  'pdfPdfa.results.sub':
    'El resultado superó estas comprobaciones antes de escribirse.',
  'pdfPdfa.results.meta': '{profile} · {mode}',
  'pdfPdfa.results.check': 'Comprobación',
  'pdfPdfa.results.status': 'Estado',
  'pdfPdfa.results.reason': 'Motivo',
  'pdfPdfa.results.warnings': 'Advertencias',
  'pdfPdfa.results.failedRules': '{count} reglas fallidas',
  'pdfPdfa.results.noFailedRules': 'Sin reglas fallidas.',
  'pdfPdfa.results.verdict.compliant': 'Conforme (veraPDF)',
  'pdfPdfa.results.verdict.ready': 'Apto (preparación)',
  'pdfPdfa.results.ruleContext': 'Contexto: {context}',

  'pdfPdfa.status.pass': 'Correcto',
  'pdfPdfa.status.fail': 'Falla',
  'pdfPdfa.status.warn': 'Advertencia',
  'pdfPdfa.status.unknown': 'Desconocido',
} as const;
