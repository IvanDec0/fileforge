export const fileShredEn = {
  'fileShred.eyebrow': 'Shred',
  'fileShred.titleLead': 'Overwrite and',
  'fileShred.titleTail': 'remove files',
  'fileShred.sub':
    'Overwrite regular files with random bytes, truncate them and remove them in place. This is irreversible and runs entirely on your device.',
  'fileShred.localBadge': 'Local only',

  'fileShred.intake.title': 'Files',
  'fileShred.intake.sub':
    'Only regular files are accepted. Symbolic links and folders are refused untouched.',
  'fileShred.intake.dropTitle': 'Drop files to shred',
  'fileShred.intake.dropHint': 'Any file type. Nothing is uploaded.',
  'fileShred.intake.dropAria': 'Add files to shred',
  'fileShred.intake.choose': 'Choose files',
  'fileShred.intake.clear': 'Clear',

  'fileShred.notice.rejectedOne': '{name} skipped.',
  'fileShred.notice.rejectedMany': '{count} files skipped.',
  'fileShred.notice.duplicateOne': '{name} is already in the list.',
  'fileShred.notice.duplicateMany': '{count} files are already in the list.',

  'fileShred.warning.label': 'Irreversible action',
  'fileShred.warning.caveat':
    'Shredding overwrites each file with random bytes, truncates it and removes it. It cannot be undone. SSDs with TRIM, copy-on-write filesystems, journaled filesystems, RAID, snapshots and backups may retain copies; erasure cannot be guaranteed on those systems.',

  'fileShred.options.title': 'Shred options',
  'fileShred.options.sub':
    'Choose how many overwrite passes to write before the final truncate and remove.',
  'fileShred.options.badge': 'Confirm required',
  'fileShred.passes.label': 'Overwrite passes',
  'fileShred.passes.help':
    '1 pass is the default. More passes write more random data before the final truncate and remove.',
  'fileShred.passes.one': '1 pass (default)',
  'fileShred.passes.two': '2 passes',
  'fileShred.passes.three': '3 passes',

  'fileShred.helper.addFile':
    'Add at least one regular file to preview the shredding plan.',
  'fileShred.helper.planning': 'Checking the selected files…',
  'fileShred.helper.blocked':
    'Resolve the highlighted files before shredding. Symbolic links and folders are never touched.',

  'fileShred.action.idle': 'Shred files',
  'fileShred.action.one': 'Shred 1 file',
  'fileShred.action.many': 'Shred {count} files',
  'fileShred.action.busy': 'Shredding…',
  'fileShred.action.planning': 'Checking files…',
  'fileShred.action.cancel': 'Cancel',

  'fileShred.preview.title': 'Preview',
  'fileShred.preview.sub':
    'These exact files will be overwritten and removed. Nothing happens until you confirm.',
  'fileShred.preview.aria': 'Shred preview',
  'fileShred.preview.empty': 'Add files to see what will be shredded.',
  'fileShred.preview.loading': 'Checking files…',
  'fileShred.preview.ready': 'Planned',

  'fileShred.confirm.title': 'Shred files irreversibly?',
  'fileShred.confirm.body':
    'This will overwrite, truncate and remove {files}. This cannot be undone.',
  'fileShred.confirm.caveat':
    'SSDs with TRIM, copy-on-write filesystems, journaled filesystems, RAID, snapshots and backups may retain copies. No tool can guarantee erasure on those systems.',
  'fileShred.confirm.cancel': 'Go back',
  'fileShred.confirm.run': 'Shred {files}',

  'fileShred.status.waiting': 'Waiting to shred',
  'fileShred.results.aria': 'Shred results',
  'fileShred.error.start': 'The shred job could not be started.',
  'fileShred.error.plan': 'The shred preview could not be built.',
  'fileShred.error.inspect': 'The selected files could not be inspected.',
  'fileShred.error.status': 'The job status could not be read.',
  'fileShred.error.cancel': 'The job could not be cancelled.',
  'fileShred.error.openFile': 'The file could not be opened.',
  'fileShred.error.openFolder': 'The folder could not be opened.',

  'fileShred.problem.inputRequired': 'Add a file.',
  'fileShred.problem.inputNotFound': 'This file was not found.',
  'fileShred.problem.duplicateInput': 'This file was added twice.',
  'fileShred.problem.symlinkRefused':
    'Symbolic links are refused; the link target is never touched.',
  'fileShred.problem.directoryRefused':
    'Folders are refused; shred accepts regular files only.',
  'fileShred.problem.notRegular': 'This is not a regular file.',
  'fileShred.problem.optionInvalid': 'Check the shred options.',
  'fileShred.problem.passesInvalid': 'Passes must be between 1 and 3.',
  'fileShred.problem.planStale':
    'The files changed since the preview. Review and confirm again.',
  'fileShred.problem.planMismatch':
    'The plan no longer matches this file. Plan the job again.',
  'fileShred.problem.confirmRequired':
    'Review the preview and confirm before shredding.',
  'fileShred.problem.sourceChanged':
    'This file changed since the preview. Plan the job again.',
} as const;
