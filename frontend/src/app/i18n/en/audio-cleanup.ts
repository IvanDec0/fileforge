/**
 * Copy for the audio cleanup page.
 */
export const audioCleanupEn = {
  'audioCleanup.page.eyebrow': 'AUDIO',
  'audioCleanup.page.titleLead': 'Clean up',
  'audioCleanup.page.titleTail': 'audio',
  'audioCleanup.page.sub':
    'Reduce background noise, hum, clicks and hiss with a voice or podcast preset, or build a custom filter chain. Everything runs on this machine.',
  'audioCleanup.intake.title': 'Audio files',
  'audioCleanup.intake.sub':
    'Drop audio files or choose them from your computer.',
  'audioCleanup.intake.dropTitle': 'Drop audio here',
  'audioCleanup.intake.dropHint':
    'MP3 · M4A · AAC · OPUS · OGG · WAV · FLAC · WMA · AIFF',
  'audioCleanup.intake.dropAria': 'Drop or choose audio files to clean up',
  'audioCleanup.output.sub':
    'Choose a preset or custom filter chain and check where the files will go.',
  'audioCleanup.preset.label': 'Cleanup preset',
  'audioCleanup.preset.light': 'Light',
  'audioCleanup.preset.voice': 'Voice',
  'audioCleanup.preset.podcast': 'Podcast',
  'audioCleanup.preset.custom': 'Custom',
  'audioCleanup.preset.help':
    'Light only reduces noise; Voice adds high-pass and compression; Podcast adds a noise gate; Custom exposes each filter.',
  'audioCleanup.denoise.label': 'Adaptive denoise',
  'audioCleanup.denoise.help':
    'Uses afftdn to estimate and subtract steady background noise.',
  'audioCleanup.strength.label': 'Denoise strength',
  'audioCleanup.strength.help':
    '1 to 100 maps to adaptive noise reduction from 1.0 dB to 30.0 dB.',
  'audioCleanup.strength.error': 'Enter a strength between {min} and {max}.',
  'audioCleanup.hum.label': 'Mains hum removal',
  'audioCleanup.hum.off': 'Off',
  'audioCleanup.hum.50': '50 Hz',
  'audioCleanup.hum.60': '60 Hz',
  'audioCleanup.hum.help':
    'Notches the fundamental hum frequency with a narrow band-reject filter.',
  'audioCleanup.noiseGate.label': 'Noise gate',
  'audioCleanup.noiseGate.help':
    'Attenuates quiet passages below the gate threshold.',
  'audioCleanup.declick.label': 'Declick',
  'audioCleanup.declick.help':
    'Removes impulsive clicks and crackles before the other filters.',
  'audioCleanup.custom.empty':
    'Choose at least one custom filter.',
  'audioCleanup.container.help':
    'The input container is kept: OGG saves as Opus, AAC as M4A and anything else as MP3. The input is never modified.',
  'audioCleanup.action.idle': 'Clean audio',
  'audioCleanup.action.one': 'Clean 1 audio file',
  'audioCleanup.action.many': 'Clean {count} audio files',
  'audioCleanup.action.busy': 'Cleaning…',
  'audioCleanup.helper.addOne': 'Add at least one audio file.',
  'audioCleanup.error.start': 'The audio cleanup could not start.',
  'audioCleanup.error.plan': 'The output could not be planned.',
  'audioCleanup.error.cancel': 'The job could not be cancelled.',
  'audioCleanup.error.openFile': 'The file could not be opened.',
  'audioCleanup.error.openFolder': 'The folder could not be opened.',
  'audioCleanup.error.status': 'The job status could not be read.',
  'audioCleanup.error.inspect': 'File sizes could not be read.',
} as const;
