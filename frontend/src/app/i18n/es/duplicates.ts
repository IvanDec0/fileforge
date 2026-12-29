export const duplicatesEs = {
  'duplicates.page.eyebrow': 'Biblioteca',
  'duplicates.page.titleLead': 'Analiza tu',
  'duplicates.page.titleTail': 'biblioteca',
  'duplicates.page.sub':
    'Lee carpetas para encontrar duplicados exactos, imágenes y videos similares, archivos grandes o dañados y candidatos de limpieza como archivos vacíos, carpetas vacías, archivos temporales, enlaces simbólicos rotos o extensiones incorrectas. Los análisis nunca modifican archivos; una limpieza explícita mueve los elementos seleccionados a la papelera de la aplicación, que se puede deshacer.',
  'duplicates.page.readOnlyBadge': 'Solo lectura',
  'duplicates.mode.label': 'Qué buscar',
  'duplicates.mode.exact': 'Duplicados exactos',
  'duplicates.mode.exactHint':
    'Archivos con contenido idéntico byte a byte, agrupados por SHA-256.',
  'duplicates.mode.similarImages': 'Imágenes similares',
  'duplicates.mode.similarImagesHint':
    'Imágenes que sobreviven a un cambio de tamaño o a una recompresión, agrupadas por un hash perceptual de 64 bits.',
  'duplicates.mode.similarVideos': 'Videos similares',
  'duplicates.mode.similarVideosHint':
    'Videos con fotogramas muestreados coincidentes, incluidas copias recortadas o recodificadas.',
  'duplicates.mode.bigFiles': 'Archivos grandes',
  'duplicates.mode.bigFilesHint':
    'Los archivos más grandes con un resumen de tamaño por carpeta.',
  'duplicates.mode.brokenFiles': 'Archivos dañados',
  'duplicates.mode.brokenFilesHint':
    'Archivos que fallan su prueba de decodificación, con un motivo tipado por cada fallo.',
  'duplicates.mode.emptyFiles': 'Archivos vacíos',
  'duplicates.mode.emptyFilesHint':
    'Archivos regulares de tamaño 0. Se omiten carpetas y enlaces simbólicos.',
  'duplicates.mode.emptyFolders': 'Carpetas vacías',
  'duplicates.mode.emptyFoldersHint':
    'Carpetas anidadas sin archivos ni subcarpetas no vacías, de la más profunda a la más superficial. La carpeta raíz analizada nunca se informa.',
  'duplicates.mode.temporaryFiles': 'Archivos temporales',
  'duplicates.mode.temporaryFilesHint':
    'Archivos cuyos nombres terminan en .tmp, .temp, .bak, .old, .part, .partial, .crdownload, .download, ~ o .swp.',
  'duplicates.mode.invalidSymlinks': 'Enlaces simbólicos rotos',
  'duplicates.mode.invalidSymlinksHint':
    'Enlaces simbólicos cuyo destino no se puede resolver (roto o en bucle). Nunca se siguen los enlaces.',
  'duplicates.mode.badExtensions': 'Extensión incorrecta',
  'duplicates.mode.badExtensionsHint':
    'Archivos cuyos primeros bytes identifican un formato conocido que no coincide con su extensión.',
  'duplicates.form.title': 'Nuevo análisis',
  'duplicates.form.subtitle':
    'Las carpetas se leen una vez. El análisis nunca escribe en ellas.',
  'duplicates.form.folders': 'Carpetas',
  'duplicates.form.noFolders':
    'Todavía no hay carpetas. Agrega al menos una carpeta para analizar.',
  'duplicates.form.addFolder': 'Agregar carpeta',
  'duplicates.form.removeFolder': 'Quitar {path} del análisis',
  'duplicates.form.remove': 'Quitar',
  'duplicates.form.recursive': 'Incluir subcarpetas',
  'duplicates.form.recursiveHelp':
    'Recorre cada subcarpeta de las carpetas de arriba. Los archivos ocultos y los nombres temporales siempre se omiten.',
  'duplicates.form.minSize': 'Tamaño mínimo de archivo (KiB)',
  'duplicates.form.minSizePlaceholder': '4',
  'duplicates.form.minSizeHelp':
    'Los archivos más chicos se omiten. Déjalo vacío para usar el valor del modo (4 KiB para duplicados exactos, 0 para los demás análisis).',
  'duplicates.form.threshold': 'Umbral de similitud',
  'duplicates.form.thresholdValue': '{distance} bits',
  'duplicates.threshold.live':
    'Los valores más altos agrupan más archivos, incluidos falsos positivos. Revisa cada grupo antes de actuar.',
  'duplicates.threshold.high':
    'Este umbral es alto para un hash de 64 bits: imágenes no relacionadas pueden caer en el mismo grupo. Revisa cada miembro.',
  'duplicates.threshold.exactOnly':
    'Un umbral de 0 solo agrupa imágenes cuyo hash perceptual es idéntico.',
  'duplicates.form.bigFilesLimit': 'Cuántos archivos grandes listar',
  'duplicates.form.bigFilesLimitHelp':
    'El informe lista esta cantidad de archivos más grandes. Los totales por carpeta siguen cubriendo todos los archivos analizados.',
  'duplicates.form.extensions': 'Extensiones',
  'duplicates.form.extensionsPlaceholder': 'jpg, png, pdf',
  'duplicates.form.extensionsHelp':
    'Opcional, separadas por comas, con o sin el punto. Déjalo vacío para analizar todos los tipos de archivo.',
  'duplicates.form.maxFiles': 'Límite de archivos',
  'duplicates.form.maxFilesPlaceholder': '20000',
  'duplicates.form.maxFilesHelp':
    'El recorrido se detiene al llegar a esta cantidad de archivos y muestra una advertencia. Los análisis exactos usan 20000 por defecto; los demás modos usan 500000.',
  'duplicates.form.unlimitedFiles': 'Sin límite de archivos',
  'duplicates.form.start': 'Iniciar análisis',
  'duplicates.form.starting': 'Iniciando…',
  'duplicates.error.folders': 'Agrega al menos una carpeta para analizar.',
  'duplicates.error.minSize':
    'Ingresa el tamaño mínimo en KiB o déjalo vacío para usar el valor por defecto.',
  'duplicates.error.maxFiles':
    'Ingresa un límite mayor que cero o elige no limitar los archivos.',
  'duplicates.error.bigFilesLimit':
    'Ingresa cuántos archivos grandes listar o déjalo vacío para usar el valor por defecto.',
  'duplicates.error.start':
    'El análisis no pudo iniciarse. Abre la aplicación de escritorio e inténtalo de nuevo.',
  'duplicates.plan.title': 'Plan del análisis',
  'duplicates.plan.maxFiles': 'Límite de archivos',
  'duplicates.plan.maxCandidates': 'Límite de candidatos',
  'duplicates.plan.comparisons': 'Pares a comparar',
  'duplicates.plan.threshold': 'Umbral',
  'duplicates.plan.topFiles': 'Archivos listados',
  'duplicates.plan.probeLimit': 'Límite de prueba de imagen',
  'duplicates.plan.folderCap': 'Límite de carpetas',
  'duplicates.plan.sniffLimit': 'Límite de bytes analizados',
  'duplicates.scan.title': 'Estado del análisis',
  'duplicates.scan.stage.walking': 'Recorriendo carpetas',
  'duplicates.scan.stage.hashing': 'Calculando hashes',
  'duplicates.scan.stage.comparing': 'Comparando candidatos',
  'duplicates.scan.stage.probing': 'Probando archivos',
  'duplicates.scan.stage.done': 'Terminado',
  'duplicates.scan.walked': '{count} archivos analizados',
  'duplicates.scan.hashed': '{current} / {total} archivos con hash',
  'duplicates.scan.compared': '{current} / {total} pares comparados',
  'duplicates.scan.probed': '{current} / {total} archivos probados',
  'duplicates.scan.cancel': 'Cancelar análisis',
  'duplicates.scan.cancelling': 'Cancelando…',
  'duplicates.scan.cancelledHint':
    'El análisis se detuvo antes de terminar. No se generaron resultados.',
  'duplicates.scan.requested':
    'Cancelación solicitada. El análisis se detendrá en breve.',
  'duplicates.error.cancel': 'El análisis no pudo cancelarse.',
  'duplicates.results.title': 'Resultado',
  'duplicates.totals.filesScanned': 'Archivos analizados',
  'duplicates.totals.filesHashed': 'Archivos con hash',
  'duplicates.totals.filesProbed': 'Archivos probados',
  'duplicates.totals.groups': 'Grupos',
  'duplicates.totals.wasted': 'Espacio desperdiciado',
  'duplicates.totals.comparisons': 'Pares comparados',
  'duplicates.totals.scannedSize': 'Tamaño total',
  'duplicates.totals.topFiles': 'Archivos listados',
  'duplicates.totals.broken': 'Archivos dañados',
  'duplicates.totals.matched': 'Coincidencias',
  'duplicates.totals.foldersScanned': 'Carpetas analizadas',
  'duplicates.groups.title': 'Grupos',
  'duplicates.similar.maxDistance': 'Peor distancia: {distance} bits',
  'duplicates.similar.distance': '{distance} bits',
  'duplicates.similar.frames': 'Fotogramas {left}s / {right}s',
  'duplicates.big.topTitle': 'Archivos más grandes',
  'duplicates.big.rollupTitle': 'Por carpeta',
  'duplicates.big.rollupRow': '{files} archivos · {size}',
  'duplicates.broken.reason.empty_file': 'Archivo vacío',
  'duplicates.broken.reason.unreadable': 'No se puede leer',
  'duplicates.broken.reason.image_decode_failed': 'Falló la decodificación de imagen',
  'duplicates.broken.reason.image_too_large': 'Imagen demasiado grande para probar',
  'duplicates.broken.reason.pdf_invalid': 'PDF inválido',
  'duplicates.broken.reason.pdf_encrypted': 'PDF cifrado',
  'duplicates.broken.reason.media_probe_failed': 'Falló la prueba del medio',
  'duplicates.broken.reason.media_no_stream': 'Sin flujo legible',
  'duplicates.broken.reason.probe_timeout': 'La prueba agotó el tiempo',
  'duplicates.broken.reason.runtime_unavailable': 'Entorno de prueba no disponible',
  'duplicates.broken.kind.image': 'Imagen',
  'duplicates.broken.kind.pdf': 'PDF',
  'duplicates.broken.kind.video': 'Video',
  'duplicates.broken.kind.audio': 'Audio',
  'duplicates.group.filesOne': '{count} archivo',
  'duplicates.group.filesMany': '{count} archivos',
  'duplicates.group.size': 'Cada archivo: {size}',
  'duplicates.group.wasted': 'Desperdicio: {size}',
  'duplicates.group.showAll': 'Ver las {count} rutas',
  'duplicates.group.showLess': 'Ver menos',
  'duplicates.group.reveal': 'Mostrar {path} en la carpeta',
  'duplicates.group.revealLabel': 'Mostrar',
  'duplicates.group.copy': 'Copiar la ruta {path}',
  'duplicates.group.copyLabel': 'Copiar ruta',
  'duplicates.group.copied': 'Ruta copiada.',
  'duplicates.group.copyFailed': 'No se pudo copiar la ruta.',
  'duplicates.group.revealFailed': 'No se pudo abrir la carpeta.',
  'duplicates.empty.title': 'No se encontraron duplicados',
  'duplicates.empty.body':
    'Todos los archivos que cumplen los filtros tienen contenido único.',
  'duplicates.empty.similarTitle': 'No se encontraron archivos similares',
  'duplicates.empty.similarBody':
    'Cada imagen o video comparado está más lejos que el umbral actual. Baja el umbral para ver más candidatos.',
  'duplicates.empty.bigTitle': 'No hay archivos para listar',
  'duplicates.empty.bigBody':
    'Las carpetas no produjeron ningún archivo por encima del tamaño mínimo. Sube el mínimo o analiza otra carpeta.',
  'duplicates.empty.brokenTitle': 'No se encontraron archivos dañados',
  'duplicates.empty.brokenBody':
    'Todos los archivos probados se decodificaron con su formato esperado. Un archivo que este análisis no puede decodificar se informa con su motivo, nunca se adivina.',
  'duplicates.empty.emptyFilesTitle': 'No se encontraron archivos vacíos',
  'duplicates.empty.emptyFilesBody':
    'Ningún archivo regular de 0 bytes pasó los filtros en estas carpetas.',
  'duplicates.empty.emptyFoldersTitle': 'No se encontraron carpetas vacías',
  'duplicates.empty.emptyFoldersBody':
    'Cada carpeta anidada contiene un archivo o una subcarpeta no vacía.',
  'duplicates.empty.temporaryFilesTitle': 'No se encontraron archivos temporales',
  'duplicates.empty.temporaryFilesBody':
    'Ningún nombre de archivo terminó con un sufijo temporal en estas carpetas.',
  'duplicates.empty.invalidSymlinksTitle':
    'No se encontraron enlaces simbólicos rotos',
  'duplicates.empty.invalidSymlinksBody':
    'Cada enlace simbólico en estas carpetas resuelve a un destino existente.',
  'duplicates.empty.badExtensionsTitle':
    'No se encontraron extensiones incorrectas',
  'duplicates.empty.badExtensionsBody':
    'Cada formato de archivo reconocible coincide con su extensión, o el formato no fue lo bastante seguro para compararlo.',
  'duplicates.emptyFiles.title': 'Archivos vacíos',
  'duplicates.emptyFolders.title': 'Carpetas vacías',
  'duplicates.emptyFolders.depth': 'Profundidad {depth}',
  'duplicates.temporaryFiles.title': 'Archivos temporales',
  'duplicates.temporaryFiles.suffix': 'Sufijo: {suffix}',
  'duplicates.invalidSymlinks.title': 'Enlaces simbólicos inválidos',
  'duplicates.symlink.reason.broken': 'Destino inexistente',
  'duplicates.symlink.reason.loop': 'Bucle de enlaces simbólicos',
  'duplicates.symlink.reason.unresolvable': 'Destino no resoluble',
  'duplicates.symlink.target': 'Destino: {target}',
  'duplicates.badExtensions.title': 'Extensiones incorrectas',
  'duplicates.badExtensions.current': 'Extensión .{extension}',
  'duplicates.badExtensions.actual': 'Detectado {format}',
  'duplicates.badExtensions.suggested': 'Sugerida .{extension}',
  'duplicates.cleanup.barTitle': 'Limpiar',
  'duplicates.cleanup.hint':
    'Selecciona elementos o elige una política de conservación por grupo. Nada se ejecuta hasta confirmar la vista previa; los archivos seleccionados se mueven a la papelera de la aplicación y se pueden restaurar.',
  'duplicates.cleanup.selectedCount': '{count} seleccionados',
  'duplicates.cleanup.itemsOne': '1 elemento',
  'duplicates.cleanup.itemsMany': '{count} elementos',
  'duplicates.cleanup.kind.file': 'Archivo',
  'duplicates.cleanup.kind.directory': 'Carpeta',
  'duplicates.cleanup.kind.symlink': 'Enlace simbólico',
  'duplicates.cleanup.clear': 'Limpiar selección',
  'duplicates.cleanup.references': 'Rutas de referencia (nunca se mueven)',
  'duplicates.cleanup.referencesPlaceholder':
    '/ruta/a/conservar, /ruta/a/carpeta',
  'duplicates.cleanup.referencesHelp':
    'Opcional, separadas por comas. Los elementos seleccionados que sean o contengan una ruta de referencia se omiten.',
  'duplicates.cleanup.open': 'Limpiar seleccionados…',
  'duplicates.cleanup.planning': 'Preparando vista previa…',
  'duplicates.cleanup.selectHint':
    'Selecciona al menos un elemento o elige una política de conservación para habilitar la limpieza.',
  'duplicates.cleanup.selectPath': 'Seleccionar {path} para limpieza',
  'duplicates.cleanup.policy.label': 'Política de conservación',
  'duplicates.cleanup.policy.aria': 'Política de conservación para {name}',
  'duplicates.cleanup.policy.none': 'Selección manual',
  'duplicates.cleanup.policy.keepOldest': 'Conservar el más antiguo, seleccionar el resto',
  'duplicates.cleanup.policy.keepNewest': 'Conservar el más reciente, seleccionar el resto',
  'duplicates.cleanup.policy.keepLargest': 'Conservar el más grande, seleccionar el resto',
  'duplicates.cleanup.policy.keepSmallest': 'Conservar el más chico, seleccionar el resto',
  'duplicates.cleanup.policy.keepShortestPath': 'Conservar la ruta más corta, seleccionar el resto',
  'duplicates.cleanup.policy.active': 'Política: {policy}',
  'duplicates.cleanup.modal.title':
    '¿Mover los elementos seleccionados a la papelera de la aplicación?',
  'duplicates.cleanup.modal.action':
    'Acción: mover a la papelera de la aplicación — se puede deshacer desde Papelera e historial. Las carpetas vacías se quitan y se recrean al restaurar.',
  'duplicates.cleanup.modal.summary': '{items} · {size}',
  'duplicates.cleanup.modal.preview': 'Elementos a limpiar',
  'duplicates.cleanup.modal.truncated':
    'Mostrando los primeros {shown} de {total} elementos.',
  'duplicates.cleanup.modal.warnings': 'Omitidos al planificar',
  'duplicates.cleanup.modal.nothing':
    'No hay nada para limpiar con esta selección. Ajusta la selección o las rutas de referencia.',
  'duplicates.cleanup.modal.cancel': 'Cancelar',
  'duplicates.cleanup.modal.confirm': 'Mover a la papelera',
  'duplicates.cleanup.modal.confirming': 'Moviendo…',
  'duplicates.cleanup.result.title': 'Limpieza completada',
  'duplicates.cleanup.result.summary':
    'Se movieron {count} elementos ({size}) a la papelera de la aplicación.',
  'duplicates.cleanup.result.skipped': 'Se omitieron {count} elementos.',
  'duplicates.cleanup.result.restore': 'Deshacer — restaurar desde la papelera',
  'duplicates.cleanup.result.restoring': 'Restaurando…',
  'duplicates.cleanup.result.restored': 'Se restauraron {count} elementos.',
  'duplicates.cleanup.result.restoreFailed':
    'No se pudo restaurar la limpieza.',
  'duplicates.cleanup.result.dismiss': 'Cerrar',
  'duplicates.cleanup.error.plan':
    'No se pudo preparar la vista previa de limpieza.',
  'duplicates.cleanup.error.execute': 'No se pudo completar la limpieza.',
  'duplicates.cleanup.error.staleScan':
    'El análisis ya no está disponible. Ejecuta un análisis nuevo antes de limpiar.',
  'duplicates.cleanup.error.nothingSelected':
    'Selecciona al menos un elemento o una política de conservación primero.',
  'duplicates.cleanup.skip.missing': 'Ya no existe',
  'duplicates.cleanup.skip.modified': 'Cambió desde el análisis',
  'duplicates.cleanup.skip.not_regular': 'Ya no es un archivo regular',
  'duplicates.cleanup.skip.not_symlink': 'Ya no es un enlace simbólico',
  'duplicates.cleanup.skip.not_directory': 'Ya no es una carpeta',
  'duplicates.cleanup.skip.not_empty': 'La carpeta ya no está vacía',
  'duplicates.cleanup.skip.reference_protected':
    'Protegido por una ruta de referencia',
  'duplicates.cleanup.skip.outside_root': 'Fuera de la carpeta analizada',
  'duplicates.cleanup.skip.changed': 'Cambió desde el análisis',
  'duplicates.cleanup.skip.unreadable': 'No se puede acceder',
  'duplicates.cleanup.skip.failed': 'Omitido',
  'duplicates.error.title': 'El análisis falló',
  'duplicates.error.body':
    'No se muestra ningún resultado porque el análisis no terminó. Revisa las carpetas e inténtalo de nuevo.',
  'duplicates.warnings.title': 'Advertencias',
  'duplicates.warnings.subtitle':
    'Algunas rutas se omitieron; el resto del análisis continuó.',
  'duplicates.history.title': 'Análisis anteriores',
  'duplicates.history.subtitle':
    'Los últimos análisis conservados en esta sesión.',
  'duplicates.history.loading': 'Cargando análisis anteriores…',
  'duplicates.history.show': 'Ver resultado',
  'duplicates.history.current': 'Mostrando',
  'duplicates.history.noGroups': 'Sin duplicados',
  'duplicates.history.summary': '{groups} grupos · {size} desperdiciados',
  'duplicates.history.noSimilar': 'Sin archivos similares',
  'duplicates.history.similarSummary':
    '{groups} grupos similares · {size} desperdiciados',
  'duplicates.history.bigSummary': '{count} archivos grandes listados',
  'duplicates.history.brokenSummary': '{count} archivos dañados',
  'duplicates.history.emptyFilesSummary': '{count} archivos vacíos',
  'duplicates.history.emptyFoldersSummary': '{count} carpetas vacías',
  'duplicates.history.temporaryFilesSummary': '{count} archivos temporales',
  'duplicates.history.invalidSymlinksSummary':
    '{count} enlaces simbólicos inválidos',
  'duplicates.history.badExtensionsSummary':
    '{count} extensiones incorrectas',
  'duplicates.history.started': 'Iniciado {time}',
  'duplicates.error.history':
    'No se pudieron listar los análisis anteriores. Abre la aplicación de escritorio para revisarlos.',
  'duplicates.status.queued': 'En cola',
  'duplicates.status.running': 'En curso',
  'duplicates.status.success': 'Completado',
  'duplicates.status.partial': 'Parcial',
  'duplicates.status.failed': 'Fallido',
  'duplicates.status.cancelled': 'Cancelado',
  'duplicates.status.interrupted': 'Interrumpido',
  'duplicates.mode.diskUsage': 'Uso de disco',
  'duplicates.mode.diskUsageHint':
    'Mapa de árbol de solo lectura con los tamaños de carpeta. Los tamaños son tamaños aparentes de archivo; los enlaces duros se cuentan una vez por ruta y los enlaces simbólicos nunca se siguen.',
  'duplicates.form.diskUsageFolderHelp':
    'Uso de disco analiza una carpeta a la vez. Agregar otra carpeta reemplaza la actual.',
  'duplicates.error.diskUsageOneFolder':
    'Uso de disco analiza una carpeta a la vez. Quita las carpetas adicionales para continuar.',
  'duplicates.plan.maxNodes': 'Límite de nodos del árbol',
  'duplicates.plan.maxChildren': 'Hijos por carpeta',
  'duplicates.history.diskUsageSummary': '{files} archivos · {size}',
  'duplicates.history.diskUsageEmpty': 'Sin archivos medidos',
  'duplicates.empty.diskUsageTitle': 'Sin datos de uso de disco',
  'duplicates.empty.diskUsageBody':
    'El análisis terminó sin datos para el mapa de árbol. Ejecuta el análisis de nuevo.',
  'duplicates.treemap.title': 'Uso de disco',
  'duplicates.treemap.breadcrumbLabel': 'Ruta de carpetas',
  'duplicates.treemap.svgLabel': 'Mapa de árbol de tamaño de la carpeta {path}',
  'duplicates.treemap.tooltip': '{name}: {size} ({percent} de la carpeta)',
  'duplicates.treemap.otherLabel': 'Otros ({count})',
  'duplicates.treemap.otherTooltip':
    'Otros: {count} elementos más · {size} ({percent} de la carpeta)',
  'duplicates.treemap.note':
    'Solo lectura: los tamaños son tamaños aparentes de archivo; los enlaces duros se cuentan una vez por ruta; los enlaces simbólicos nunca se siguen.',
  'duplicates.treemap.partial':
    'El análisis alcanzó un límite y es parcial; algunos archivos o carpetas no se midieron.',
  'duplicates.treemap.truncated':
    'Se muestran los {shown} hijos más grandes; {other} más se agrupan como otros ({size}).',
  'duplicates.treemap.emptyFolder': 'Esta carpeta no tiene archivos medidos.',
  'duplicates.treemap.zeroSize':
    'Esta carpeta solo contiene archivos de 0 bytes.',
  'duplicates.treemap.up': 'Subir una carpeta',
  'duplicates.treemap.upLabel': 'Subir',
  'duplicates.treemap.root': 'Carpeta raíz',
  'duplicates.treemap.rootLabel': 'Raíz',
  'duplicates.treemap.crumb': 'Ir a {name}',
  'duplicates.treemap.childrenTitle': 'Hijos más grandes',
  'duplicates.treemap.drill': 'Abrir {name}',
  'duplicates.treemap.loading': 'Cargando carpeta…',
  'duplicates.treemap.scanTotal': 'Total del análisis: {summary}',
  'duplicates.treemap.error.children': 'No se pudo cargar esta carpeta.',
  'duplicates.treemap.error.scanNotFound':
    'El análisis ya no está disponible. Ejecuta un análisis de uso de disco nuevo.',
  'duplicates.treemap.error.scanNotReady':
    'Los datos de uso de disco aún no están listos.',
  'duplicates.treemap.error.invalidPath':
    'Esa carpeta no forma parte de este análisis.',
} as const;
