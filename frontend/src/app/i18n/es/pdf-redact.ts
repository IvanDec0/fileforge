/**
 * Página de censura de PDF: censura real de contenido con vista previa y confirmación irreversible.
 */
export const pdfRedactEs = {
  'pdfRedact.page.eyebrow': 'PDF · Censurar',
  'pdfRedact.page.titleLead': 'Censurar PDF',
  'pdfRedact.page.titleTail': 'permanentemente',
  'pdfRedact.page.sub':
    'Elimina términos, coincidencias regex y regiones de página de una nueva copia PDF. La vista previa muestra qué se quitará y cada salida se verifica antes de publicarse. Todo se ejecuta en este equipo.',
  'pdfRedact.page.localBadge': 'Solo local',

  'pdfRedact.intake.title': 'PDF',
  'pdfRedact.intake.sub':
    'Agrega uno o más PDF. Cada archivo recibe los mismos objetivos; las regiones mantienen su propia página.',
  'pdfRedact.intake.dropTitle': 'Suelta PDF aquí',
  'pdfRedact.intake.dropHint': 'Uno o más archivos PDF',
  'pdfRedact.intake.dropAria': 'Suelta o elige PDF para censurar',
  'pdfRedact.intake.actionsAria': 'Acciones de selección de PDF',
  'pdfRedact.intake.choose': 'Elegir PDF',
  'pdfRedact.intake.clear': 'Limpiar',
  'pdfRedact.intake.limit':
    'La censura es permanente en la copia de salida. Hasta {limit} PDF por ejecución.',
  'pdfRedact.intake.overLimit':
    'Demasiados PDF: {selected} seleccionados; quita {over} para no superar {limit}.',
  'pdfRedact.notice.rejectedOne': '{name} se omitió porque no es un PDF.',
  'pdfRedact.notice.rejectedMany':
    '{names} se omitieron porque no son PDF.',
  'pdfRedact.notice.duplicateOne': '{name} ya está en la cola.',
  'pdfRedact.notice.duplicateMany': 'Ya hay {count} PDF en la cola.',

  'pdfRedact.targets.title': 'Objetivos de censura',
  'pdfRedact.targets.sub':
    'Ingresa al menos un término, regex o región. Las líneas se recortan y las líneas vacías se ignoran.',
  'pdfRedact.targets.terms.label': 'Términos',
  'pdfRedact.targets.terms.placeholder': 'Un término o regex por línea',
  'pdfRedact.targets.terms.helpLiteral':
    'Cada línea no vacía es un término literal que se busca en el texto extraído de las páginas.',
  'pdfRedact.targets.terms.helpRegex':
    'Cada línea no vacía es una expresión regular Go RE2 que se busca en el texto extraído de las páginas.',
  'pdfRedact.targets.terms.count': '{count} línea(s) de término',
  'pdfRedact.targets.regex.label': 'Tratar términos como expresiones regulares',
  'pdfRedact.targets.regex.help':
    'Cada línea debe ser una regex RE2 válida; los patrones que coinciden con texto vacío se rechazan.',
  'pdfRedact.targets.regions.label': 'Regiones (opcional)',
  'pdfRedact.targets.regions.placeholder': 'page,x,y,width,height',
  'pdfRedact.targets.regions.help':
    'Una región por línea: página base 1 y luego x, y, ancho y alto en puntos en el espacio de usuario de la página sin rotar (origen abajo a la izquierda). Las regiones se aplican a cada PDF.',
  'pdfRedact.targets.pages.label': 'Páginas (opcional)',
  'pdfRedact.targets.pages.placeholder': '1-3,5',
  'pdfRedact.targets.pages.help':
    'Restringe los objetivos de término y regex a estas páginas. Vacío significa todas; las regiones mantienen su propia página.',

  'pdfRedact.options.advanced': 'Opciones avanzadas',
  'pdfRedact.options.advancedHelp':
    'Las estructuras no compatibles fallan de forma segura por defecto. Activa estas opciones solo si aceptas quitar toda la imagen o capa no compatible.',
  'pdfRedact.options.stripHiddenLayers.label': 'Quitar capas ocultas',
  'pdfRedact.options.stripHiddenLayers.help':
    'Elimina las capas de contenido opcional ocultas en vez de rechazar el PDF. La visibilidad indeterminada sigue fallando de forma segura.',
  'pdfRedact.options.removeUnsupportedImages.label': 'Quitar imágenes no compatibles',
  'pdfRedact.options.removeUnsupportedImages.help':
    'Quita toda la imagen que intersecta si su códec no se puede borrar de forma segura, en vez de fallar.',
  'pdfRedact.options.removeUnsupportedInlineImages.label': 'Quitar imágenes inline',
  'pdfRedact.options.removeUnsupportedInlineImages.help':
    'Quita las imágenes inline que intersectan en vez de fallar.',

  'pdfRedact.preview.title': 'Vista previa',
  'pdfRedact.preview.sub':
    'La vista previa es de solo lectura. Las regiones listan solo glifos de texto; los gráficos vectoriales, imágenes y sombreados se comprueban durante la censura.',
  'pdfRedact.preview.loading': 'Buscando coincidencias…',
  'pdfRedact.preview.refresh': 'Actualizar vista previa',
  'pdfRedact.preview.empty':
    'Agrega PDF y al menos un objetivo para ver las coincidencias.',
  'pdfRedact.preview.waiting': 'Vista previa pendiente…',
  'pdfRedact.preview.noTargets':
    'Agrega términos, regex o regiones para ver las coincidencias.',
  'pdfRedact.preview.fileMatches': '{count} coincidencia(s) en página(s) {pages}',
  'pdfRedact.preview.noMatches': 'No se encontraron coincidencias de texto',
  'pdfRedact.preview.truncated': 'Se muestran las primeras {shown} de {total} coincidencias',
  'pdfRedact.preview.targets': '{count} objetivo(s)',
  'pdfRedact.preview.matchesAria': 'Coincidencias de vista previa para {name}',
  'pdfRedact.preview.matchMeta': 'Página {page} · objetivo {target}',
  'pdfRedact.preview.warnings': 'Advertencias',
  'pdfRedact.preview.errorTitle': 'Error de vista previa',
  'pdfRedact.preview.more': '{count} coincidencia(s) más',

  'pdfRedact.helper.addFiles': 'Agrega al menos un PDF.',
  'pdfRedact.helper.targets': 'Agrega términos, regex o regiones.',
  'pdfRedact.helper.overLimit': 'Quita PDF hasta quedar dentro del límite.',
  'pdfRedact.helper.previewLoading': 'Esperando a que termine la vista previa…',
  'pdfRedact.helper.previewBlocked':
    'Corrige los errores de vista previa o ajusta los objetivos antes de ejecutar.',
  'pdfRedact.helper.noMatches':
    'Ningún PDF seleccionado tiene coincidencias de texto para estos objetivos.',
  'pdfRedact.helper.noEligible':
    'Ningún PDF seleccionado se puede censurar con estos objetivos.',

  'pdfRedact.action.idle': 'Agrega PDF para continuar',
  'pdfRedact.action.one': 'Censurar PDF',
  'pdfRedact.action.many': 'Censurar {count} PDF',
  'pdfRedact.action.busy': 'Censurando…',
  'pdfRedact.action.cancel': 'Cancelar',
  'pdfRedact.destination.each': 'Junto a cada PDF original',
  'pdfRedact.plan.title': 'Copia de salida',
  'pdfRedact.plan.sub':
    'Escribe <name>_redacted.pdf junto al PDF. El PDF de entrada no se modifica.',

  'pdfRedact.confirm.title': '¿Censurar este PDF permanentemente?',
  'pdfRedact.confirm.body':
    'Esto elimina permanentemente el texto y las regiones de página objetivo de la nueva copia <name>_redacted.pdf, y la copia además pierde metadatos, anotaciones, formularios, adjuntos, JavaScript y miniaturas. La censura no se puede deshacer en la salida. El PDF original no se modifica.',
  'pdfRedact.confirm.cancel': 'Cancelar',
  'pdfRedact.confirm.confirm': 'Censurar permanentemente',

  'pdfRedact.results.title': 'Reportes de censura',
  'pdfRedact.results.sub': 'Conteos del motor de censura verificado.',
  'pdfRedact.results.verified': 'Verificado',
  'pdfRedact.results.unverified': 'No verificado',
  'pdfRedact.results.glyphs': 'Glifos quitados',
  'pdfRedact.results.textOps': 'Operaciones de texto reescritas',
  'pdfRedact.results.paths': 'Trazados neutralizados',
  'pdfRedact.results.images': 'Imágenes borradas/quitadas',
  'pdfRedact.results.forms': 'Formularios censurados',
  'pdfRedact.results.sanitization': 'Datos del documento quitados',
  'pdfRedact.results.sanitizationSummary':
    '{annotations} anotaciones · {attachments} adjuntos · {forms} campos de formulario · {javascript} JavaScript · {thumbnails} miniaturas',
  'pdfRedact.results.warnings': 'Advertencias',
  'pdfRedact.results.secondaryCheck': 'Comprobación secundaria de texto',
  'pdfRedact.results.secondary.passed': 'Superada',
  'pdfRedact.results.secondary.skipped': 'Omitida (pdftotext no disponible)',
  'pdfRedact.results.secondary.warning': 'Advertencia',
  'pdfRedact.results.secondary.failed': 'Fallida',
  'pdfRedact.results.secondary.notApplicable': 'No aplica',
  'pdfRedact.results.output': 'Salida: {path}',
  'pdfRedact.results.meta': '{pages} página(s) · {targets} objetivo(s) · {matched} coincidencia(s)',
  'pdfRedact.results.aria': 'Progreso de censura',

  'pdfRedact.error.start': 'No se pudo iniciar la censura.',
  'pdfRedact.error.plan': 'No se pudo preparar el plan de censura.',
  'pdfRedact.error.waiting': 'Esperando el trabajo de censura…',
  'pdfRedact.error.inspect': 'No se pudieron inspeccionar algunos archivos.',
  'pdfRedact.error.status': 'El estado de la censura no está disponible.',
  'pdfRedact.error.cancel': 'No se pudo cancelar el trabajo de censura.',
  'pdfRedact.error.openFile': 'No se pudo abrir el archivo de salida.',
  'pdfRedact.error.openFolder': 'No se pudo abrir la carpeta de salida.',
  'pdfRedact.error.preview': 'No se pudo actualizar la vista previa de censura.',
} as const;
