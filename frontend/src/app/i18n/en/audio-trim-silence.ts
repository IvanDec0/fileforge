/**
 * Copy for the silence trimming page.
 */
export const audioTrimSilenceEn = {
  'audioTrimSilence.page.eyebrow': 'AUDIO',
  'audioTrimSilence.page.titleLead': 'Trim',
  'audioTrimSilence.page.titleTail': 'silence',
  'audioTrimSilence.page.sub':
    'Remove leading, trailing and interior dead air while keeping padding around speech. Everything runs on this machine.',
  'audioTrimSilence.intake.title': 'Audio files',
  'audioTrimSilence.intake.sub':
    'Drop audio files or choose them from your computer.',
  'audioTrimSilence.intake.dropTitle': 'Drop audio here',
  'audioTrimSilence.intake.dropHint':
    'MP3 · M4A · AAC · OPUS · OGG · WAV · FLAC · WMA · AIFF',
  'audioTrimSilence.intake.dropAria':
    'Drop or choose audio files to trim silence from',
  'audioTrimSilence.output.sub':
    'Set the silence threshold and padding, then check where the files will go.',
  'audioTrimSilence.option.thresholdLabel': 'Silence threshold (dB)',
  'audioTrimSilence.option.thresholdHelp':
    'Between -60 and -20 dB. Anything quieter counts as silence; -50 dB works for most recordings.',
  'audioTrimSilence.option.minSilenceLabel': 'Minimum silence (s)',
  'audioTrimSilence.option.minSilenceHelp':
    'Between 0.05 and 10 seconds. Shorter pauses are ignored.',
  'audioTrimSilence.option.paddingLabel': 'Padding around speech (s)',
  'audioTrimSilence.option.paddingHelp':
    'Between 0 and 2 seconds kept on each side of speech.',
  'audioTrimSilence.option.error':
    'Enter values within the allowed ranges.',
  'audioTrimSilence.policy.help':
    'If no removable silence is found, the audio is re-encoded unchanged with a no_silence_removed warning. A fully silent file is refused with a typed error.',
  'audioTrimSilence.output.summary':
    '{threshold} dB · {minSilence} s min · {padding} s pad',
  'audioTrimSilence.action.idle': 'Trim silence',
  'audioTrimSilence.action.one': 'Trim silence from 1 audio file',
  'audioTrimSilence.action.many': 'Trim silence from {count} audio files',
  'audioTrimSilence.action.busy': 'Trimming…',
  'audioTrimSilence.helper.addOne': 'Add at least one audio file.',
  'audioTrimSilence.error.start': 'Silence trimming could not start.',
  'audioTrimSilence.error.plan': 'The output could not be planned.',
  'audioTrimSilence.error.cancel': 'The job could not be cancelled.',
  'audioTrimSilence.error.openFile': 'The file could not be opened.',
  'audioTrimSilence.error.openFolder': 'The folder could not be opened.',
  'audioTrimSilence.error.status': 'The job status could not be read.',
  'audioTrimSilence.error.inspect': 'File sizes could not be read.',
} as const;
