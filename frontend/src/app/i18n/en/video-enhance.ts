export const videoEnhanceEn = {
  'videoEnhance.page.eyebrow': 'VIDEO',
  'videoEnhance.page.titleLead': 'Enhance',
  'videoEnhance.page.titleTail': 'video',
  'videoEnhance.page.sub':
    'Stabilize shaky footage and reduce noise, banding, flicker and interlacing with ffmpeg presets. Everything runs on this machine.',
  'videoEnhance.page.localBadge': 'Local only',

  'videoEnhance.intake.title': 'Videos',
  'videoEnhance.intake.sub': 'Drop videos or choose them from your computer.',
  'videoEnhance.intake.dropTitle': 'Drop videos here',
  'videoEnhance.intake.dropHint': 'MP4 · MOV · MKV · WebM',
  'videoEnhance.intake.dropAria': 'Drop or choose videos to enhance',
  'videoEnhance.intake.actionsAria': 'Video selection actions',
  'videoEnhance.intake.choose': 'Choose videos',
  'videoEnhance.intake.clear': 'Clear',

  'videoEnhance.notice.filesOne': "1 file wasn't added.",
  'videoEnhance.notice.filesMany': "{count} files weren't added.",
  'videoEnhance.notice.extensionOne': "{extension} isn't supported.",
  'videoEnhance.notice.extensionsMany': "{head} and {tail} aren't supported.",

  'videoEnhance.output.title': 'Output',
  'videoEnhance.output.sub':
    'Choose a preset or custom effects and check where the files will go.',
  'videoEnhance.output.destinationEach': 'Next to each original',
  'videoEnhance.output.useOriginalFolders': 'Use original folders',

  'videoEnhance.preset.label': 'Enhancement preset',
  'videoEnhance.preset.phone-shaky': 'Phone shaky',
  'videoEnhance.preset.low-light': 'Low light',
  'videoEnhance.preset.old-tape': 'Old tape',
  'videoEnhance.preset.banding': 'Banding',
  'videoEnhance.preset.custom': 'Custom',
  'videoEnhance.preset.help':
    'Phone shaky adds two-pass vidstab stabilization and light denoise; Low light denoises strongly and debands; Old tape deinterlaces, denoises and deflickers; Banding debands and lightly denoises; Custom exposes each effect.',

  'videoEnhance.stabilize.label': 'Stabilize (two-pass vidstab)',
  'videoEnhance.stabilize.help':
    'Runs vidstabdetect first, then vidstabtransform in the encode pass. It adds roughly one extra pass of time.',
  'videoEnhance.shakiness.label': 'Shakiness',
  'videoEnhance.shakiness.help':
    '1 (little) to 10 (very strong and quick camera motion). Accuracy is fixed at 15.',
  'videoEnhance.shakiness.error':
    'Enter a shakiness value between {min} and {max}.',
  'videoEnhance.smoothing.label': 'Smoothing (frames)',
  'videoEnhance.smoothing.help':
    'Low-pass smoothing window used by vidstabtransform, 0 to 1000 frames (default 15).',
  'videoEnhance.smoothing.error':
    'Enter a smoothing value between {min} and {max}.',

  'videoEnhance.denoise.label': 'Denoise (hqdn3d)',
  'videoEnhance.denoise.off': 'Off',
  'videoEnhance.denoise.light': 'Light',
  'videoEnhance.denoise.medium': 'Medium',
  'videoEnhance.denoise.strong': 'Strong',
  'videoEnhance.denoise.help':
    'High Quality 3D Denoiser strength; higher levels remove more noise and fine texture.',

  'videoEnhance.deband.label': 'Deband',
  'videoEnhance.deband.help':
    'Smooths colour banding in gradients with the ffmpeg deband filter.',
  'videoEnhance.deflicker.label': 'Deflicker',
  'videoEnhance.deflicker.help':
    'Removes temporal luminance flicker across frames.',
  'videoEnhance.deinterlace.label': 'Deinterlace',
  'videoEnhance.deinterlace.help':
    'Adds yadif before the other filters for interlaced sources.',

  'videoEnhance.custom.empty': 'Choose at least one custom effect.',
  'videoEnhance.container.help':
    'WebM inputs stay WebM; MP4, MOV and MKV save as MP4. Audio is copied when the container is compatible, otherwise it is re-encoded.',
  'videoEnhance.caps.help':
    'Capped at 10 minutes and 1920 × 1080 (1080 × 1920 portrait). Every output is re-encoded and verified with ffprobe before publishing; the input is never modified.',

  'videoEnhance.action.idle': 'Enhance video',
  'videoEnhance.action.one': 'Enhance 1 video',
  'videoEnhance.action.many': 'Enhance {count} videos',
  'videoEnhance.action.busy': 'Enhancing…',
  'videoEnhance.action.cancel': 'Cancel',
  'videoEnhance.helper.addOne': 'Add at least one video to enhance.',
  'videoEnhance.progress.aria': 'Video enhancement progress',
  'videoEnhance.status.waiting': 'Waiting to start',

  'videoEnhance.error.start': 'The enhancement could not start.',
  'videoEnhance.error.plan': 'The output could not be planned.',
  'videoEnhance.error.cancel': 'The job could not be cancelled.',
  'videoEnhance.error.openFile': 'The file could not be opened.',
  'videoEnhance.error.openFolder': 'The folder could not be opened.',
  'videoEnhance.error.status': 'The job status could not be read.',
  'videoEnhance.error.inspect': 'File sizes could not be read.',
} as const;
