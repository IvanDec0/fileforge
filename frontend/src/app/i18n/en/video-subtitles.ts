export const videoSubtitlesEn = {
  'videoSubtitles.page.eyebrow': 'VIDEO',
  'videoSubtitles.page.titleLead': 'Subtitle',
  'videoSubtitles.page.titleTail': 'tools',
  'videoSubtitles.page.sub':
    'Convert SRT, WebVTT and ASS subtitles, shift or scale their timing, and fix overlaps, ordering and empty cues. Everything runs on this machine.',
  'videoSubtitles.page.localBadge': 'Local only',

  'videoSubtitles.intake.title': 'Subtitles',
  'videoSubtitles.intake.sub': 'Drop subtitle files or choose them from your computer.',
  'videoSubtitles.intake.dropTitle': 'Drop subtitles here',
  'videoSubtitles.intake.dropHint': 'SRT · WebVTT · ASS · SSA',
  'videoSubtitles.intake.dropAria': 'Drop or choose subtitle files',
  'videoSubtitles.intake.actionsAria': 'Subtitle file selection actions',
  'videoSubtitles.intake.choose': 'Choose files',
  'videoSubtitles.intake.clear': 'Clear',

  'videoSubtitles.notice.filesOne': "1 file wasn't added.",
  'videoSubtitles.notice.filesMany': "{count} files weren't added.",
  'videoSubtitles.notice.extensionOne': "{extension} isn't supported.",
  'videoSubtitles.notice.extensionsMany': "{head} and {tail} aren't supported.",

  'videoSubtitles.output.title': 'Output',
  'videoSubtitles.output.sub':
    'Choose a mode, check the options and where the files will go.',
  'videoSubtitles.output.destinationEach': 'Next to each original',
  'videoSubtitles.output.useOriginalFolders': 'Use original folders',

  'videoSubtitles.mode.label': 'Subtitle operation',
  'videoSubtitles.mode.convert': 'Convert',
  'videoSubtitles.mode.retime': 'Retime',
  'videoSubtitles.mode.fix': 'Fix',
  'videoSubtitles.mode.help':
    'Convert changes the format; Retime shifts and scales every timestamp; Fix sorts cues and repairs overlaps and empty text.',

  'videoSubtitles.convert.format.label': 'Target format',
  'videoSubtitles.convert.format.help':
    'Convert writes <name>.<ext> next to each source (a -2 suffix is added instead of overwriting). Converting to the same format writes a normalized copy.',

  'videoSubtitles.offset.label': 'Offset (seconds)',
  'videoSubtitles.offset.help':
    'Positive values delay subtitles; negative values start them earlier. Range: -3600 to 3600 seconds.',
  'videoSubtitles.offset.error': 'Enter an offset between {min} and {max} seconds.',
  'videoSubtitles.scale.label': 'Scale factor',
  'videoSubtitles.scale.help':
    'Stretches or shrinks the timeline around zero: t\' = t × scale + offset. Range: 0.1 to 10.',
  'videoSubtitles.scale.error': 'Enter a scale factor between {min} and {max}.',
  'videoSubtitles.retime.empty':
    'Change the offset or the scale factor so the timing actually changes.',

  'videoSubtitles.fix.overlaps.label': 'Fix overlaps and ordering',
  'videoSubtitles.fix.overlaps.help':
    'Sorts cues by start time and trims the earlier cue to the next cue start when they overlap.',
  'videoSubtitles.fix.empty.label': 'Drop empty cues',
  'videoSubtitles.fix.empty.help':
    'Removes cues whose text is empty or whitespace only.',
  'videoSubtitles.fix.empty': 'Choose at least one fix.',

  'videoSubtitles.notes.conversion':
    'ASS formatting is best-effort: override tags are stripped for SRT/WebVTT and SRT/WebVTT styling tags stay as plain text in ASS. No translation, uploads or cloud processing; a full subtitle editor is not part of this version.',
  'videoSubtitles.notes.limits':
    'Capped at 8 MiB, 100,000 cues and 16 KiB of text per cue. Outputs are re-parsed to verify validity before publishing; the input is never modified.',

  'videoSubtitles.badge.convert': 'To {format}',
  'videoSubtitles.badge.retime': 'Retime',
  'videoSubtitles.badge.fix': 'Fix',

  'videoSubtitles.action.convertIdle': 'Convert subtitles',
  'videoSubtitles.action.convertOne': 'Convert 1 file',
  'videoSubtitles.action.convertMany': 'Convert {count} files',
  'videoSubtitles.action.retimeIdle': 'Retime subtitles',
  'videoSubtitles.action.retimeOne': 'Retime 1 file',
  'videoSubtitles.action.retimeMany': 'Retime {count} files',
  'videoSubtitles.action.fixIdle': 'Fix subtitles',
  'videoSubtitles.action.fixOne': 'Fix 1 file',
  'videoSubtitles.action.fixMany': 'Fix {count} files',
  'videoSubtitles.action.busy': 'Processing…',
  'videoSubtitles.action.cancel': 'Cancel',
  'videoSubtitles.helper.addOne': 'Add at least one subtitle file.',
  'videoSubtitles.helper.blocked': 'Fix the highlighted values to continue.',
  'videoSubtitles.progress.aria': 'Subtitle progress',
  'videoSubtitles.status.waiting': 'Waiting to start',

  'videoSubtitles.result.done': 'Subtitles processed.',
  'videoSubtitles.result.warningsAria': 'Subtitle warnings',

  'videoSubtitles.error.start': 'The subtitle job could not start.',
  'videoSubtitles.error.plan': 'The output could not be planned.',
  'videoSubtitles.error.cancel': 'The job could not be cancelled.',
  'videoSubtitles.error.openFile': 'The file could not be opened.',
  'videoSubtitles.error.openFolder': 'The folder could not be opened.',
  'videoSubtitles.error.status': 'The job status could not be read.',
  'videoSubtitles.error.inspect': 'File sizes could not be read.',
} as const;
