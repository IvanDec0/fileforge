export const fileSplitEs = {
  'fileSplit.eyebrow': 'Dividir',
  'fileSplit.titleLead': 'Dividir archivos en',
  'fileSplit.titleTail': 'partes numeradas',
  'fileSplit.sub':
    'Corta archivos en piezas numeradas .partNNN con un manifiesto SHA-256 determinista. La salida se prepara y verifica antes de publicarse.',
  'fileSplit.localBadge': 'Solo local',

  'fileSplit.intake.title': 'Archivos',
  'fileSplit.intake.sub':
    'Se puede dividir cualquier archivo regular. Las carpetas y los enlaces simbólicos se rechazan.',
  'fileSplit.intake.dropTitle': 'Suelta archivos para dividir',
  'fileSplit.intake.dropHint': 'Cualquier tipo de archivo. Nada se sube a internet.',
  'fileSplit.intake.dropAria': 'Agregar archivos para dividir',
  'fileSplit.intake.choose': 'Elegir archivos',
  'fileSplit.intake.clear': 'Limpiar',

  'fileSplit.notice.rejectedOne': 'Se omitió {name}.',
  'fileSplit.notice.rejectedMany': 'Se omitieron {count} archivos.',
  'fileSplit.notice.duplicateOne': '{name} ya está en la lista.',
  'fileSplit.notice.duplicateMany': '{count} archivos ya están en la lista.',

  'fileSplit.formatInfo':
    'Cada archivo se guarda en su propia carpeta <nombre>_parts como piezas <base>.partNNN y un manifiesto <base>.parts.json con el nombre original, el tamaño, el SHA-256 y el tamaño de cada parte.',

  'fileSplit.options.title': 'Opciones de división',
  'fileSplit.options.sub':
    'Elige el tamaño de cada parte. Las partes nunca sobrescriben archivos existentes.',
  'fileSplit.options.badge': 'Manifiesto verificado',
  'fileSplit.partSize.label': 'Tamaño de parte',
  'fileSplit.partSize.help':
    'Entre 1 KB y 8 GB, con un máximo de 10.000 partes por archivo.',
  'fileSplit.partSize.unitLabel': 'Unidad',
  'fileSplit.partSize.unit.KB': 'KB',
  'fileSplit.partSize.unit.MB': 'MB',
  'fileSplit.partSize.invalid': 'Ingresa un tamaño de parte positivo.',
  'fileSplit.partSize.tooSmall': 'El tamaño de parte debe ser de al menos 1 KB.',
  'fileSplit.partSize.tooLarge':
    'El tamaño de parte puede ser de hasta 8 GB (8192 MB).',
  'fileSplit.partSize.approximate':
    'Aproximadamente {count} partes entre los archivos seleccionados.',
  'fileSplit.partSize.selected': '{size} por parte',

  'fileSplit.helper.addFile': 'Agrega al menos un archivo para dividir.',
  'fileSplit.helper.invalidPartSize': 'Corrige el tamaño de parte antes de planificar.',
  'fileSplit.helper.overLimit': 'Divide como máximo 100 archivos por trabajo.',

  'fileSplit.destination.default': 'Junto a cada original',
  'fileSplit.destination.original': 'Junto a cada original',
  'fileSplit.plan.title': 'Salida de división',
  'fileSplit.plan.sub':
    'Cada archivo se escribe en una carpeta a prueba de colisiones y se verifica antes de publicarse.',

  'fileSplit.action.idle': 'Dividir archivos',
  'fileSplit.action.one': 'Dividir 1 archivo',
  'fileSplit.action.many': 'Dividir {count} archivos',
  'fileSplit.action.busy': 'Dividiendo…',
  'fileSplit.action.planning': 'Planificando…',
  'fileSplit.action.cancel': 'Cancelar',

  'fileSplit.status.waiting': 'Esperando para dividir',
  'fileSplit.results.aria': 'Resultados de la división',
  'fileSplit.error.start': 'No se pudo iniciar el trabajo de división.',
  'fileSplit.error.plan': 'Falló el plan de división.',
  'fileSplit.error.inspect': 'No se pudieron inspeccionar los archivos seleccionados.',
  'fileSplit.error.status': 'No se pudo leer el estado del trabajo.',
  'fileSplit.error.cancel': 'No se pudo cancelar el trabajo.',
  'fileSplit.error.openFile': 'No se pudo abrir la carpeta dividida.',
  'fileSplit.error.openFolder': 'No se pudo abrir la carpeta dividida.',
} as const;
