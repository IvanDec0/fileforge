export const fileShredEs = {
  'fileShred.eyebrow': 'Borrado seguro',
  'fileShred.titleLead': 'Sobrescribe y',
  'fileShred.titleTail': 'elimina archivos',
  'fileShred.sub':
    'Sobrescribe archivos regulares con bytes aleatorios, los trunca y los elimina en su lugar. Es irreversible y se ejecuta por completo en tu equipo.',
  'fileShred.localBadge': 'Solo local',

  'fileShred.intake.title': 'Archivos',
  'fileShred.intake.sub':
    'Solo se aceptan archivos regulares. Los enlaces simbólicos y las carpetas se rechazan sin tocarlos.',
  'fileShred.intake.dropTitle': 'Suelta archivos para destruirlos',
  'fileShred.intake.dropHint': 'Cualquier tipo de archivo. Nada se sube a internet.',
  'fileShred.intake.dropAria': 'Agregar archivos para destruir',
  'fileShred.intake.choose': 'Elegir archivos',
  'fileShred.intake.clear': 'Limpiar',

  'fileShred.notice.rejectedOne': 'Se omitió {name}.',
  'fileShred.notice.rejectedMany': 'Se omitieron {count} archivos.',
  'fileShred.notice.duplicateOne': '{name} ya está en la lista.',
  'fileShred.notice.duplicateMany': '{count} archivos ya están en la lista.',

  'fileShred.warning.label': 'Acción irreversible',
  'fileShred.warning.caveat':
    'El borrado seguro sobrescribe cada archivo con bytes aleatorios, lo trunca y lo elimina. No se puede deshacer. Las SSD con TRIM, los sistemas de archivos copy-on-write o con diario, RAID, las instantáneas y las copias de seguridad pueden conservar copias; no se puede garantizar el borrado en esos sistemas.',

  'fileShred.options.title': 'Opciones de borrado',
  'fileShred.options.sub':
    'Elige cuántas pasadas de sobrescritura escribir antes del truncado y la eliminación finales.',
  'fileShred.options.badge': 'Confirmación obligatoria',
  'fileShred.passes.label': 'Pasadas de sobrescritura',
  'fileShred.passes.help':
    '1 pasada es lo predeterminado. Más pasadas escriben más datos aleatorios antes del truncado y la eliminación finales.',
  'fileShred.passes.one': '1 pasada (predeterminado)',
  'fileShred.passes.two': '2 pasadas',
  'fileShred.passes.three': '3 pasadas',

  'fileShred.helper.addFile':
    'Agrega al menos un archivo regular para previsualizar el plan de borrado.',
  'fileShred.helper.planning': 'Comprobando los archivos seleccionados…',
  'fileShred.helper.blocked':
    'Resuelve los archivos marcados antes de continuar. Los enlaces simbólicos y las carpetas nunca se tocan.',

  'fileShred.action.idle': 'Destruir archivos',
  'fileShred.action.one': 'Destruir 1 archivo',
  'fileShred.action.many': 'Destruir {count} archivos',
  'fileShred.action.busy': 'Destruyendo…',
  'fileShred.action.planning': 'Comprobando archivos…',
  'fileShred.action.cancel': 'Cancelar',

  'fileShred.preview.title': 'Vista previa',
  'fileShred.preview.sub':
    'Estos archivos exactos se sobrescribirán y eliminarán. No ocurre nada hasta que confirmes.',
  'fileShred.preview.aria': 'Vista previa del borrado',
  'fileShred.preview.empty': 'Agrega archivos para ver qué se destruirá.',
  'fileShred.preview.loading': 'Comprobando archivos…',
  'fileShred.preview.ready': 'Planificado',

  'fileShred.confirm.title': '¿Destruir archivos de forma irreversible?',
  'fileShred.confirm.body':
    'Esto sobrescribirá, truncará y eliminará {files}. No se puede deshacer.',
  'fileShred.confirm.caveat':
    'Las SSD con TRIM, los sistemas de archivos copy-on-write o con diario, RAID, las instantáneas y las copias de seguridad pueden conservar copias. Ninguna herramienta puede garantizar el borrado en esos sistemas.',
  'fileShred.confirm.cancel': 'Volver',
  'fileShred.confirm.run': 'Destruir {files}',

  'fileShred.status.waiting': 'Esperando para destruir',
  'fileShred.results.aria': 'Resultados del borrado',
  'fileShred.error.start': 'No se pudo iniciar el trabajo de borrado.',
  'fileShred.error.plan': 'No se pudo construir la vista previa del borrado.',
  'fileShred.error.inspect': 'No se pudieron inspeccionar los archivos seleccionados.',
  'fileShred.error.status': 'No se pudo leer el estado del trabajo.',
  'fileShred.error.cancel': 'No se pudo cancelar el trabajo.',
  'fileShred.error.openFile': 'No se pudo abrir el archivo.',
  'fileShred.error.openFolder': 'No se pudo abrir la carpeta.',

  'fileShred.problem.inputRequired': 'Agrega un archivo.',
  'fileShred.problem.inputNotFound': 'No se encontró este archivo.',
  'fileShred.problem.duplicateInput': 'Este archivo se agregó dos veces.',
  'fileShred.problem.symlinkRefused':
    'Se rechazan los enlaces simbólicos; el destino del enlace nunca se toca.',
  'fileShred.problem.directoryRefused':
    'Se rechazan las carpetas; el borrado solo acepta archivos regulares.',
  'fileShred.problem.notRegular': 'Este no es un archivo regular.',
  'fileShred.problem.optionInvalid': 'Revisa las opciones de borrado.',
  'fileShred.problem.passesInvalid': 'Las pasadas deben estar entre 1 y 3.',
  'fileShred.problem.planStale':
    'Los archivos cambiaron desde la vista previa. Revisa y confirma de nuevo.',
  'fileShred.problem.planMismatch':
    'El plan ya no coincide con este archivo. Vuelve a planificar el trabajo.',
  'fileShred.problem.confirmRequired':
    'Revisa la vista previa y confirma antes de destruir.',
  'fileShred.problem.sourceChanged':
    'Este archivo cambió desde la vista previa. Vuelve a planificar el trabajo.',
} as const;
