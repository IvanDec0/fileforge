export const fileSplitEn = {
  'fileSplit.eyebrow': 'Split',
  'fileSplit.titleLead': 'Split files into',
  'fileSplit.titleTail': 'numbered parts',
  'fileSplit.sub':
    'Cut files into numbered .partNNN pieces with a deterministic SHA-256 manifest. Output is staged and verified before it appears.',
  'fileSplit.localBadge': 'Local only',

  'fileSplit.intake.title': 'Files',
  'fileSplit.intake.sub':
    'Any regular file can be split. Folders and symbolic links are refused.',
  'fileSplit.intake.dropTitle': 'Drop files to split',
  'fileSplit.intake.dropHint': 'Any file type. Nothing is uploaded.',
  'fileSplit.intake.dropAria': 'Add files to split',
  'fileSplit.intake.choose': 'Choose files',
  'fileSplit.intake.clear': 'Clear',

  'fileSplit.notice.rejectedOne': '{name} skipped.',
  'fileSplit.notice.rejectedMany': '{count} files skipped.',
  'fileSplit.notice.duplicateOne': '{name} is already in the list.',
  'fileSplit.notice.duplicateMany': '{count} files are already in the list.',

  'fileSplit.formatInfo':
    'Each file goes into its own <name>_parts folder as <stem>.partNNN pieces plus a <stem>.parts.json manifest with the original name, size, SHA-256 and part sizes.',

  'fileSplit.options.title': 'Split options',
  'fileSplit.options.sub':
    'Choose how large each part should be. Parts never overwrite existing files.',
  'fileSplit.options.badge': 'Verified manifest',
  'fileSplit.partSize.label': 'Part size',
  'fileSplit.partSize.help':
    'Between 1 KB and 8 GB in size, and at most 10,000 parts per file.',
  'fileSplit.partSize.unitLabel': 'Unit',
  'fileSplit.partSize.unit.KB': 'KB',
  'fileSplit.partSize.unit.MB': 'MB',
  'fileSplit.partSize.invalid': 'Enter a positive part size.',
  'fileSplit.partSize.tooSmall': 'The part size must be at least 1 KB.',
  'fileSplit.partSize.tooLarge': 'The part size can be at most 8 GB (8192 MB).',
  'fileSplit.partSize.approximate':
    'About {count} parts across the selected files.',
  'fileSplit.partSize.selected': '{size} per part',

  'fileSplit.helper.addFile': 'Add at least one file to split.',
  'fileSplit.helper.invalidPartSize': 'Fix the part size before planning.',
  'fileSplit.helper.overLimit': 'Split at most 100 files per job.',

  'fileSplit.destination.default': 'Next to each original',
  'fileSplit.destination.original': 'Next to each original',
  'fileSplit.plan.title': 'Split output',
  'fileSplit.plan.sub':
    'Each file is written into a collision-safe folder and verified before publishing.',

  'fileSplit.action.idle': 'Split files',
  'fileSplit.action.one': 'Split 1 file',
  'fileSplit.action.many': 'Split {count} files',
  'fileSplit.action.busy': 'Splitting…',
  'fileSplit.action.planning': 'Planning…',
  'fileSplit.action.cancel': 'Cancel',

  'fileSplit.status.waiting': 'Waiting to split',
  'fileSplit.results.aria': 'Split results',
  'fileSplit.error.start': 'The split job could not be started.',
  'fileSplit.error.plan': 'The split plan failed.',
  'fileSplit.error.inspect': 'The selected files could not be inspected.',
  'fileSplit.error.status': 'The job status could not be read.',
  'fileSplit.error.cancel': 'The job could not be cancelled.',
  'fileSplit.error.openFile': 'The split folder could not be opened.',
  'fileSplit.error.openFolder': 'The split folder could not be opened.',
} as const;
