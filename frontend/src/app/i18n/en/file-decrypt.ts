export const fileDecryptEn = {
  'fileDecrypt.eyebrow': 'Decrypt',
  'fileDecrypt.titleLead': 'Decrypt age files',
  'fileDecrypt.titleTail': 'locally',
  'fileDecrypt.sub':
    'Decrypt .age files with a passphrase or a local age identity file. Output names are collision-safe and the input is never overwritten.',
  'fileDecrypt.localBadge': 'Local only',

  'fileDecrypt.intake.title': 'Files',
  'fileDecrypt.intake.sub':
    '.age files are detected by header. Files without the extension are accepted when the age header is valid.',
  'fileDecrypt.intake.dropTitle': 'Drop .age files to decrypt',
  'fileDecrypt.intake.dropHint': '.age files. Nothing is uploaded.',
  'fileDecrypt.intake.dropAria': 'Add files to decrypt',
  'fileDecrypt.intake.choose': 'Choose files',
  'fileDecrypt.intake.clear': 'Clear',

  'fileDecrypt.notice.rejectedOne': '{name} skipped.',
  'fileDecrypt.notice.rejectedMany': '{count} files skipped.',
  'fileDecrypt.notice.duplicateOne': '{name} is already in the list.',
  'fileDecrypt.notice.duplicateMany': '{count} files are already in the list.',

  'fileDecrypt.options.title': 'Decryption',
  'fileDecrypt.options.sub':
    'Choose whether the file was encrypted with a passphrase or to an age identity.',
  'fileDecrypt.options.badge': 'age',
  'fileDecrypt.mode.label': 'Mode',
  'fileDecrypt.mode.passphrase.label': 'Passphrase',
  'fileDecrypt.mode.passphrase.hint': 'Use the passphrase that encrypted the file',
  'fileDecrypt.mode.identity.label': 'Identity file',
  'fileDecrypt.mode.identity.hint': 'Read a local age secret key file',

  'fileDecrypt.password.label': 'Passphrase',
  'fileDecrypt.password.help':
    'The passphrase is used for this run only and is never saved.',
  'fileDecrypt.password.required': 'Enter the passphrase to decrypt.',

  'fileDecrypt.identity.label': 'Identity file path',
  'fileDecrypt.identity.placeholder': '/path/to/age-identity.txt',
  'fileDecrypt.identity.help':
    'Path to a file containing an age secret key (AGE-SECRET-KEY-...). The file is read only while decrypting; its contents are never saved.',
  'fileDecrypt.identity.required': 'Choose an identity file to decrypt.',
  'fileDecrypt.identity.choose': 'Choose identity file',

  'fileDecrypt.warning.lost':
    'Decryption needs the matching passphrase or identity file. Without it the data cannot be recovered.',
  'fileDecrypt.warning.notRemembered':
    'Passphrases and identity contents are never saved, remembered or written to presets or history.',

  'fileDecrypt.destination.original': 'Next to each original',
  'fileDecrypt.destination.default': 'Default',
  'fileDecrypt.plan.title': 'Decrypted files',
  'fileDecrypt.plan.sub':
    'Each file is decrypted to a collision-safe name and verified before publishing.',

  'fileDecrypt.helper.addFile': 'Add at least one .age file to decrypt.',
  'fileDecrypt.helper.passwordRequired': 'Enter the passphrase to decrypt.',
  'fileDecrypt.helper.identityRequired': 'Choose an identity file to decrypt.',

  'fileDecrypt.action.idle': 'Decrypt files',
  'fileDecrypt.action.one': 'Decrypt 1 file',
  'fileDecrypt.action.many': 'Decrypt {count} files',
  'fileDecrypt.action.busy': 'Decrypting…',
  'fileDecrypt.action.planning': 'Planning…',
  'fileDecrypt.action.cancel': 'Cancel',

  'fileDecrypt.status.waiting': 'Waiting to decrypt',
  'fileDecrypt.results.aria': 'Decrypt results',
  'fileDecrypt.error.start': 'The decryption job could not be started.',
  'fileDecrypt.error.plan': 'The decryption plan failed.',
  'fileDecrypt.error.inspect': 'The selected files could not be inspected.',
  'fileDecrypt.error.status': 'The job status could not be read.',
  'fileDecrypt.error.cancel': 'The job could not be cancelled.',
  'fileDecrypt.error.openFile': 'The decrypted file could not be opened.',
  'fileDecrypt.error.openFolder': 'The folder could not be opened.',
} as const;
