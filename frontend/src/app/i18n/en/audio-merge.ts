/**
 * Copy for the multi-input audio merge page.
 */
export const audioMergeEn = {
  'audioMerge.page.eyebrow': 'AUDIO',
  'audioMerge.page.titleLead': 'Merge',
  'audioMerge.page.titleTail': 'audio',
  'audioMerge.page.sub':
    'Concatenate or mix multiple audio files in the order you choose, with optional fade in and fade out. Everything runs on this machine.',
  'audioMerge.intake.title': 'Audio files',
  'audioMerge.intake.sub':
    'Drop at least two audio files or choose them from your computer.',
  'audioMerge.intake.dropTitle': 'Drop audio here',
  'audioMerge.intake.dropHint':
    'MP3 · M4A · AAC · OPUS · OGG · WAV · FLAC · WMA · AIFF',
  'audioMerge.intake.dropAria': 'Drop or choose audio files to merge',
  'audioMerge.intake.orderHint':
    'Queue order is the concat order. Drag a row or use the arrows to reorder.',
  'audioMerge.output.sub':
    'Choose concat or mix, set optional fades and check where the file will go.',
  'audioMerge.output.badge': '{mode} · {count} files',
  'audioMerge.output.destinationFirst': 'Next to the first file',
  'audioMerge.mode.label': 'Merge mode',
  'audioMerge.mode.concat': 'Concatenate in order',
  'audioMerge.mode.mix': 'Mix / overlay',
  'audioMerge.mode.help':
    'Concat plays every input one after another; Mix overlays them and lasts as long as the longest input. Mix does not normalize levels.',
  'audioMerge.fadeIn.label': 'Fade in (s)',
  'audioMerge.fadeIn.help': '0 to 60 seconds at the start of the output.',
  'audioMerge.fadeOut.label': 'Fade out (s)',
  'audioMerge.fadeOut.help': '0 to 60 seconds at the end of the output.',
  'audioMerge.fade.error': 'Enter fade values between 0 and {max} seconds.',
  'audioMerge.helper.addOne': 'Add at least two audio files.',
  'audioMerge.helper.addOneMore': 'Add one more audio file to merge.',
  'audioMerge.container.help':
    'All inputs are decoded and re-encoded into the first input container: OGG becomes Opus, AAC becomes M4A and unsupported containers become MP3. The input files are never modified.',
  'audioMerge.action.idle': 'Merge audio',
  'audioMerge.action.one': 'Merge audio',
  'audioMerge.action.many': 'Merge {count} audio files',
  'audioMerge.action.busy': 'Merging…',
  'audioMerge.error.start': 'The audio merge could not start.',
  'audioMerge.error.plan': 'The output could not be planned.',
  'audioMerge.error.cancel': 'The job could not be cancelled.',
  'audioMerge.error.openFile': 'The file could not be opened.',
  'audioMerge.error.openFolder': 'The folder could not be opened.',
  'audioMerge.error.status': 'The job status could not be read.',
  'audioMerge.error.inspect': 'File sizes could not be read.',
} as const;
