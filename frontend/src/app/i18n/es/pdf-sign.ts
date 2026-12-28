/**
 * Página de firma PDF: firma con certificado local PKCS#12 o PEM.
 */
export const pdfSignEs = {
  'pdfSign.page.eyebrow': 'PDF · Firmar',
  'pdfSign.page.titleLead': 'Firmar PDF con',
  'pdfSign.page.titleTail': 'un certificado local',
  'pdfSign.page.sub':
    'Agrega una firma criptográfica PAdES B-B con un certificado PKCS#12 (.p12/.pfx) o un certificado PEM y clave privada, de forma invisible o con un recuadro visible. Todo se ejecuta en este equipo.',
  'pdfSign.output.sub':
    'Escribe <nombre>_signed.pdf junto al PDF. El PDF de entrada nunca se modifica.',
  'pdfSign.action.idle': 'Agrega PDFs para continuar',
  'pdfSign.action.one': 'Firmar PDF',
  'pdfSign.action.many': 'Firmar {count} PDFs',
  'pdfSign.action.busy': 'Firmando…',
  'pdfSign.helper.addOne': 'Agrega al menos un PDF.',
  'pdfSign.helper.certificate': 'Elige un archivo de certificado para firmar.',
  'pdfSign.helper.page': 'La página visible debe ser 1 o mayor.',
  'pdfSign.helper.rect': 'El recuadro visible necesita ancho y alto positivos.',
  'pdfSign.helper.fontSize': 'El tamaño de fuente visible debe ser mayor que 0.',

  'pdfSign.badge.visible': 'Firma visible',
  'pdfSign.badge.invisible': 'Firma invisible',

  'pdfSign.field.certificate.label': 'Archivo de certificado',
  'pdfSign.field.certificate.placeholder': '/ruta/al/certificado.p12 o .pem',
  'pdfSign.field.certificate.help':
    'Un contenedor PKCS#12/PFX, o una cadena de certificados PEM cuando además eliges una clave privada.',
  'pdfSign.field.key.label': 'Archivo de clave privada (opcional)',
  'pdfSign.field.key.placeholder': '/ruta/a/clave-privada.pem',
  'pdfSign.field.key.help':
    'Obligatorio cuando el certificado es PEM. Déjalo vacío para PKCS#12/PFX. Claves admitidas: PKCS#8, PKCS#1 (RSA) y SEC 1 (EC).',
  'pdfSign.field.password.label': 'Contraseña del certificado',
  'pdfSign.field.password.help':
    'Se usa solo para abrir el archivo PKCS#12/PFX. Déjala vacía si el contenedor no tiene contraseña.',
  'pdfSign.field.chooseFile': 'Elegir archivo',
  'pdfSign.field.reason.label': 'Motivo',
  'pdfSign.field.reason.placeholder': 'Aprobación',
  'pdfSign.field.location.label': 'Ubicación',
  'pdfSign.field.location.placeholder': 'Buenos Aires',
  'pdfSign.field.name.label': 'Nombre del firmante',
  'pdfSign.field.name.placeholder': 'Ada Lovelace',
  'pdfSign.field.contact.label': 'Información de contacto',
  'pdfSign.field.contact.placeholder': 'ada@example.test',
  'pdfSign.field.visible.label': 'Agregar un recuadro de firma visible',
  'pdfSign.field.visible.help':
    'Si está desactivado, la firma es invisible y se guarda en un campo oculto de la página 1.',
  'pdfSign.field.page.label': 'Página (empieza en 1)',
  'pdfSign.field.x.label': 'X (pt)',
  'pdfSign.field.y.label': 'Y (pt)',
  'pdfSign.field.width.label': 'Ancho (pt)',
  'pdfSign.field.height.label': 'Alto (pt)',
  'pdfSign.field.fontSize.label': 'Tamaño de fuente (pt)',
  'pdfSign.field.fontSize.help':
    'El texto del recuadro usa la fuente Helvetica.',
  'pdfSign.field.rect.help':
    'Las coordenadas están en puntos PDF desde la esquina inferior izquierda de la página.',

  'pdfSign.password.notStored':
    'La contraseña se usa solo para esta ejecución. FileForge no la guarda, no la recuerda entre ejecuciones y no la escribe en registros, historial, eventos de trabajo ni en el registro de auditoría de MCP.',
  'pdfSign.note.limitations':
    'Las firmas PAdES B-B no incluyen sello de tiempo confiable ni comprobación de revocación. FileForge verifica los bytes firmados antes de publicar, pero no demuestra la confianza de la cadena de certificados; usa Verificar firma con un paquete de confianza para comprobarla.',
} as const;
