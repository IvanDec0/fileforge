/**
 * Página de verificación de firma PDF: informe de inspección de solo lectura.
 */
export const pdfVerifySignatureEs = {
  'pdfVerifySignature.page.eyebrow': 'PDF · Verificar firma',
  'pdfVerifySignature.page.titleLead': 'Inspeccionar firmas',
  'pdfVerifySignature.page.titleTail': 'de un PDF',
  'pdfVerifySignature.page.sub':
    'Comprueba cada firma de un PDF: firmante, resumen, certificado de firma, cobertura del documento y confianza de la cadena contra un paquete PEM opcional. El PDF de entrada nunca se modifica.',
  'pdfVerifySignature.output.sub':
    'Escribe <nombre>_signatures.json junto al PDF con el informe completo por firma.',
  'pdfVerifySignature.action.idle': 'Agrega PDFs para continuar',
  'pdfVerifySignature.action.one': 'Verificar firmas',
  'pdfVerifySignature.action.many': 'Verificar firmas en {count} PDFs',
  'pdfVerifySignature.action.busy': 'Inspeccionando…',
  'pdfVerifySignature.helper.addOne': 'Agrega al menos un PDF.',
  'pdfVerifySignature.badge': 'Informe JSON',

  'pdfVerifySignature.trust.label': 'Paquete de confianza (opcional)',
  'pdfVerifySignature.trust.placeholder': '/ruta/a/raices.pem',
  'pdfVerifySignature.trust.help':
    'Paquete PEM con certificados raíz e intermedios. Sin paquete, la confianza de la cadena se informa como no confiable; los criptogramas de la firma se comprueban igualmente.',
  'pdfVerifySignature.trust.chooseFile': 'Elegir archivo',
  'pdfVerifySignature.trust.clear': 'Quitar',

  'pdfVerifySignature.note.limitations':
    'PAdES B-B no tiene sello de tiempo confiable ni comprobación de revocación por red. La verificación es estructural y criptográfica; la confianza de la cadena solo se afirma cuando proporcionas un paquete de confianza.',

  'pdfVerifySignature.results.title': 'Resultados de firmas',
  'pdfVerifySignature.results.sub':
    'Estado por firma, cobertura y advertencias.',
  'pdfVerifySignature.results.bundleUsed': 'Paquete de confianza proporcionado',
  'pdfVerifySignature.results.bundleNotUsed': 'Sin paquete de confianza',
  'pdfVerifySignature.results.verdict.unsigned': 'Sin firmas',
  'pdfVerifySignature.results.verdict.valid': 'Firmas válidas',
  'pdfVerifySignature.results.verdict.invalid': 'Problemas de firma',
  'pdfVerifySignature.results.total': 'Total',
  'pdfVerifySignature.results.trusted': 'Con confianza',
  'pdfVerifySignature.results.warnings': 'Advertencias',
  'pdfVerifySignature.results.noSignatures':
    'No se encontraron firmas en este PDF.',

  'pdfVerifySignature.signature.unnamed': 'Firma',
  'pdfVerifySignature.signature.meta': '{digest} · página {page}',
  'pdfVerifySignature.signature.signer': 'Firmante',
  'pdfVerifySignature.signature.issuer': 'Emisor',
  'pdfVerifySignature.signature.serial': 'Número de serie',
  'pdfVerifySignature.signature.signingTime': 'Hora de firma',
  'pdfVerifySignature.signature.subFilter': 'SubFilter',
  'pdfVerifySignature.signature.name': 'Nombre',
  'pdfVerifySignature.signature.reason': 'Motivo',
  'pdfVerifySignature.signature.location': 'Ubicación',
  'pdfVerifySignature.signature.contact': 'Información de contacto',
  'pdfVerifySignature.signature.trailingChanges':
    '{count} byte(s) después del rango firmado',
  'pdfVerifySignature.signature.warnings': 'Advertencias',

  'pdfVerifySignature.check.signatureValid': 'Firma',
  'pdfVerifySignature.check.digestValid': 'Resumen',
  'pdfVerifySignature.check.signedAttributesValid': 'Atributos firmados',
  'pdfVerifySignature.check.certValidAtSigningTime':
    'Certificado al firmar',
  'pdfVerifySignature.check.chainTrusted': 'Confianza de la cadena',
  'pdfVerifySignature.check.coversWholeDocument': 'Cubre todo el documento',

  'pdfVerifySignature.flag.valid': 'Válido',
  'pdfVerifySignature.flag.invalid': 'Inválido',
  'pdfVerifySignature.flag.trusted': 'Con confianza',
  'pdfVerifySignature.flag.untrusted': 'Sin confianza',
} as const;
