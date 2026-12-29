/**
 * Página de comparación de imágenes: comparación de píxeles con métricas e imagen de diferencias.
 */
export const imageCompareEs = {
  'imageCompare.page.eyebrow': 'Imagen · Comparar',
  'imageCompare.page.titleLead': 'Comparar',
  'imageCompare.page.titleTail': 'imágenes',
  'imageCompare.page.sub':
    'Compara una imagen base y una imagen revisada píxel por píxel con métricas MAE, RMSE, PSNR y SSIM, reporte de tamaños distintos e imagen de diferencias roja sobre blanco. Todo se ejecuta en este equipo.',
  'imageCompare.page.localBadge': 'Solo local',

  'imageCompare.intake.title': 'Imágenes',
  'imageCompare.intake.sub':
    'Agrega exactamente dos imágenes: primero la base y después la revisada.',
  'imageCompare.intake.dropTitle': 'Suelta imágenes aquí',
  'imageCompare.intake.dropHint': 'Dos imágenes: base y revisada',
  'imageCompare.intake.dropAria': 'Suelta o elige dos imágenes para comparar',
  'imageCompare.intake.actionsAria': 'Acciones de selección de imágenes',
  'imageCompare.intake.choose': 'Elegir imágenes',
  'imageCompare.intake.clear': 'Limpiar',
  'imageCompare.intake.orderHint':
    'La primera imagen es la base (original); la segunda es la copia revisada. Arrastra o usa las flechas para intercambiarlas.',
  'imageCompare.role.base': 'Base',
  'imageCompare.role.revised': 'Revisada',
  'imageCompare.notice.rejectedOne':
    '{name} no se agregó porque no es una imagen compatible.',
  'imageCompare.notice.rejectedMany':
    '{names} no se agregaron porque no son imágenes compatibles.',
  'imageCompare.notice.duplicateOne': '{name} ya está en la cola.',
  'imageCompare.notice.duplicateMany': 'Ya hay {count} imágenes en la cola.',

  'imageCompare.output.title': 'Comparación',
  'imageCompare.output.sub':
    'Define el umbral de píxel y comprueba dónde se guardará la carpeta del reporte.',
  'imageCompare.output.useOriginalFolder': 'Usar la carpeta de la imagen base',
  'imageCompare.destination.default': 'Junto a la imagen base',
  'imageCompare.field.threshold': 'Umbral de píxel',
  'imageCompare.field.thresholdHelp':
    'Diferencia por canal que la comparación ignora (0–255). Predeterminado: 24.',
  'imageCompare.error.threshold':
    'El umbral de píxel debe ser un número entero entre 0 y 255.',
  'imageCompare.note.policy':
    'La imagen base y la revisada deben tener las mismas dimensiones para compararse píxel por píxel. Un tamaño distinto se reporta como sizeMismatch sin métricas ni imagen de diferencias. La imagen PNG de diferencias solo se escribe cuando los píxeles superan el umbral.',
  'imageCompare.badge': 'Umbral {threshold}',
  'imageCompare.action.compare': 'Comparar imágenes',
  'imageCompare.action.busy': 'Comparando…',
  'imageCompare.action.cancel': 'Cancelar',
  'imageCompare.helper.addTwo': 'Agrega la imagen base y la imagen revisada.',
  'imageCompare.helper.addOneMore': 'Agrega la imagen revisada para comparar.',
  'imageCompare.helper.tooMany':
    'Quita imágenes adicionales: la comparación usa exactamente dos.',
  'imageCompare.progress.aria': 'Progreso de la comparación de imágenes',
  'imageCompare.status.waiting': 'Esperando para empezar',
  'imageCompare.error.start': 'No se pudo iniciar la comparación.',
  'imageCompare.error.plan': 'No se pudo planificar la comparación.',
  'imageCompare.error.cancel': 'No se pudo cancelar el trabajo.',
  'imageCompare.error.openFile': 'No se pudo abrir el archivo.',
  'imageCompare.error.openFolder': 'No se pudo abrir la carpeta.',
  'imageCompare.error.status': 'No se pudo leer el estado del trabajo.',
  'imageCompare.error.inspect': 'No se pudieron leer los tamaños de archivo.',

  'imageCompare.results.title': 'Reporte de comparación',
  'imageCompare.results.sub':
    'Métricas, dimensiones y ruta de diferencias del report.json generado.',
  'imageCompare.results.meta':
    'Umbral {threshold} · base {baseWidth}×{baseHeight} · revisada {revisedWidth}×{revisedHeight}',
  'imageCompare.results.baseFallback': 'Imagen base',
  'imageCompare.results.revisedFallback': 'Imagen revisada',
  'imageCompare.results.verdict.identical': 'Idénticas',
  'imageCompare.results.verdict.different': 'Se encontraron diferencias',
  'imageCompare.results.verdict.mismatch': 'Tamaños distintos',
  'imageCompare.results.reportPath': 'Reporte: {path}',
  'imageCompare.results.originalSizes':
    'Base {baseWidth}×{baseHeight} px · revisada {revisedWidth}×{revisedHeight} px',
  'imageCompare.results.warnings': 'Advertencias',
  'imageCompare.results.identicalNote':
    'Ningún píxel supera el umbral; no se escribió imagen de diferencias.',

  'imageCompare.metrics.mae': 'MAE',
  'imageCompare.metrics.rmse': 'RMSE',
  'imageCompare.metrics.psnr': 'PSNR',
  'imageCompare.metrics.ssim': 'SSIM',
  'imageCompare.metrics.diffPixels': 'Píxeles diferentes',
  'imageCompare.metrics.diffRatio': 'Proporción diferente',
  'imageCompare.metrics.bounds': 'Límites de diferencia',
  'imageCompare.metrics.boundsValue': 'x {x}, y {y}, {width}×{height} px',
  'imageCompare.metrics.infinite': '∞ (idénticas)',
  'imageCompare.metrics.diffImage': 'Imagen de diferencias: {path}',
} as const;
