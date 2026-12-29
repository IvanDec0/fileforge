export const imageEraseEs = {
  'imageErase.page.eyebrow': 'IMAGEN',
  'imageErase.page.titleLead': 'Borrar',
  'imageErase.page.titleTail': 'objetos',
  'imageErase.page.sub':
    'Borra objetos de una foto localmente con el modelo fijado de inpainting LaMa. Dibuja rectángulos sobre lo que quieres eliminar; todo permanece en este equipo.',
  'imageErase.page.localBadge': 'Solo local',
  'imageErase.pack.engineFallback': 'Motor de borrado de objetos',
  'imageErase.pack.modelFallback': 'Modelo de borrado de objetos',
  'imageErase.pack.checkErrorTitle':
    'No se pudo comprobar el paquete de borrado de objetos.',
  'imageErase.pack.checkErrorDetail':
    'Vuelve a comprobar el paquete o ejecuta Instalar / reparar en Ajustes.',
  'imageErase.pack.needsRepairTitle':
    'El paquete de borrado de objetos necesita reparación.',
  'imageErase.pack.missingTitle':
    'El paquete de borrado de objetos no está instalado.',
  'imageErase.pack.detail':
    'Descarga una vez el modelo de inpainting LaMa ({size}) y reutiliza el motor ONNX compartido; todo se ejecuta en este equipo.',
  'imageErase.pack.size': 'unos 208 MB',
  'imageErase.pack.install': 'Instalar paquete de borrado (modelo de {size})',
  'imageErase.pack.installFailed':
    'No se pudo iniciar la instalación del paquete de borrado de objetos. Inténtalo de nuevo o usa Ajustes.',
  'imageErase.pack.cancel': 'Cancelar instalación',
  'imageErase.pack.cancelling': 'Cancelando…',
  'imageErase.pack.progressAria':
    'Progreso de instalación del paquete de borrado de objetos',
  'imageErase.pack.badge.checking': 'Comprobando paquete…',
  'imageErase.pack.badge.ready': 'Paquete listo',
  'imageErase.pack.badge.missing': 'Paquete ausente',
  'imageErase.pack.openSettings': 'Abrir Ajustes',
  'imageErase.pack.recheck': 'Comprobar de nuevo',
  'imageErase.pack.rechecking': 'Comprobando…',
  'imageErase.intake.title': 'Foto',
  'imageErase.intake.sub': 'Arrastra una foto o elígela desde tu equipo.',
  'imageErase.intake.dropTitle': 'Arrastra una foto aquí',
  'imageErase.intake.dropAria':
    'Arrastra o elige una foto para borrar objetos',
  'imageErase.intake.actionsAria': 'Acciones de selección de foto',
  'imageErase.intake.choose': 'Elegir imagen',
  'imageErase.intake.clear': 'Vaciar',
  'imageErase.notice.onlyOne':
    'Solo se puede borrar una imagen a la vez.',
  'imageErase.notice.unsupported':
    'Solo se admiten imágenes PNG, JPG y WebP.',
  'imageErase.canvas.title': 'Regiones de máscara',
  'imageErase.canvas.sub':
    'Arrastra sobre la foto para dibujar rectángulos sobre los objetos que quieres borrar. Solo regiones rectangulares; las máscaras de pincel o mano alzada aún no están disponibles.',
  'imageErase.canvas.overlayAria':
    'Regiones de borrado superpuestas sobre la foto',
  'imageErase.canvas.sourceAlt': 'Foto de la que borrar objetos',
  'imageErase.canvas.loadingTitle': 'Cargando vista previa…',
  'imageErase.canvas.loadingBody': 'Leyendo la foto localmente.',
  'imageErase.canvas.emptyTitle': 'Ninguna foto seleccionada',
  'imageErase.canvas.emptyBody':
    'Añade una foto PNG, JPG o WebP para dibujar regiones de borrado.',
  'imageErase.canvas.unavailableTitle': 'Vista previa no disponible',
  'imageErase.canvas.error.preview':
    'No se pudo cargar la vista previa de la foto.',
  'imageErase.regions.title': 'Regiones',
  'imageErase.regions.sub':
    'Hasta 20 rectángulos. Los píxeles fuera de ellos quedan exactamente igual.',
  'imageErase.regions.listAria': 'Regiones de borrado',
  'imageErase.regions.emptyTitle': 'Aún no hay regiones',
  'imageErase.regions.emptyBody':
    'Arrastra sobre la foto para dibujar un rectángulo alrededor del objeto.',
  'imageErase.regions.detail': '{x} %, {y} % · {width} % × {height} %',
  'imageErase.regions.remove': 'Eliminar región {index}',
  'imageErase.regions.undo': 'Deshacer última',
  'imageErase.regions.undoAria': 'Eliminar la última región de borrado',
  'imageErase.regions.clear': 'Vaciar todas',
  'imageErase.regions.clearAria': 'Eliminar todas las regiones de borrado',
  'imageErase.regions.limit':
    'Se admiten como máximo 20 regiones. Elimina una antes de dibujar otra.',
  'imageErase.output.title': 'Salida',
  'imageErase.output.sub':
    'Revisa las regiones y dónde se guarda el archivo nuevo.',
  'imageErase.cause.title': 'Relleno generativo',
  'imageErase.cause.body':
    'El borrado reconstruye la zona seleccionada y puede alterar la textura cercana o inventar detalles. Revisa el resultado y conserva la foto original.',
  'imageErase.note.title': 'Una descarga y luego sin conexión',
  'imageErase.note.body':
    'El modelo LaMa (unos 208 MB) se descarga una sola vez en la configuración inicial o desde Ajustes → Herramientas y modelos y se verifica con su suma de comprobación; se reutiliza el motor ONNX compartido. La inferencia se ejecuta localmente con ONNX Runtime; no se sube nada. Las salidas se llaman <name>_erased.<ext>.',
  'imageErase.note.limit':
    'Esta versión borra regiones rectangulares en una sola foto PNG, JPG o WebP (hasta 64 MP): las máscaras de pincel o mano alzada y el borrado de video aún no están disponibles.',
  'imageErase.note.license':
    'LaMa es Apache-2.0 y se entrenó con Places2, cuyos términos de conjunto de datos son académicos; la suma de comprobación fijada determina exactamente qué exportación se descarga.',
  'imageErase.helper.addImage': 'Añade una foto.',
  'imageErase.helper.drawRegion':
    'Dibuja al menos un rectángulo sobre la foto para borrar.',
  'imageErase.helper.checking': 'Comprobando el paquete de borrado de objetos…',
  'imageErase.helper.notReady':
    'El motor o el modelo de borrado de objetos no están instalados. Usa Instalar paquete de borrado arriba.',
  'imageErase.action.erase': 'Borrar objetos',
  'imageErase.action.erasing': 'Borrando…',
  'imageErase.action.cancel': 'Cancelar',
  'imageErase.destination.original': 'Junto a la foto',
  'imageErase.progress.aria': 'Progreso del borrado de objetos',
  'imageErase.status.waiting': 'Esperando para empezar',
  'imageErase.error.start': 'No se pudo iniciar el borrado de objetos.',
  'imageErase.error.plan': 'No se pudo planificar la salida.',
  'imageErase.error.cancel': 'No se pudo cancelar el trabajo.',
  'imageErase.error.openFile': 'No se pudo abrir el archivo.',
  'imageErase.error.openFolder': 'No se pudo abrir la carpeta.',
  'imageErase.error.status': 'No se pudo leer el estado del trabajo.',
  'imageErase.error.inspect': 'No se pudieron leer los tamaños de archivo.',
} as const;
