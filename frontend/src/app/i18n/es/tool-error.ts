export const toolErrorEs = {
  'toolError.outputExists.title': 'Ya existe un archivo con ese nombre.',
  'toolError.outputExists.description':
    'FileForge no lo sobrescribirá. Elige otro nombre o carpeta.',
  'toolError.outputDirUnusable.title': 'Esa carpeta no se puede usar.',
  'toolError.outputDirUnusable.description':
    'Elige una carpeta en la que puedas escribir.',
  'toolError.inputNotFound.title': 'No se encontró ese archivo.',
  'toolError.inputNotFound.description':
    'Puede que se haya movido o eliminado. Agrégalo de nuevo.',
  'toolError.formatUnsupported.title': 'Ese formato no es compatible.',
  'toolError.formatUnsupported.description':
    'Elige un formato compatible o un archivo distinto.',
  'toolError.offline.title': 'El modo sin conexión bloqueó esta acción.',
  'toolError.offline.description': 'Desactiva el modo sin conexión en Ajustes → Privacidad para permitir la solicitud.',
  'toolError.dependencyMissing.title': 'Falta una herramienta necesaria.',
  'toolError.dependencyMissing.description':
    'Instala la dependencia que falta y vuelve a intentarlo.',
  'toolError.protectedInput.title': 'Este PDF está protegido con contraseña.',
  'toolError.protectedInput.description':
    'Ábrelo una vez con la contraseña, guarda una copia desbloqueada y agrega ese archivo.',
  'toolError.cancelled.title': 'Cancelado.',
  'toolError.cancelled.description': 'No se modificó ningún archivo.',
  'toolError.noBookmarks.title': 'Este PDF no tiene marcadores.',
  'toolError.noBookmarks.description':
    'Elige Todas las páginas, Rangos de páginas, Páginas seleccionadas o Páginas por archivo.',
  'toolError.unclassified.title': 'Este error no se pudo clasificar.',
  'toolError.unclassified.description':
    'Abre Detalles para ver la causa técnica. FileForge no lo reintentará automáticamente.',
  'toolError.checksumMismatch.title': 'La huella no coincide.',
  'toolError.checksumMismatch.description':
    'Este archivo no coincide con la huella esperada. Puede haber cambiado o estar dañado.',
  'toolError.sidecarMissing.title': 'No se encontró el archivo de checksums.',
  'toolError.sidecarMissing.description':
    'Genera primero un archivo de checksum o elige el archivo que lista estos archivos.',
  'toolError.sidecarInvalid.title': 'Ese archivo de checksums no se puede usar.',
  'toolError.sidecarInvalid.description':
    'No tiene una línea de huella usable para este archivo. Elige otro archivo de checksums.',
  'toolError.invalidPassword.title': 'La contraseña del certificado es incorrecta.',
  'toolError.invalidPassword.description':
    'Ingresa la contraseña del certificado PKCS#12 y vuelve a intentarlo.',
  'toolError.invalidCertificate.title':
    'No se pudo usar el certificado o la clave.',
  'toolError.invalidCertificate.description':
    'Elige un archivo PKCS#12 válido, o un certificado PEM con su clave privada correspondiente.',
  'toolError.alreadySigned.title': 'Este PDF ya tiene una firma.',
  'toolError.alreadySigned.description':
    'La firma PAdES B-B no admite contrafirmas. Usa un PDF sin firmas existentes.',
  'toolError.trustBundleInvalid.title':
    'Ese paquete de confianza no se puede usar.',
  'toolError.trustBundleInvalid.description':
    'Elige un archivo PEM con certificados raíz e intermedios.',
  'toolError.redactionInvalidTarget.title': 'Revisa los objetivos de censura.',
  'toolError.redactionInvalidTarget.description':
    'Corrige los términos, expresiones regulares, filtro de páginas o regiones y vuelve a intentarlo.',
  'toolError.redactionNoMatches.title': 'No se encontró contenido coincidente.',
  'toolError.redactionNoMatches.description':
    'Ajusta los términos, regex, filtro de páginas o regiones y vuelve a intentarlo.',
  'toolError.redactionUnsupported.title':
    'Este PDF tiene contenido que no se puede censurar de forma segura.',
  'toolError.redactionUnsupported.description':
    'El texto Type3 o vertical, las imágenes no compatibles y las imágenes inline que intersectan fallan de forma segura. Activa la opción avanzada de eliminación correspondiente o aplana o convierte el PDF primero.',
  'toolError.redactionOptionalContent.title':
    'Este PDF tiene capas ocultas o indeterminadas.',
  'toolError.redactionOptionalContent.description':
    'Activa Quitar capas ocultas para las capas ocultas, o elimina las capas y la visibilidad indeterminada antes de censurar.',
  'toolError.invalidOptions.title': 'Revisa las entradas y opciones.',
  'toolError.invalidOptions.description':
    'Corrige los valores marcados y vuelve a intentarlo.',
  'toolError.invalidInput.title': 'Ese archivo no se puede usar.',
  'toolError.invalidInput.description':
    'Comprueba que el archivo sea válido y coincida con lo que espera la herramienta.',
  'toolError.generic.title': 'Algo salió mal.',
} as const;
