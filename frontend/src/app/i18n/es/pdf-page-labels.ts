/**
 * Página de etiquetas de páginas PDF: define o quita la numeración visible con un constructor de rangos.
 */
export const pdfPageLabelsEs = {
  'pdfPageLabels.page.eyebrow': 'PDF · Etiquetas de páginas',
  'pdfPageLabels.page.titleLead': 'Etiquetar',
  'pdfPageLabels.page.titleTail': 'páginas PDF',
  'pdfPageLabels.page.sub':
    'Define o quita los números de página que muestran los visores PDF: estilos romanos, alfabéticos o decimales, prefijos y números iniciales. El PDF se copia; el contenido y los marcadores no cambian.',
  'pdfPageLabels.page.localBadge': 'Solo local',

  'pdfPageLabels.intake.title': 'PDF',
  'pdfPageLabels.intake.sub':
    'Agrega un PDF. Cada ejecución escribe una copia <nombre>_labels.pdf sin sobrescribir.',
  'pdfPageLabels.intake.dropTitle': 'Suelta un PDF aquí',
  'pdfPageLabels.intake.dropHint': 'Un archivo PDF',
  'pdfPageLabels.intake.dropAria': 'Suelta o elige un PDF para etiquetar',
  'pdfPageLabels.intake.actionsAria': 'Acciones de selección de PDF',
  'pdfPageLabels.intake.choose': 'Elegir PDF',
  'pdfPageLabels.intake.clear': 'Limpiar',
  'pdfPageLabels.notice.rejectedOne':
    '{name} no se agregó porque no es un PDF.',
  'pdfPageLabels.notice.rejectedMany':
    '{names} no se agregaron porque no son PDF.',
  'pdfPageLabels.notice.duplicateOne': '{name} ya está en la cola.',
  'pdfPageLabels.notice.duplicateMany': 'Ya hay {count} PDF en la cola.',

  'pdfPageLabels.output.title': 'Etiquetas de páginas',
  'pdfPageLabels.output.sub':
    'Elige definir o quitar, y comprueba dónde se guardará la copia etiquetada.',
  'pdfPageLabels.output.useOriginalFolder': 'Usar la carpeta del PDF original',
  'pdfPageLabels.destination.default': 'Junto al PDF original',
  'pdfPageLabels.mode.label': 'Modo',
  'pdfPageLabels.mode.set': 'Definir etiquetas',
  'pdfPageLabels.mode.clear': 'Quitar etiquetas',
  'pdfPageLabels.mode.help.set':
    'Escribe un árbol nuevo de rangos de etiquetas. Los rangos empiezan en una página (base 1) y llegan hasta el siguiente rango o el final del documento.',
  'pdfPageLabels.mode.help.clear':
    'Elimina las etiquetas del catálogo para que los visores vuelvan a la numeración simple de páginas.',
  'pdfPageLabels.badge.set': 'Definir · {count} rango(s)',
  'pdfPageLabels.badge.clear': 'Quitar etiquetas',
  'pdfPageLabels.rows.title': 'Rangos de etiquetas',
  'pdfPageLabels.rows.sub':
    'Cada rango cubre desde su página inicial hasta el siguiente rango. Las páginas iniciales deben ser únicas y ascendentes.',
  'pdfPageLabels.rows.empty': 'Agrega al menos un rango.',
  'pdfPageLabels.rows.count': '{count} rango(s)',
  'pdfPageLabels.rows.add': 'Agregar rango',
  'pdfPageLabels.rows.remove': 'Quitar rango',
  'pdfPageLabels.rows.removeAria': 'Quitar rango {index}',
  'pdfPageLabels.rows.startPage': 'Página inicial',
  'pdfPageLabels.rows.style': 'Estilo',
  'pdfPageLabels.rows.prefix': 'Prefijo',
  'pdfPageLabels.rows.startNumber': 'Número inicial',
  'pdfPageLabels.rows.startPagePlaceholder': '1',
  'pdfPageLabels.rows.prefixPlaceholder': 'Página ',
  'pdfPageLabels.rows.startNumberPlaceholder': '1',
  'pdfPageLabels.rows.defaultPrefix': '—',

  'pdfPageLabels.style.label': 'Estilo',
  'pdfPageLabels.style.empty': 'Solo prefijo',
  'pdfPageLabels.style.D': '1, 2, 3 (decimal)',
  'pdfPageLabels.style.R': 'I, II, III (romano mayúscula)',
  'pdfPageLabels.style.r': 'i, ii, iii (romano minúscula)',
  'pdfPageLabels.style.A': 'A, B, C (alfabético mayúscula)',
  'pdfPageLabels.style.a': 'a, b, c (alfabético minúscula)',

  'pdfPageLabels.note.policy':
    'Las etiquetas de página cambian solo los números que muestran los visores; el contenido de las páginas, los marcadores y los enlaces no se modifican. Cada salida se vuelve a abrir para verificar las etiquetas antes de publicarse.',
  'pdfPageLabels.clear.note':
    'El modo quitar elimina las etiquetas existentes; las filas de rangos no se envían.',
  'pdfPageLabels.action.label': 'Actualizar etiquetas de página',
  'pdfPageLabels.action.busy': 'Actualizando…',
  'pdfPageLabels.action.cancel': 'Cancelar',
  'pdfPageLabels.helper.addOne': 'Agrega un PDF para etiquetar.',
  'pdfPageLabels.helper.tooMany':
    'Quita PDF adicionales: las etiquetas de página trabajan con un PDF a la vez.',
  'pdfPageLabels.progress.aria': 'Progreso de etiquetas de páginas',
  'pdfPageLabels.status.waiting': 'Esperando para empezar',
  'pdfPageLabels.error.start': 'No se pudo iniciar la actualización de etiquetas.',
  'pdfPageLabels.error.plan': 'No se pudo planificar la actualización de etiquetas.',
  'pdfPageLabels.error.cancel': 'No se pudo cancelar el trabajo.',
  'pdfPageLabels.error.openFile': 'No se pudo abrir el archivo.',
  'pdfPageLabels.error.openFolder': 'No se pudo abrir la carpeta.',
  'pdfPageLabels.error.status': 'No se pudo leer el estado del trabajo.',
  'pdfPageLabels.error.inspect': 'No se pudieron leer los tamaños de archivo.',
  'pdfPageLabels.error.empty': 'Agrega al menos un rango de etiquetas.',
  'pdfPageLabels.error.startPage':
    'La página inicial debe ser un número entero de 1 o mayor.',
  'pdfPageLabels.error.startPageBounds':
    'Las páginas iniciales no deben superar la cantidad de páginas del PDF ({count}).',
  'pdfPageLabels.error.styleOrPrefix':
    'Cada rango necesita un estilo o un prefijo.',
  'pdfPageLabels.error.startNumber':
    'El número inicial debe estar vacío o ser un número entero de 0 o mayor.',
  'pdfPageLabels.error.order':
    'Las páginas iniciales deben ser únicas y estar en orden ascendente.',

  'pdfPageLabels.results.title': 'Resultado de etiquetas de página',
  'pdfPageLabels.results.sub':
    'Lo que la copia verificada guarda ahora para la numeración visible.',
  'pdfPageLabels.results.outputPath': 'Salida: {path}',
  'pdfPageLabels.results.meta.set': '{ranges} rango(s) en {pages} página(s)',
  'pdfPageLabels.results.meta.clear': 'Etiquetas quitadas en {pages} página(s)',
  'pdfPageLabels.results.verdict.set': 'Etiquetas definidas',
  'pdfPageLabels.results.verdict.clear': 'Etiquetas quitadas',
  'pdfPageLabels.results.rangesTitle': 'Rangos guardados',
  'pdfPageLabels.results.rangeRow':
    'Página {startPage} · {style} · prefijo "{prefix}" · empieza en {startNumber}',
  'pdfPageLabels.results.rangeRowNoPrefix':
    'Página {startPage} · {style} · empieza en {startNumber}',
  'pdfPageLabels.results.noLabels': 'No quedan etiquetas de página en la salida.',
} as const;
