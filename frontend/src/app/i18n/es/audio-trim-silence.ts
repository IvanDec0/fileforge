/**
 * Spanish copy for the silence trimming page. Keys mirror
 * `en/audio-trim-silence.ts`.
 */
export const audioTrimSilenceEs = {
  'audioTrimSilence.page.eyebrow': 'AUDIO',
  'audioTrimSilence.page.titleLead': 'Recortar',
  'audioTrimSilence.page.titleTail': 'silencios',
  'audioTrimSilence.page.sub':
    'Elimina silencios al inicio, al final y entre frases, manteniendo un margen alrededor de la voz. Todo se ejecuta en este equipo.',
  'audioTrimSilence.intake.title': 'Archivos de audio',
  'audioTrimSilence.intake.sub':
    'Suelta archivos de audio o elígelos desde tu equipo.',
  'audioTrimSilence.intake.dropTitle': 'Suelta audio aquí',
  'audioTrimSilence.intake.dropHint':
    'MP3 · M4A · AAC · OPUS · OGG · WAV · FLAC · WMA · AIFF',
  'audioTrimSilence.intake.dropAria':
    'Suelta o elige archivos de audio para recortar silencios',
  'audioTrimSilence.output.sub':
    'Define el umbral de silencio y el margen, y comprueba dónde irán los archivos.',
  'audioTrimSilence.option.thresholdLabel': 'Umbral de silencio (dB)',
  'audioTrimSilence.option.thresholdHelp':
    'Entre -60 y -20 dB. Todo lo más silencioso cuenta como silencio; -50 dB sirve para la mayoría de grabaciones.',
  'audioTrimSilence.option.minSilenceLabel': 'Silencio mínimo (s)',
  'audioTrimSilence.option.minSilenceHelp':
    'Entre 0.05 y 10 segundos. Las pausas más cortas se ignoran.',
  'audioTrimSilence.option.paddingLabel': 'Margen alrededor de la voz (s)',
  'audioTrimSilence.option.paddingHelp':
    'Entre 0 y 2 segundos que se conservan a cada lado de la voz.',
  'audioTrimSilence.option.error':
    'Introduce valores dentro de los rangos permitidos.',
  'audioTrimSilence.policy.help':
    'Si no se encuentra silencio recortable, el audio se vuelve a codificar sin cambios con una advertencia no_silence_removed. Un archivo totalmente silencioso se rechaza con un error tipado.',
  'audioTrimSilence.output.summary':
    '{threshold} dB · {minSilence} s mín · {padding} s margen',
  'audioTrimSilence.action.idle': 'Recortar silencios',
  'audioTrimSilence.action.one': 'Recortar silencios de 1 archivo de audio',
  'audioTrimSilence.action.many':
    'Recortar silencios de {count} archivos de audio',
  'audioTrimSilence.action.busy': 'Recortando…',
  'audioTrimSilence.helper.addOne': 'Añade al menos un archivo de audio.',
  'audioTrimSilence.error.start':
    'No se pudo iniciar el recorte de silencios.',
  'audioTrimSilence.error.plan': 'No se pudo planificar la salida.',
  'audioTrimSilence.error.cancel': 'No se pudo cancelar el trabajo.',
  'audioTrimSilence.error.openFile': 'No se pudo abrir el archivo.',
  'audioTrimSilence.error.openFolder': 'No se pudo abrir la carpeta.',
  'audioTrimSilence.error.status': 'No se pudo leer el estado del trabajo.',
  'audioTrimSilence.error.inspect':
    'No se pudieron leer los tamaños de archivo.',
} as const;
