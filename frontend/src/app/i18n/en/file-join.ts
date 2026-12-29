export const fileJoinEn = {
  'fileJoin.eyebrow': 'Join',
  'fileJoin.titleLead': 'Join parts into',
  'fileJoin.titleTail': 'one file',
  'fileJoin.sub':
    'Join .partNNN pieces back into one file. A sibling .parts.json manifest restores the original name and verifies the SHA-256.',
  'fileJoin.localBadge': 'Local only',

  'fileJoin.intake.title': 'Part files',
  'fileJoin.intake.sub':
    'Pick any .partNNN piece; sibling parts are discovered automatically from .part001.',
  'fileJoin.intake.dropTitle': 'Drop a .partNNN file to join',
  'fileJoin.intake.dropHint': 'Pick any part of the same set. Nothing is uploaded.',
  'fileJoin.intake.dropAria': 'Add a part file to join',
  'fileJoin.intake.choose': 'Choose part file',
  'fileJoin.intake.clear': 'Clear',

  'fileJoin.notice.rejectedOne': '{name} skipped.',
  'fileJoin.notice.rejectedMany': '{count} files skipped.',
  'fileJoin.notice.duplicateOne': '{name} is already in the list.',
  'fileJoin.notice.duplicateMany': '{count} files are already in the list.',

  'fileJoin.formatInfo':
    'Parts must be numbered contiguously from .part001 in the same folder. When the parts manifest is present, the original file name and SHA-256 are checked before publishing; without it, only sizes and contiguity are verified.',

  'fileJoin.options.title': 'Join options',
  'fileJoin.options.sub':
    'The output name comes from the manifest, or from the part name when no manifest exists.',
  'fileJoin.options.badge': 'Contiguous parts',

  'fileJoin.destination.default': 'Beside the parts',
  'fileJoin.destination.original': 'Beside the parts',
  'fileJoin.plan.title': 'Joined file',
  'fileJoin.plan.sub':
    'The output is staged, verified and published without overwriting existing files.',

  'fileJoin.helper.addFile': 'Add one .partNNN file to plan the join.',
  'fileJoin.helper.oneFile':
    'Select exactly one part file; its siblings are discovered automatically.',
  'fileJoin.helper.planning': 'Checking the parts…',

  'fileJoin.action.idle': 'Join parts',
  'fileJoin.action.one': 'Join parts',
  'fileJoin.action.busy': 'Joining…',
  'fileJoin.action.planning': 'Planning…',
  'fileJoin.action.cancel': 'Cancel',

  'fileJoin.status.waiting': 'Waiting to join',
  'fileJoin.results.aria': 'Join results',
  'fileJoin.error.start': 'The join job could not be started.',
  'fileJoin.error.plan': 'The join plan failed.',
  'fileJoin.error.inspect': 'The selected file could not be inspected.',
  'fileJoin.error.status': 'The job status could not be read.',
  'fileJoin.error.cancel': 'The job could not be cancelled.',
  'fileJoin.error.openFile': 'The joined file could not be opened.',
  'fileJoin.error.openFolder': 'The folder could not be opened.',
} as const;
