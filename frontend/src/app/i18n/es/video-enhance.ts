/**
 * Spanish copy for the video enhance page. Keys mirror `en/video-enhance.ts`.
 */
export const videoEnhanceEs = {
  'videoEnhance.page.eyebrow': 'VIDEO',
  'videoEnhance.page.titleLead': 'Mejorar',
  'videoEnhance.page.titleTail': 'video',
  'videoEnhance.page.sub':
    'Estabiliza tomas con movimiento y reduce ruido, bandas, parpadeo y entrelazado con preajustes de ffmpeg. Todo se ejecuta en este equipo.',
  'videoEnhance.page.localBadge': 'Solo local',

  'videoEnhance.intake.title': 'Videos',
  'videoEnhance.intake.sub': 'Suelta videos o elígelos desde tu equipo.',
  'videoEnhance.intake.dropTitle': 'Suelta videos aquí',
  'videoEnhance.intake.dropHint': 'MP4 · MOV · MKV · WebM',
  'videoEnhance.intake.dropAria': 'Suelta o elige videos para mejorar',
  'videoEnhance.intake.actionsAria': 'Acciones de selección de videos',
  'videoEnhance.intake.choose': 'Elegir videos',
  'videoEnhance.intake.clear': 'Limpiar',

  'videoEnhance.notice.filesOne': 'No se agregó 1 archivo.',
  'videoEnhance.notice.filesMany': 'No se agregaron {count} archivos.',
  'videoEnhance.notice.extensionOne': '{extension} no es compatible.',
  'videoEnhance.notice.extensionsMany': '{head} y {tail} no son compatibles.',

  'videoEnhance.output.title': 'Salida',
  'videoEnhance.output.sub':
    'Elige un preajuste o efectos personalizados y comprueba dónde irán los archivos.',
  'videoEnhance.output.destinationEach': 'Junto a cada original',
  'videoEnhance.output.useOriginalFolders': 'Usar las carpetas originales',

  'videoEnhance.preset.label': 'Preajuste de mejora',
  'videoEnhance.preset.phone-shaky': 'Teléfono inestable',
  'videoEnhance.preset.low-light': 'Poca luz',
  'videoEnhance.preset.old-tape': 'Cinta antigua',
  'videoEnhance.preset.banding': 'Bandas de color',
  'videoEnhance.preset.custom': 'Personalizado',
  'videoEnhance.preset.help':
    'Teléfono inestable añade estabilización vidstab en dos pasadas y reducción de ruido suave; Poca luz reduce ruido con fuerza y elimina bandas; Cinta antigua desentrelaza, reduce ruido y elimina parpadeo; Bandas de color elimina bandas y reduce ruido suave; Personalizado expone cada efecto.',

  'videoEnhance.stabilize.label': 'Estabilizar (vidstab en dos pasadas)',
  'videoEnhance.stabilize.help':
    'Ejecuta vidstabdetect primero y luego vidstabtransform en la pasada de codificación. Añade aproximadamente una pasada extra de tiempo.',
  'videoEnhance.shakiness.label': 'Intensidad del movimiento',
  'videoEnhance.shakiness.help':
    'De 1 (poco) a 10 (movimiento de cámara muy fuerte y rápido). La precisión queda fija en 15.',
  'videoEnhance.shakiness.error': 'Introduce un valor entre {min} y {max}.',
  'videoEnhance.smoothing.label': 'Suavizado (fotogramas)',
  'videoEnhance.smoothing.help':
    'Ventana de suavizado paso bajo de vidstabtransform, de 0 a 1000 fotogramas (predeterminado 15).',
  'videoEnhance.smoothing.error': 'Introduce un valor entre {min} y {max}.',

  'videoEnhance.denoise.label': 'Reducir ruido (hqdn3d)',
  'videoEnhance.denoise.off': 'Desactivado',
  'videoEnhance.denoise.light': 'Suave',
  'videoEnhance.denoise.medium': 'Medio',
  'videoEnhance.denoise.strong': 'Fuerte',
  'videoEnhance.denoise.help':
    'Intensidad de High Quality 3D Denoiser; los niveles más altos eliminan más ruido y textura fina.',

  'videoEnhance.deband.label': 'Eliminar bandas',
  'videoEnhance.deband.help':
    'Suaviza las bandas de color en degradados con el filtro deband de ffmpeg.',
  'videoEnhance.deflicker.label': 'Eliminar parpadeo',
  'videoEnhance.deflicker.help':
    'Elimina el parpadeo temporal de luminancia entre fotogramas.',
  'videoEnhance.deinterlace.label': 'Desentrelazar',
  'videoEnhance.deinterlace.help':
    'Añade yadif antes de los demás filtros para fuentes entrelazadas.',

  'videoEnhance.custom.empty': 'Elige al menos un efecto personalizado.',
  'videoEnhance.container.help':
    'Los archivos WebM conservan WebM; MP4, MOV y MKV se guardan como MP4. El audio se copia cuando el contenedor es compatible; si no, se recodifica.',
  'videoEnhance.caps.help':
    'Límite de 10 minutos y 1920 × 1080 (1080 × 1920 en vertical). Cada salida se recodifica y se verifica con ffprobe antes de publicarla; la entrada nunca se modifica.',

  'videoEnhance.action.idle': 'Mejorar video',
  'videoEnhance.action.one': 'Mejorar 1 video',
  'videoEnhance.action.many': 'Mejorar {count} videos',
  'videoEnhance.action.busy': 'Mejorando…',
  'videoEnhance.action.cancel': 'Cancelar',
  'videoEnhance.helper.addOne': 'Añade al menos un video para mejorar.',
  'videoEnhance.progress.aria': 'Progreso de la mejora de video',
  'videoEnhance.status.waiting': 'Esperando para empezar',

  'videoEnhance.error.start': 'No se pudo iniciar la mejora de video.',
  'videoEnhance.error.plan': 'No se pudo planificar la salida.',
  'videoEnhance.error.cancel': 'No se pudo cancelar el trabajo.',
  'videoEnhance.error.openFile': 'No se pudo abrir el archivo.',
  'videoEnhance.error.openFolder': 'No se pudo abrir la carpeta.',
  'videoEnhance.error.status': 'No se pudo leer el estado del trabajo.',
  'videoEnhance.error.inspect': 'No se pudieron leer los tamaños de archivo.',
} as const;
