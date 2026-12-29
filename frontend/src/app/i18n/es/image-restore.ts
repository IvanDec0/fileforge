export const imageRestoreEs = {
  'imageRestore.page.eyebrow': 'IMAGEN',
  'imageRestore.page.titleLead': 'Restaurar',
  'imageRestore.page.titleTail': 'rostros',
  'imageRestore.page.sub':
    'Restaura rostros en fotos localmente con modelos ONNX fijados. La detección y la restauración permanecen en este equipo.',
  'imageRestore.page.localBadge': 'Solo local',
  'imageRestore.pack.engineFallback': 'Motor de restauración de rostros',
  'imageRestore.pack.modelFallback': 'Modelo de restauración de rostros',
  'imageRestore.pack.detectorFallback': 'Modelo de detección de rostros',
  'imageRestore.pack.checkErrorTitle':
    'No se pudo comprobar el paquete de restauración de rostros.',
  'imageRestore.pack.checkErrorDetail':
    'Vuelve a comprobar el paquete o ejecuta Instalar / reparar en Ajustes.',
  'imageRestore.pack.needsRepairTitle':
    'El paquete de restauración de rostros necesita reparación.',
  'imageRestore.pack.missingTitle':
    'El paquete de restauración de rostros no está instalado.',
  'imageRestore.pack.detail':
    'Descarga una vez el modelo de restauración de rostros y reutiliza el modelo de detección de rostros ({size}) y se ejecuta por completo en este equipo.',
  'imageRestore.pack.size': 'unos 148 MB',
  'imageRestore.pack.install':
    'Instalar paquete de restauración (modelo de {size})',
  'imageRestore.pack.installFailed':
    'No se pudo iniciar la instalación del paquete de restauración de rostros. Inténtalo de nuevo o usa Ajustes.',
  'imageRestore.pack.cancel': 'Cancelar instalación',
  'imageRestore.pack.cancelling': 'Cancelando…',
  'imageRestore.pack.progressAria':
    'Progreso de instalación del paquete de restauración de rostros',
  'imageRestore.pack.badge.checking': 'Comprobando paquete…',
  'imageRestore.pack.badge.ready': 'Paquete listo',
  'imageRestore.pack.badge.missing': 'Paquete ausente',
  'imageRestore.pack.openSettings': 'Abrir Ajustes',
  'imageRestore.pack.recheck': 'Comprobar de nuevo',
  'imageRestore.pack.rechecking': 'Comprobando…',
  'imageRestore.intake.title': 'Fotos',
  'imageRestore.intake.sub': 'Arrastra fotos o elígelas desde tu equipo.',
  'imageRestore.intake.dropTitle': 'Arrastra fotos aquí',
  'imageRestore.intake.dropAria': 'Arrastra o elige fotos para restaurar',
  'imageRestore.intake.actionsAria': 'Acciones de selección de fotos',
  'imageRestore.intake.choose': 'Elegir archivos',
  'imageRestore.intake.clear': 'Vaciar',
  'imageRestore.intake.batchNote': 'Se aplica la misma mezcla a todas las fotos.',
  'imageRestore.notice.filesOne': 'No se agregó 1 archivo.',
  'imageRestore.notice.filesMany': 'No se agregaron {count} archivos.',
  'imageRestore.notice.extensionOne': 'El formato {extension} no es compatible.',
  'imageRestore.notice.extensionsMany':
    'Los formatos {head} y {tail} no son compatibles.',
  'imageRestore.output.title': 'Salida',
  'imageRestore.output.sub':
    'Elige cuánto se mezclan los rostros restaurados y dónde se guardan los archivos nuevos.',
  'imageRestore.field.blend': 'Mezcla',
  'imageRestore.field.blendAria':
    'Intensidad de mezcla de la restauración de rostros',
  'imageRestore.field.blendHelp':
    'Cuánto del rostro restaurado se mezcla sobre el original, de 0 % (píxeles originales) a 100 % (totalmente restaurado). 70 % conserva parte de la textura original.',
  'imageRestore.cause.title': 'Reconstrucción generativa',
  'imageRestore.cause.body':
    'La restauración reconstruye detalles faciales y puede cambiar la identidad de una persona o inventar detalles. Revisa cada resultado y conserva la foto original. Una mezcla del 70 % es un valor predeterminado conservador.',
  'imageRestore.note.title': 'Una descarga y luego sin conexión',
  'imageRestore.note.body':
    'El modelo RestoreFormer++ (unos 148 MB) se descarga una sola vez en la configuración inicial o desde Ajustes → Herramientas y modelos y se verifica con su suma de comprobación; se reutilizan el motor ONNX compartido y el modelo de detección de rostros. La inferencia se ejecuta localmente con ONNX Runtime; no se sube nada. Las salidas se llaman <name>_restored.<ext>.',
  'imageRestore.note.limit':
    'En esta versión solo se restauran rostros: todavía no hay reducción de ruido, eliminación de arañazos, borrado de objetos ni colorización. Solo se admiten fotos PNG, JPG y WebP (hasta 64 MP).',
  'imageRestore.helper.addImage': 'Añade al menos una foto.',
  'imageRestore.helper.checking':
    'Comprobando el paquete de restauración de rostros…',
  'imageRestore.helper.notReady':
    'El motor o los modelos de restauración de rostros no están instalados. Usa Instalar paquete de restauración arriba.',
  'imageRestore.action.restore': 'Restaurar rostros',
  'imageRestore.action.restoreOne': 'Restaurar 1 foto',
  'imageRestore.action.restoreMany': 'Restaurar {count} fotos',
  'imageRestore.action.restoring': 'Restaurando…',
  'imageRestore.action.cancel': 'Cancelar',
  'imageRestore.destination.original': 'Junto a cada foto',
  'imageRestore.progress.aria': 'Progreso de la restauración de rostros',
  'imageRestore.status.waiting': 'Esperando para empezar',
  'imageRestore.error.start': 'No se pudo iniciar la restauración de rostros.',
  'imageRestore.error.plan': 'No se pudo planificar la salida.',
  'imageRestore.error.cancel': 'No se pudo cancelar el trabajo.',
  'imageRestore.error.openFile': 'No se pudo abrir el archivo.',
  'imageRestore.error.openFolder': 'No se pudo abrir la carpeta.',
  'imageRestore.error.status': 'No se pudo leer el estado del trabajo.',
  'imageRestore.error.inspect': 'No se pudieron leer los tamaños de archivo.',
} as const;
