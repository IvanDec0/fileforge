export const fileJoinEs = {
  'fileJoin.eyebrow': 'Unir',
  'fileJoin.titleLead': 'Unir partes en',
  'fileJoin.titleTail': 'un archivo',
  'fileJoin.sub':
    'Une las piezas .partNNN en un solo archivo. Un manifiesto .parts.json junto a las partes restaura el nombre original y verifica el SHA-256.',
  'fileJoin.localBadge': 'Solo local',

  'fileJoin.intake.title': 'Archivos de parte',
  'fileJoin.intake.sub':
    'Elige cualquier pieza .partNNN; las partes hermanas se descubren automáticamente desde .part001.',
  'fileJoin.intake.dropTitle': 'Suelta un archivo .partNNN para unir',
  'fileJoin.intake.dropHint':
    'Elige cualquier parte del mismo conjunto. Nada se sube a internet.',
  'fileJoin.intake.dropAria': 'Agregar un archivo de parte para unir',
  'fileJoin.intake.choose': 'Elegir archivo de parte',
  'fileJoin.intake.clear': 'Limpiar',

  'fileJoin.notice.rejectedOne': 'Se omitió {name}.',
  'fileJoin.notice.rejectedMany': 'Se omitieron {count} archivos.',
  'fileJoin.notice.duplicateOne': '{name} ya está en la lista.',
  'fileJoin.notice.duplicateMany': '{count} archivos ya están en la lista.',

  'fileJoin.formatInfo':
    'Las partes deben estar numeradas de forma contigua desde .part001 en la misma carpeta. Si existe el manifiesto, se verifican el nombre original y el SHA-256 antes de publicar; sin él, solo se verifican tamaños y contigüidad.',

  'fileJoin.options.title': 'Opciones de unión',
  'fileJoin.options.sub':
    'El nombre de salida sale del manifiesto o del nombre de la parte cuando no hay manifiesto.',
  'fileJoin.options.badge': 'Partes contiguas',

  'fileJoin.destination.default': 'Junto a las partes',
  'fileJoin.destination.original': 'Junto a las partes',
  'fileJoin.plan.title': 'Archivo unido',
  'fileJoin.plan.sub':
    'La salida se prepara, se verifica y se publica sin sobrescribir archivos existentes.',

  'fileJoin.helper.addFile': 'Agrega un archivo .partNNN para planificar la unión.',
  'fileJoin.helper.oneFile':
    'Selecciona exactamente un archivo de parte; sus hermanas se descubren automáticamente.',
  'fileJoin.helper.planning': 'Comprobando las partes…',

  'fileJoin.action.idle': 'Unir partes',
  'fileJoin.action.one': 'Unir partes',
  'fileJoin.action.busy': 'Uniendo…',
  'fileJoin.action.planning': 'Planificando…',
  'fileJoin.action.cancel': 'Cancelar',

  'fileJoin.status.waiting': 'Esperando para unir',
  'fileJoin.results.aria': 'Resultados de la unión',
  'fileJoin.error.start': 'No se pudo iniciar el trabajo de unión.',
  'fileJoin.error.plan': 'Falló el plan de unión.',
  'fileJoin.error.inspect': 'No se pudo inspeccionar el archivo seleccionado.',
  'fileJoin.error.status': 'No se pudo leer el estado del trabajo.',
  'fileJoin.error.cancel': 'No se pudo cancelar el trabajo.',
  'fileJoin.error.openFile': 'No se pudo abrir el archivo unido.',
  'fileJoin.error.openFolder': 'No se pudo abrir la carpeta.',
} as const;
