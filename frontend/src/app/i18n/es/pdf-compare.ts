/**
 * Página de comparación de PDF: comparación de texto y visual con dos entradas y reporte JSON.
 */
export const pdfCompareEs = {
  'pdfCompare.page.eyebrow': 'PDF · Comparar',
  'pdfCompare.page.titleLead': 'Comparar',
  'pdfCompare.page.titleTail': 'PDF',
  'pdfCompare.page.sub':
    'Compara un PDF original y uno revisado página por página con diferencias de texto por línea, métricas visuales de píxeles e imágenes de diferencias resaltadas. Todo se ejecuta en este equipo.',
  'pdfCompare.page.localBadge': 'Solo local',

  'pdfCompare.intake.title': 'PDF',
  'pdfCompare.intake.sub':
    'Agrega exactamente dos PDF: primero el original y después el revisado.',
  'pdfCompare.intake.dropTitle': 'Suelta PDF aquí',
  'pdfCompare.intake.dropHint': 'Dos archivos PDF: original y revisado',
  'pdfCompare.intake.dropAria': 'Suelta o elige dos PDF para comparar',
  'pdfCompare.intake.actionsAria': 'Acciones de selección de PDF',
  'pdfCompare.intake.choose': 'Elegir PDF',
  'pdfCompare.intake.clear': 'Limpiar',
  'pdfCompare.intake.orderHint':
    'El primer PDF es el original (base); el segundo es la copia revisada. Arrastra o usa las flechas para intercambiarlos.',
  'pdfCompare.role.original': 'Original',
  'pdfCompare.role.revised': 'Revisado',
  'pdfCompare.notice.rejectedOne':
    '{name} no se agregó porque no es un PDF.',
  'pdfCompare.notice.rejectedMany':
    '{names} no se agregaron porque no son PDF.',
  'pdfCompare.notice.duplicateOne': '{name} ya está en la cola.',
  'pdfCompare.notice.duplicateMany': 'Ya hay {count} PDF en la cola.',

  'pdfCompare.output.title': 'Comparación',
  'pdfCompare.output.sub':
    'Elige el modo de comparación y las opciones, y comprueba dónde se guardará la carpeta del reporte.',
  'pdfCompare.output.useOriginalFolder': 'Usar la carpeta del PDF original',
  'pdfCompare.destination.default': 'Junto al PDF original',
  'pdfCompare.mode.label': 'Modo',
  'pdfCompare.mode.text': 'Texto',
  'pdfCompare.mode.visual': 'Visual',
  'pdfCompare.mode.both': 'Texto + visual',
  'pdfCompare.mode.help.text':
    'Extrae el texto por página con pdftotext -layout y compara líneas; no renderiza.',
  'pdfCompare.mode.help.visual':
    'Renderiza las páginas con pdftoppm y compara píxeles con go-vips; no extrae texto.',
  'pdfCompare.mode.help.both':
    'Ejecuta la diferencia de texto por línea y la comparación visual de píxeles.',
  'pdfCompare.field.dpi': 'DPI visual',
  'pdfCompare.field.dpiHelp':
    'Resolución de renderizado para la comparación visual (72–200 DPI). Predeterminado: 120.',
  'pdfCompare.field.threshold': 'Umbral de píxel',
  'pdfCompare.field.thresholdHelp':
    'Diferencia por canal que la comparación visual ignora (0–255). Predeterminado: 24.',
  'pdfCompare.field.ignoreWhitespace': 'Ignorar diferencias de espacios',
  'pdfCompare.field.ignoreWhitespaceHelp':
    'Colapsa secuencias de espacios y recorta los extremos de cada línea antes de comparar el texto.',
  'pdfCompare.error.dpi':
    'El DPI visual debe ser un número entero entre 72 y 200.',
  'pdfCompare.error.threshold':
    'El umbral de píxel debe ser un número entero entre 0 y 255.',
  'pdfCompare.note.policy':
    'Las páginas se emparejan por número de página. Los tamaños distintos se rellenan con blanco arriba a la izquierda antes de comparar píxeles; las páginas sobrantes se reportan como agregadas o eliminadas. Las imágenes PNG de diferencias solo se escriben para páginas con píxeles cambiados.',
  'pdfCompare.badge.mode.text': 'Diferencia de texto',
  'pdfCompare.badge.mode.visual': 'Diferencia visual',
  'pdfCompare.badge.mode.both': 'Texto + visual',
  'pdfCompare.action.idle': 'Comparar PDF',
  'pdfCompare.action.compare': 'Comparar PDF',
  'pdfCompare.action.busy': 'Comparando…',
  'pdfCompare.action.cancel': 'Cancelar',
  'pdfCompare.helper.addTwo': 'Agrega el PDF original y el PDF revisado.',
  'pdfCompare.helper.addOneMore': 'Agrega el PDF revisado para comparar.',
  'pdfCompare.helper.tooMany':
    'Quita PDF adicionales: la comparación usa exactamente dos.',
  'pdfCompare.progress.aria': 'Progreso de la comparación de PDF',
  'pdfCompare.status.waiting': 'Esperando para empezar',
  'pdfCompare.error.start': 'No se pudo iniciar la comparación.',
  'pdfCompare.error.plan': 'No se pudo planificar la comparación.',
  'pdfCompare.error.cancel': 'No se pudo cancelar el trabajo.',
  'pdfCompare.error.openFile': 'No se pudo abrir el archivo.',
  'pdfCompare.error.openFolder': 'No se pudo abrir la carpeta.',
  'pdfCompare.error.status': 'No se pudo leer el estado del trabajo.',
  'pdfCompare.error.inspect': 'No se pudieron leer los tamaños de archivo.',

  'pdfCompare.results.title': 'Reporte de comparación',
  'pdfCompare.results.sub':
    'Bloques de texto por página y métricas visuales del report.json generado.',
  'pdfCompare.results.meta': '{mode} · {dpi} DPI · páginas {pages}',
  'pdfCompare.results.originalFallback': 'PDF original',
  'pdfCompare.results.revisedFallback': 'PDF revisado',
  'pdfCompare.results.verdict.identical': 'Idénticos',
  'pdfCompare.results.verdict.different': 'Se encontraron diferencias',
  'pdfCompare.results.reportPath': 'Reporte: {path}',
  'pdfCompare.results.summary.compared': '{count} comparadas',
  'pdfCompare.results.summary.added': '{count} agregadas',
  'pdfCompare.results.summary.removed': '{count} eliminadas',
  'pdfCompare.results.summary.textChanged': '{count} páginas de texto',
  'pdfCompare.results.summary.visualChanged': '{count} páginas visuales',
  'pdfCompare.results.summary.sizeMismatch': '{count} tamaños distintos',
  'pdfCompare.results.summary.diffImages': '{count} imágenes de diferencias',
  'pdfCompare.results.warnings': 'Advertencias',

  'pdfCompare.page.title': 'Página {page}',
  'pdfCompare.page.status.identical': 'Idéntica',
  'pdfCompare.page.status.changed': 'Cambiada',
  'pdfCompare.page.status.added': 'Agregada en el revisado',
  'pdfCompare.page.status.removed': 'Eliminada del original',
  'pdfCompare.page.unchangedNote': 'Sin diferencias de texto ni visuales.',
  'pdfCompare.page.addedNote':
    'Esta página existe solo en el PDF revisado; no se comparó.',
  'pdfCompare.page.removedNote':
    'Esta página existe solo en el PDF original; no se comparó.',
  'pdfCompare.page.textTitle': 'Diferencia de texto',
  'pdfCompare.page.visualTitle': 'Diferencia visual',
  'pdfCompare.page.textLines':
    '{base} líneas originales · {revised} líneas revisadas',
  'pdfCompare.page.truncated':
    'El reporte guardó solo una parte de esta diferencia porque superó los límites de tamaño.',
  'pdfCompare.page.warnings': 'Advertencias de la página',

  'pdfCompare.hunk.kind.added': 'Agregado',
  'pdfCompare.hunk.kind.removed': 'Eliminado',
  'pdfCompare.hunk.kind.changed': 'Cambiado',
  'pdfCompare.hunk.range.revised': 'Revisado {range}',
  'pdfCompare.hunk.range.original': 'Original {range}',
  'pdfCompare.hunk.range.both': 'Original {original} · Revisado {revised}',
  'pdfCompare.hunk.originalColumn': 'Original',
  'pdfCompare.hunk.revisedColumn': 'Revisado',

  'pdfCompare.metrics.mae': 'MAE',
  'pdfCompare.metrics.rmse': 'RMSE',
  'pdfCompare.metrics.psnr': 'PSNR',
  'pdfCompare.metrics.ssim': 'SSIM',
  'pdfCompare.metrics.diffPixels': 'Píxeles diferentes',
  'pdfCompare.metrics.diffRatio': 'Proporción diferente',
  'pdfCompare.metrics.bounds': 'Límites de diferencia',
  'pdfCompare.metrics.boundsValue': 'x {x}, y {y}, {width}×{height} px',
  'pdfCompare.metrics.infinite': '∞ (idénticas)',
  'pdfCompare.metrics.sizeMismatch':
    'Los tamaños difieren: original {baseWidth}×{baseHeight} px, revisado {revisedWidth}×{revisedHeight} px; se compararon sobre un lienzo blanco de {width}×{height} px.',
  'pdfCompare.metrics.diffImage': 'Imagen de diferencias: {path}',
} as const;
