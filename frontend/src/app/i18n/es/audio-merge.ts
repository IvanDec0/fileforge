/**
 * Spanish copy for the multi-input audio merge page. Keys mirror
 * `en/audio-merge.ts`.
 */
export const audioMergeEs = {
  'audioMerge.page.eyebrow': 'AUDIO',
  'audioMerge.page.titleLead': 'Unir',
  'audioMerge.page.titleTail': 'audio',
  'audioMerge.page.sub':
    'Concatena o mezcla varios archivos de audio en el orden que elijas, con fundido de entrada y salida opcionales. Todo se ejecuta en este equipo.',
  'audioMerge.intake.title': 'Archivos de audio',
  'audioMerge.intake.sub':
    'Suelta al menos dos archivos de audio o elígelos desde tu equipo.',
  'audioMerge.intake.dropTitle': 'Suelta audio aquí',
  'audioMerge.intake.dropHint':
    'MP3 · M4A · AAC · OPUS · OGG · WAV · FLAC · WMA · AIFF',
  'audioMerge.intake.dropAria': 'Suelta o elige archivos de audio para unir',
  'audioMerge.intake.orderHint':
    'El orden de la cola es el orden de concatenación. Arrastra una fila o usa las flechas para reordenar.',
  'audioMerge.output.sub':
    'Elige concatenar o mezclar, define fundidos opcionales y comprueba dónde irá el archivo.',
  'audioMerge.output.badge': '{mode} · {count} archivos',
  'audioMerge.output.destinationFirst': 'Junto al primer archivo',
  'audioMerge.mode.label': 'Modo de unión',
  'audioMerge.mode.concat': 'Concatenar en orden',
  'audioMerge.mode.mix': 'Mezclar / superponer',
  'audioMerge.mode.help':
    'Concatenar reproduce cada entrada una tras otra; Mezclar las superpone y dura lo mismo que la entrada más larga. Mezclar no normaliza niveles.',
  'audioMerge.fadeIn.label': 'Fundido de entrada (s)',
  'audioMerge.fadeIn.help': 'De 0 a 60 segundos al inicio de la salida.',
  'audioMerge.fadeOut.label': 'Fundido de salida (s)',
  'audioMerge.fadeOut.help': 'De 0 a 60 segundos al final de la salida.',
  'audioMerge.fade.error':
    'Introduce valores de fundido entre 0 y {max} segundos.',
  'audioMerge.helper.addOne': 'Añade al menos dos archivos de audio.',
  'audioMerge.helper.addOneMore': 'Añade un archivo de audio más para unir.',
  'audioMerge.container.help':
    'Todas las entradas se decodifican y recodifican en el contenedor de la primera entrada: OGG pasa a Opus, AAC pasa a M4A y los contenedores no compatibles pasan a MP3. Los archivos de entrada nunca se modifican.',
  'audioMerge.action.idle': 'Unir audio',
  'audioMerge.action.one': 'Unir audio',
  'audioMerge.action.many': 'Unir {count} archivos de audio',
  'audioMerge.action.busy': 'Uniendo…',
  'audioMerge.error.start': 'No se pudo iniciar la unión de audio.',
  'audioMerge.error.plan': 'No se pudo planificar la salida.',
  'audioMerge.error.cancel': 'No se pudo cancelar el trabajo.',
  'audioMerge.error.openFile': 'No se pudo abrir el archivo.',
  'audioMerge.error.openFolder': 'No se pudo abrir la carpeta.',
  'audioMerge.error.status': 'No se pudo leer el estado del trabajo.',
  'audioMerge.error.inspect': 'No se pudieron leer los tamaños de archivo.',
} as const;
