export const fileEncryptEs = {
  'fileEncrypt.eyebrow': 'Cifrar',
  'fileEncrypt.titleLead': 'Cifra archivos con',
  'fileEncrypt.titleTail': 'age',
  'fileEncrypt.sub':
    'Cifra archivos localmente con una frase de contraseña o una clave pública age. La salida se escribe como <nombre>.age y se verifica antes de publicarse.',
  'fileEncrypt.localBadge': 'Solo local',

  'fileEncrypt.intake.title': 'Archivos',
  'fileEncrypt.intake.sub':
    'Se puede cifrar cualquier tipo de archivo. El original nunca se modifica.',
  'fileEncrypt.intake.dropTitle': 'Suelta archivos para cifrar',
  'fileEncrypt.intake.dropHint': 'Cualquier tipo de archivo. Nada se sube a internet.',
  'fileEncrypt.intake.dropAria': 'Agregar archivos para cifrar',
  'fileEncrypt.intake.choose': 'Elegir archivos',
  'fileEncrypt.intake.clear': 'Limpiar',

  'fileEncrypt.notice.rejectedOne': 'Se omitió {name}.',
  'fileEncrypt.notice.rejectedMany': 'Se omitieron {count} archivos.',
  'fileEncrypt.notice.duplicateOne': '{name} ya está en la lista.',
  'fileEncrypt.notice.duplicateMany': '{count} archivos ya están en la lista.',

  'fileEncrypt.options.title': 'Cifrado',
  'fileEncrypt.options.sub':
    'Elige cifrado con frase de contraseña o para un destinatario X25519 de age.',
  'fileEncrypt.options.badge': 'age',
  'fileEncrypt.mode.label': 'Modo',
  'fileEncrypt.mode.passphrase.label': 'Frase de contraseña',
  'fileEncrypt.mode.passphrase.hint':
    'Cualquiera que tenga la frase puede descifrar',
  'fileEncrypt.mode.recipient.label': 'Clave destinataria',
  'fileEncrypt.mode.recipient.hint':
    'Solo el archivo de identidad correspondiente puede descifrar',

  'fileEncrypt.password.label': 'Frase de contraseña',
  'fileEncrypt.password.confirm': 'Confirmar frase de contraseña',
  'fileEncrypt.password.help':
    'La frase se usa solo para esta ejecución y nunca se guarda.',
  'fileEncrypt.password.required': 'Ingresa una frase de contraseña para cifrar.',
  'fileEncrypt.password.mismatch': 'Las frases de contraseña no coinciden.',

  'fileEncrypt.recipient.label': 'Clave pública destinataria',
  'fileEncrypt.recipient.placeholder': 'age1...',
  'fileEncrypt.recipient.help':
    'Una clave pública X25519 de age válida comienza con age1. Solo la clave secreta correspondiente puede descifrar.',
  'fileEncrypt.recipient.required':
    'Ingresa una clave pública destinataria para cifrar.',

  'fileEncrypt.warning.lostPassphrase':
    'No hay recuperación de contraseña: si se pierde la frase, el archivo cifrado no se podrá abrir.',
  'fileEncrypt.warning.lostIdentity':
    'Guarda el archivo de identidad age correspondiente: sin él, el archivo cifrado no se podrá abrir.',
  'fileEncrypt.warning.metadata':
    'age cifra solo el contenido de los archivos. Los nombres y tamaños siguen siendo visibles.',
  'fileEncrypt.warning.notRemembered':
    'Las frases de contraseña nunca se guardan, recuerdan ni escriben en presets o el historial.',

  'fileEncrypt.destination.original': 'Junto a cada original',
  'fileEncrypt.destination.default': 'Predeterminado',
  'fileEncrypt.plan.title': 'Archivos cifrados',
  'fileEncrypt.plan.sub':
    'Cada archivo se cifra como <nombre>.age y se verifica antes de publicarse.',

  'fileEncrypt.helper.addFile': 'Agrega al menos un archivo para cifrar.',
  'fileEncrypt.helper.passwordRequired':
    'Ingresa una frase de contraseña para cifrar.',
  'fileEncrypt.helper.passwordMismatch': 'Las frases de contraseña no coinciden.',
  'fileEncrypt.helper.recipientRequired':
    'Ingresa una clave pública destinataria (age1...).',

  'fileEncrypt.action.idle': 'Cifrar archivos',
  'fileEncrypt.action.one': 'Cifrar 1 archivo',
  'fileEncrypt.action.many': 'Cifrar {count} archivos',
  'fileEncrypt.action.busy': 'Cifrando…',
  'fileEncrypt.action.planning': 'Planificando…',
  'fileEncrypt.action.cancel': 'Cancelar',

  'fileEncrypt.status.waiting': 'Esperando para cifrar',
  'fileEncrypt.results.aria': 'Resultados del cifrado',
  'fileEncrypt.error.start': 'No se pudo iniciar el trabajo de cifrado.',
  'fileEncrypt.error.plan': 'Falló el plan de cifrado.',
  'fileEncrypt.error.inspect': 'No se pudieron inspeccionar los archivos seleccionados.',
  'fileEncrypt.error.status': 'No se pudo leer el estado del trabajo.',
  'fileEncrypt.error.cancel': 'No se pudo cancelar el trabajo.',
  'fileEncrypt.error.openFile': 'No se pudo abrir el archivo cifrado.',
  'fileEncrypt.error.openFolder': 'No se pudo abrir la carpeta.',
} as const;
