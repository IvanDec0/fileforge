/**
 * Spanish copy for the video subtitles page. Keys mirror
 * `en/video-subtitles.ts`.
 */
export const videoSubtitlesEs = {
  'videoSubtitles.page.eyebrow': 'VIDEO',
  'videoSubtitles.page.titleLead': 'Herramientas',
  'videoSubtitles.page.titleTail': 'de subtítulos',
  'videoSubtitles.page.sub':
    'Convierte subtítulos SRT, WebVTT y ASS, desplaza o escala sus tiempos y corrige solapamientos, orden y líneas vacías. Todo se ejecuta en este equipo.',
  'videoSubtitles.page.localBadge': 'Solo local',

  'videoSubtitles.intake.title': 'Subtítulos',
  'videoSubtitles.intake.sub': 'Suelta archivos de subtítulos o elígelos desde tu equipo.',
  'videoSubtitles.intake.dropTitle': 'Suelta subtítulos aquí',
  'videoSubtitles.intake.dropHint': 'SRT · WebVTT · ASS · SSA',
  'videoSubtitles.intake.dropAria': 'Suelta o elige archivos de subtítulos',
  'videoSubtitles.intake.actionsAria': 'Acciones de selección de subtítulos',
  'videoSubtitles.intake.choose': 'Elegir archivos',
  'videoSubtitles.intake.clear': 'Limpiar',

  'videoSubtitles.notice.filesOne': 'No se agregó 1 archivo.',
  'videoSubtitles.notice.filesMany': 'No se agregaron {count} archivos.',
  'videoSubtitles.notice.extensionOne': '{extension} no es compatible.',
  'videoSubtitles.notice.extensionsMany': '{head} y {tail} no son compatibles.',

  'videoSubtitles.output.title': 'Salida',
  'videoSubtitles.output.sub':
    'Elige un modo, revisa las opciones y dónde irán los archivos.',
  'videoSubtitles.output.destinationEach': 'Junto a cada original',
  'videoSubtitles.output.useOriginalFolders': 'Usar las carpetas originales',

  'videoSubtitles.mode.label': 'Operación de subtítulos',
  'videoSubtitles.mode.convert': 'Convertir',
  'videoSubtitles.mode.retime': 'Ajustar tiempos',
  'videoSubtitles.mode.fix': 'Corregir',
  'videoSubtitles.mode.help':
    'Convertir cambia el formato; Ajustar tiempos desplaza y escala cada marca de tiempo; Corregir ordena las líneas y repara solapamientos y textos vacíos.',

  'videoSubtitles.convert.format.label': 'Formato de destino',
  'videoSubtitles.convert.format.help':
    'Convertir escribe <nombre>.<ext> junto a cada origen (se agrega el sufijo -2 en lugar de sobrescribir). Convertir al mismo formato escribe una copia normalizada.',

  'videoSubtitles.offset.label': 'Desplazamiento (segundos)',
  'videoSubtitles.offset.help':
    'Los valores positivos retrasan los subtítulos; los negativos los adelantan. Rango: -3600 a 3600 segundos.',
  'videoSubtitles.offset.error': 'Introduce un desplazamiento entre {min} y {max} segundos.',
  'videoSubtitles.scale.label': 'Factor de escala',
  'videoSubtitles.scale.help':
    'Estira o comprime la línea de tiempo respecto de cero: t\' = t × escala + desplazamiento. Rango: 0.1 a 10.',
  'videoSubtitles.scale.error': 'Introduce un factor de escala entre {min} y {max}.',
  'videoSubtitles.retime.empty':
    'Cambia el desplazamiento o el factor de escala para que los tiempos cambien.',

  'videoSubtitles.fix.overlaps.label': 'Corregir solapamientos y orden',
  'videoSubtitles.fix.overlaps.help':
    'Ordena las líneas por inicio y recorta el final de la línea anterior al inicio de la siguiente cuando se solapan.',
  'videoSubtitles.fix.empty.label': 'Eliminar líneas vacías',
  'videoSubtitles.fix.empty.help':
    'Quita las líneas cuyo texto está vacío o solo tiene espacios.',
  'videoSubtitles.fix.empty': 'Elige al menos una corrección.',

  'videoSubtitles.notes.conversion':
    'El formato ASS se conserva de forma aproximada: las etiquetas de formato se quitan al convertir a SRT/WebVTT y las etiquetas de SRT/WebVTT quedan como texto plano en ASS. Sin traducción, subidas ni procesamiento en la nube; un editor completo de subtítulos no forma parte de esta versión.',
  'videoSubtitles.notes.limits':
    'Límites: 8 MiB, 100.000 líneas y 16 KiB de texto por línea. Cada salida se vuelve a analizar para verificar su validez antes de publicarla; la entrada nunca se modifica.',

  'videoSubtitles.badge.convert': 'A {format}',
  'videoSubtitles.badge.retime': 'Tiempos',
  'videoSubtitles.badge.fix': 'Corregir',

  'videoSubtitles.action.convertIdle': 'Convertir subtítulos',
  'videoSubtitles.action.convertOne': 'Convertir 1 archivo',
  'videoSubtitles.action.convertMany': 'Convertir {count} archivos',
  'videoSubtitles.action.retimeIdle': 'Ajustar tiempos',
  'videoSubtitles.action.retimeOne': 'Ajustar 1 archivo',
  'videoSubtitles.action.retimeMany': 'Ajustar {count} archivos',
  'videoSubtitles.action.fixIdle': 'Corregir subtítulos',
  'videoSubtitles.action.fixOne': 'Corregir 1 archivo',
  'videoSubtitles.action.fixMany': 'Corregir {count} archivos',
  'videoSubtitles.action.busy': 'Procesando…',
  'videoSubtitles.action.cancel': 'Cancelar',
  'videoSubtitles.helper.addOne': 'Añade al menos un archivo de subtítulos.',
  'videoSubtitles.helper.blocked': 'Corrige los valores marcados para continuar.',
  'videoSubtitles.progress.aria': 'Progreso de subtítulos',
  'videoSubtitles.status.waiting': 'Esperando para empezar',

  'videoSubtitles.result.done': 'Subtítulos procesados.',
  'videoSubtitles.result.warningsAria': 'Avisos de subtítulos',

  'videoSubtitles.error.start': 'No se pudo iniciar el trabajo de subtítulos.',
  'videoSubtitles.error.plan': 'No se pudo planificar la salida.',
  'videoSubtitles.error.cancel': 'No se pudo cancelar el trabajo.',
  'videoSubtitles.error.openFile': 'No se pudo abrir el archivo.',
  'videoSubtitles.error.openFolder': 'No se pudo abrir la carpeta.',
  'videoSubtitles.error.status': 'No se pudo leer el estado del trabajo.',
  'videoSubtitles.error.inspect': 'No se pudieron leer los tamaños de archivo.',
} as const;
