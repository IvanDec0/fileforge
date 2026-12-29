export const videoRemuxEn = {
  'videoRemux.page.eyebrow': 'VIDEO',
  'videoRemux.page.titleLead': 'Remux',
  'videoRemux.page.titleTail': 'video',
  'videoRemux.page.sub':
    "Inspect a video's streams, choose which tracks to keep, edit languages and titles, add external subtitles and switch containers without re-encoding video or audio.",
  'videoRemux.page.localBadge': 'Local only',

  'videoRemux.intake.title': 'Source video',
  'videoRemux.intake.sub': 'Drop one video or choose it from your computer.',
  'videoRemux.intake.dropTitle': 'Drop a video here',
  'videoRemux.intake.dropHint': 'MP4 · MOV · MKV · WebM',
  'videoRemux.intake.dropAria': 'Drop or choose a video',
  'videoRemux.intake.actionsAria': 'Video selection actions',
  'videoRemux.intake.choose': 'Choose video',
  'videoRemux.intake.clear': 'Clear',

  'videoRemux.notice.filesOne': "1 file wasn't added.",
  'videoRemux.notice.filesMany': "{count} files weren't added.",
  'videoRemux.notice.extensionOne': "{extension} isn't supported.",
  'videoRemux.notice.extensionsMany': "{head} and {tail} aren't supported.",

  'videoRemux.probe.loading': 'Reading streams and chapters…',
  'videoRemux.probe.error': 'The video streams could not be read.',
  'videoRemux.probe.retry': 'Retry',

  'videoRemux.output.title': 'Output',
  'videoRemux.output.sub':
    'Choose the container and review where the remuxed file will go.',
  'videoRemux.output.destinationEach': 'Next to the original',
  'videoRemux.output.useOriginalFolders': 'Use original folder',

  'videoRemux.container.label': 'Container',
  'videoRemux.container.help':
    'Same keeps the source container; MKV accepts most codecs and attachments; MP4 needs MP4-compatible codecs and converts subtitles to mov_text.',
  'videoRemux.container.same': 'Same as source',
  'videoRemux.container.mkv': 'MKV (Matroska)',
  'videoRemux.container.mp4': 'MP4',

  'videoRemux.tracks.title': 'Tracks',
  'videoRemux.tracks.sub':
    'Keep or drop source streams and edit their language and title tags.',
  'videoRemux.tracks.aria': 'Source tracks',
  'videoRemux.tracks.keep': 'Keep track',
  'videoRemux.tracks.default': 'Default',
  'videoRemux.tracks.forced': 'Forced',
  'videoRemux.tracks.language': 'Language',
  'videoRemux.tracks.titleLabel': 'Title',
  'videoRemux.tracks.languagePlaceholder': 'e.g. eng',
  'videoRemux.tracks.titlePlaceholder': 'Track title',
  'videoRemux.tracks.channels': '{count} ch',
  'videoRemux.tracks.group.video': 'Video',
  'videoRemux.tracks.group.audio': 'Audio',
  'videoRemux.tracks.group.subtitle': 'Subtitles',
  'videoRemux.tracks.group.attachment': 'Attachments',
  'videoRemux.tracks.attachmentsMkvOnly': 'Attachments are kept only in MKV.',
  'videoRemux.tracks.error.keepVideo': 'Keep at least one video track.',
  'videoRemux.tracks.error.noVideo': 'The selected file has no video stream.',
  'videoRemux.tracks.empty': 'No selectable tracks were reported.',

  'videoRemux.subtitles.title': 'External subtitles',
  'videoRemux.subtitles.sub':
    'Embed SRT, WebVTT or ASS/SSA files; MP4 and WebM convert subtitles automatically.',
  'videoRemux.subtitles.add': 'Add subtitle',
  'videoRemux.subtitles.remove': 'Remove subtitle',
  'videoRemux.subtitles.path': 'Subtitle file',
  'videoRemux.subtitles.pathPlaceholder': '/path/to/subtitles.srt',
  'videoRemux.subtitles.browse': 'Browse',
  'videoRemux.subtitles.language': 'Language',
  'videoRemux.subtitles.titleLabel': 'Title',
  'videoRemux.subtitles.hint':
    'Up to 16 subtitle files. Omitted language and title tags are left unset.',

  'videoRemux.notes.copy':
    'Video and audio are always stream-copied with -c copy; nothing is re-encoded. Subtitles are copied in MKV and converted to mov_text for MP4 or WebVTT for WebM; ASS/SSA styling is stripped when converted to mov_text.',
  'videoRemux.notes.limits':
    'Up to 64 streams and 16 subtitle files. Chapters and global metadata are preserved, and the staged output is verified with ffprobe before publishing. The input is never modified.',

  'videoRemux.badge.same': 'Same container',
  'videoRemux.badge.mkv': 'MKV',
  'videoRemux.badge.mp4': 'MP4',

  'videoRemux.action.idle': 'Remux video',
  'videoRemux.action.one': 'Remux 1 video',
  'videoRemux.action.busy': 'Remuxing…',
  'videoRemux.action.cancel': 'Cancel',
  'videoRemux.action.helper.addOne': 'Add one video to start.',
  'videoRemux.helper.probing': 'Reading the source streams…',
  'videoRemux.helper.blocked': 'Fix the highlighted track selection to continue.',
  'videoRemux.progress.aria': 'Remux progress',
  'videoRemux.status.waiting': 'Waiting to start',

  'videoRemux.result.done': 'Video remuxed.',
  'videoRemux.result.warningsAria': 'Remux warnings',

  'videoRemux.error.start': 'The remux job could not start.',
  'videoRemux.error.plan': 'The output could not be planned.',
  'videoRemux.error.cancel': 'The job could not be cancelled.',
  'videoRemux.error.openFile': 'The file could not be opened.',
  'videoRemux.error.openFolder': 'The folder could not be opened.',
  'videoRemux.error.status': 'The job status could not be read.',
  'videoRemux.error.inspect': 'File sizes could not be read.',
} as const;
