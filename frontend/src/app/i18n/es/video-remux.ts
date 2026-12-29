/**
 * Spanish copy for the video remux page. Keys mirror
 * `en/video-remux.ts`.
 */
export const videoRemuxEs = {
  'videoRemux.page.eyebrow': 'VIDEO',
  'videoRemux.page.titleLead': 'Remux',
  'videoRemux.page.titleTail': 'de video',
  'videoRemux.page.sub':
    'Inspecciona las pistas de un video, elige cuáles conservar, edita idiomas y títulos, añade subtítulos externos y cambia de contenedor sin recodificar video ni audio.',
  'videoRemux.page.localBadge': 'Solo local',

  'videoRemux.intake.title': 'Video de origen',
  'videoRemux.intake.sub': 'Suelta un video o elígelo desde tu equipo.',
  'videoRemux.intake.dropTitle': 'Suelta un video aquí',
  'videoRemux.intake.dropHint': 'MP4 · MOV · MKV · WebM',
  'videoRemux.intake.dropAria': 'Suelta o elige un video',
  'videoRemux.intake.actionsAria': 'Acciones de selección de video',
  'videoRemux.intake.choose': 'Elegir video',
  'videoRemux.intake.clear': 'Limpiar',

  'videoRemux.notice.filesOne': 'No se agregó 1 archivo.',
  'videoRemux.notice.filesMany': 'No se agregaron {count} archivos.',
  'videoRemux.notice.extensionOne': '{extension} no es compatible.',
  'videoRemux.notice.extensionsMany': '{head} y {tail} no son compatibles.',

  'videoRemux.probe.loading': 'Leyendo pistas y capítulos…',
  'videoRemux.probe.error': 'No se pudieron leer las pistas del video.',
  'videoRemux.probe.retry': 'Reintentar',

  'videoRemux.output.title': 'Salida',
  'videoRemux.output.sub':
    'Elige el contenedor y revisa dónde se guardará el video reempaquetado.',
  'videoRemux.output.destinationEach': 'Junto al original',
  'videoRemux.output.useOriginalFolders': 'Usar la carpeta original',

  'videoRemux.container.label': 'Contenedor',
  'videoRemux.container.help':
    'Igual conserva el contenedor de origen; MKV admite la mayoría de códecs y adjuntos; MP4 necesita códecs compatibles con MP4 y convierte los subtítulos a mov_text.',
  'videoRemux.container.same': 'Igual al de origen',
  'videoRemux.container.mkv': 'MKV (Matroska)',
  'videoRemux.container.mp4': 'MP4',

  'videoRemux.tracks.title': 'Pistas',
  'videoRemux.tracks.sub':
    'Conserva o descarta las pistas de origen y edita sus etiquetas de idioma y título.',
  'videoRemux.tracks.aria': 'Pistas de origen',
  'videoRemux.tracks.keep': 'Conservar pista',
  'videoRemux.tracks.default': 'Predeterminada',
  'videoRemux.tracks.forced': 'Forzada',
  'videoRemux.tracks.language': 'Idioma',
  'videoRemux.tracks.titleLabel': 'Título',
  'videoRemux.tracks.languagePlaceholder': 'p. ej. spa',
  'videoRemux.tracks.titlePlaceholder': 'Título de la pista',
  'videoRemux.tracks.channels': '{count} can.',
  'videoRemux.tracks.group.video': 'Video',
  'videoRemux.tracks.group.audio': 'Audio',
  'videoRemux.tracks.group.subtitle': 'Subtítulos',
  'videoRemux.tracks.group.attachment': 'Adjuntos',
  'videoRemux.tracks.attachmentsMkvOnly': 'Los adjuntos se conservan solo en MKV.',
  'videoRemux.tracks.error.keepVideo': 'Conserva al menos una pista de video.',
  'videoRemux.tracks.error.noVideo': 'El archivo seleccionado no tiene pista de video.',
  'videoRemux.tracks.empty': 'No se informaron pistas seleccionables.',

  'videoRemux.subtitles.title': 'Subtítulos externos',
  'videoRemux.subtitles.sub':
    'Incrusta archivos SRT, WebVTT o ASS/SSA; MP4 y WebM convierten los subtítulos automáticamente.',
  'videoRemux.subtitles.add': 'Añadir subtítulo',
  'videoRemux.subtitles.remove': 'Quitar subtítulo',
  'videoRemux.subtitles.path': 'Archivo de subtítulos',
  'videoRemux.subtitles.pathPlaceholder': '/ruta/a/subtitulos.srt',
  'videoRemux.subtitles.browse': 'Examinar',
  'videoRemux.subtitles.language': 'Idioma',
  'videoRemux.subtitles.titleLabel': 'Título',
  'videoRemux.subtitles.hint':
    'Hasta 16 archivos de subtítulos. Las etiquetas de idioma y título omitidas quedan sin definir.',

  'videoRemux.notes.copy':
    'El video y el audio siempre se copian con -c copy; nada se recodifica. Los subtítulos se copian en MKV y se convierten a mov_text para MP4 o a WebVTT para WebM; el estilo ASS/SSA se elimina al convertir a mov_text.',
  'videoRemux.notes.limits':
    'Hasta 64 pistas y 16 archivos de subtítulos. Se conservan capítulos y metadatos globales, y la salida preparada se verifica con ffprobe antes de publicarla. La entrada nunca se modifica.',

  'videoRemux.badge.same': 'Mismo contenedor',
  'videoRemux.badge.mkv': 'MKV',
  'videoRemux.badge.mp4': 'MP4',

  'videoRemux.action.idle': 'Reempaquetar video',
  'videoRemux.action.one': 'Reempaquetar 1 video',
  'videoRemux.action.busy': 'Reempaquetando…',
  'videoRemux.action.cancel': 'Cancelar',
  'videoRemux.action.helper.addOne': 'Añade un video para empezar.',
  'videoRemux.helper.probing': 'Leyendo las pistas de origen…',
  'videoRemux.helper.blocked': 'Corrige la selección de pistas marcada para continuar.',
  'videoRemux.progress.aria': 'Progreso del remux',
  'videoRemux.status.waiting': 'Esperando para empezar',

  'videoRemux.result.done': 'Video reempaquetado.',
  'videoRemux.result.warningsAria': 'Avisos del remux',

  'videoRemux.error.start': 'No se pudo iniciar el trabajo de remux.',
  'videoRemux.error.plan': 'No se pudo planificar la salida.',
  'videoRemux.error.cancel': 'No se pudo cancelar el trabajo.',
  'videoRemux.error.openFile': 'No se pudo abrir el archivo.',
  'videoRemux.error.openFolder': 'No se pudo abrir la carpeta.',
  'videoRemux.error.status': 'No se pudo leer el estado del trabajo.',
  'videoRemux.error.inspect': 'No se pudieron leer los tamaños de archivo.',
} as const;
