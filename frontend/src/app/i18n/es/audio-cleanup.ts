/**
 * Spanish copy for the audio cleanup page. Keys mirror `en/audio-cleanup.ts`.
 */
export const audioCleanupEs = {
  'audioCleanup.page.eyebrow': 'AUDIO',
  'audioCleanup.page.titleLead': 'Limpiar',
  'audioCleanup.page.titleTail': 'audio',
  'audioCleanup.page.sub':
    'Reduce el ruido de fondo, el zumbido, los clics y el siseo con un preajuste de voz o pódcast, o crea una cadena de filtros personalizada. Todo se ejecuta en este equipo.',
  'audioCleanup.intake.title': 'Archivos de audio',
  'audioCleanup.intake.sub':
    'Suelta archivos de audio o elígelos desde tu equipo.',
  'audioCleanup.intake.dropTitle': 'Suelta audio aquí',
  'audioCleanup.intake.dropHint':
    'MP3 · M4A · AAC · OPUS · OGG · WAV · FLAC · WMA · AIFF',
  'audioCleanup.intake.dropAria':
    'Suelta o elige archivos de audio para limpiar',
  'audioCleanup.output.sub':
    'Elige un preajuste o una cadena de filtros y comprueba dónde irán los archivos.',
  'audioCleanup.preset.label': 'Preajuste de limpieza',
  'audioCleanup.preset.light': 'Suave',
  'audioCleanup.preset.voice': 'Voz',
  'audioCleanup.preset.podcast': 'Pódcast',
  'audioCleanup.preset.custom': 'Personalizado',
  'audioCleanup.preset.help':
    'Suave solo reduce ruido; Voz añade paso alto y compresión; Pódcast añade una puerta de ruido; Personalizado expone cada filtro.',
  'audioCleanup.denoise.label': 'Reducción de ruido adaptativa',
  'audioCleanup.denoise.help':
    'Usa afftdn para estimar y restar el ruido de fondo constante.',
  'audioCleanup.strength.label': 'Intensidad de reducción',
  'audioCleanup.strength.help':
    'De 1 a 100 se asigna a una reducción de ruido adaptativa de 1.0 dB a 30.0 dB.',
  'audioCleanup.strength.error': 'Introduce una intensidad entre {min} y {max}.',
  'audioCleanup.hum.label': 'Eliminar zumbido de red',
  'audioCleanup.hum.off': 'Desactivado',
  'audioCleanup.hum.50': '50 Hz',
  'audioCleanup.hum.60': '60 Hz',
  'audioCleanup.hum.help':
    'Atenúa la frecuencia fundamental del zumbido con un filtro de banda eliminada estrecho.',
  'audioCleanup.noiseGate.label': 'Puerta de ruido',
  'audioCleanup.noiseGate.help':
    'Atenúa los pasajes silenciosos por debajo del umbral de la puerta.',
  'audioCleanup.declick.label': 'Eliminar clics',
  'audioCleanup.declick.help':
    'Elimina clics y chasquidos impulsivos antes de los demás filtros.',
  'audioCleanup.custom.empty':
    'Elige al menos un filtro personalizado.',
  'audioCleanup.container.help':
    'Se mantiene el contenedor de entrada: OGG se guarda como Opus, AAC como M4A y el resto como MP3. La entrada nunca se modifica.',
  'audioCleanup.action.idle': 'Limpiar audio',
  'audioCleanup.action.one': 'Limpiar 1 archivo de audio',
  'audioCleanup.action.many': 'Limpiar {count} archivos de audio',
  'audioCleanup.action.busy': 'Limpiando…',
  'audioCleanup.helper.addOne': 'Añade al menos un archivo de audio.',
  'audioCleanup.error.start': 'No se pudo iniciar la limpieza de audio.',
  'audioCleanup.error.plan': 'No se pudo planificar la salida.',
  'audioCleanup.error.cancel': 'No se pudo cancelar el trabajo.',
  'audioCleanup.error.openFile': 'No se pudo abrir el archivo.',
  'audioCleanup.error.openFolder': 'No se pudo abrir la carpeta.',
  'audioCleanup.error.status': 'No se pudo leer el estado del trabajo.',
  'audioCleanup.error.inspect': 'No se pudieron leer los tamaños de archivo.',
} as const;
