export const fileDecryptEs = {
  'fileDecrypt.eyebrow': 'Descifrar',
  'fileDecrypt.titleLead': 'Descifra archivos age',
  'fileDecrypt.titleTail': 'localmente',
  'fileDecrypt.sub':
    'Descifra archivos .age con una frase de contraseña o un archivo de identidad age local. Los nombres de salida evitan colisiones y la entrada nunca se sobrescribe.',
  'fileDecrypt.localBadge': 'Solo local',

  'fileDecrypt.intake.title': 'Archivos',
  'fileDecrypt.intake.sub':
    'Los archivos .age se detectan por cabecera. Los archivos sin extensión se aceptan cuando la cabecera age es válida.',
  'fileDecrypt.intake.dropTitle': 'Suelta archivos .age para descifrar',
  'fileDecrypt.intake.dropHint': 'Archivos .age. Nada se sube a internet.',
  'fileDecrypt.intake.dropAria': 'Agregar archivos para descifrar',
  'fileDecrypt.intake.choose': 'Elegir archivos',
  'fileDecrypt.intake.clear': 'Limpiar',

  'fileDecrypt.notice.rejectedOne': 'Se omitió {name}.',
  'fileDecrypt.notice.rejectedMany': 'Se omitieron {count} archivos.',
  'fileDecrypt.notice.duplicateOne': '{name} ya está en la lista.',
  'fileDecrypt.notice.duplicateMany': '{count} archivos ya están en la lista.',

  'fileDecrypt.options.title': 'Descifrado',
  'fileDecrypt.options.sub':
    'Elige si el archivo se cifró con una frase de contraseña o para una identidad age.',
  'fileDecrypt.options.badge': 'age',
  'fileDecrypt.mode.label': 'Modo',
  'fileDecrypt.mode.passphrase.label': 'Frase de contraseña',
  'fileDecrypt.mode.passphrase.hint':
    'Usa la frase que cifró el archivo',
  'fileDecrypt.mode.identity.label': 'Archivo de identidad',
  'fileDecrypt.mode.identity.hint': 'Lee un archivo local con clave secreta age',

  'fileDecrypt.password.label': 'Frase de contraseña',
  'fileDecrypt.password.help':
    'La frase se usa solo para esta ejecución y nunca se guarda.',
  'fileDecrypt.password.required':
    'Ingresa la frase de contraseña para descifrar.',

  'fileDecrypt.identity.label': 'Ruta del archivo de identidad',
  'fileDecrypt.identity.placeholder': '/ruta/a/identidad-age.txt',
  'fileDecrypt.identity.help':
    'Ruta a un archivo con una clave secreta age (AGE-SECRET-KEY-...). El archivo se lee solo al descifrar; su contenido nunca se guarda.',
  'fileDecrypt.identity.required':
    'Elige un archivo de identidad para descifrar.',
  'fileDecrypt.identity.choose': 'Elegir archivo de identidad',

  'fileDecrypt.warning.lost':
    'Para descifrar se necesita la frase de contraseña o el archivo de identidad correspondiente. Sin ellos los datos no se pueden recuperar.',
  'fileDecrypt.warning.notRemembered':
    'Las frases de contraseña y el contenido de las identidades nunca se guardan, recuerdan ni escriben en presets o el historial.',

  'fileDecrypt.destination.original': 'Junto a cada original',
  'fileDecrypt.destination.default': 'Predeterminado',
  'fileDecrypt.plan.title': 'Archivos descifrados',
  'fileDecrypt.plan.sub':
    'Cada archivo se descifra con un nombre sin colisiones y se verifica antes de publicarse.',

  'fileDecrypt.helper.addFile': 'Agrega al menos un archivo .age para descifrar.',
  'fileDecrypt.helper.passwordRequired':
    'Ingresa la frase de contraseña para descifrar.',
  'fileDecrypt.helper.identityRequired':
    'Elige un archivo de identidad para descifrar.',

  'fileDecrypt.action.idle': 'Descifrar archivos',
  'fileDecrypt.action.one': 'Descifrar 1 archivo',
  'fileDecrypt.action.many': 'Descifrar {count} archivos',
  'fileDecrypt.action.busy': 'Descifrando…',
  'fileDecrypt.action.planning': 'Planificando…',
  'fileDecrypt.action.cancel': 'Cancelar',

  'fileDecrypt.status.waiting': 'Esperando para descifrar',
  'fileDecrypt.results.aria': 'Resultados del descifrado',
  'fileDecrypt.error.start': 'No se pudo iniciar el trabajo de descifrado.',
  'fileDecrypt.error.plan': 'Falló el plan de descifrado.',
  'fileDecrypt.error.inspect': 'No se pudieron inspeccionar los archivos seleccionados.',
  'fileDecrypt.error.status': 'No se pudo leer el estado del trabajo.',
  'fileDecrypt.error.cancel': 'No se pudo cancelar el trabajo.',
  'fileDecrypt.error.openFile': 'No se pudo abrir el archivo descifrado.',
  'fileDecrypt.error.openFolder': 'No se pudo abrir la carpeta.',
} as const;
