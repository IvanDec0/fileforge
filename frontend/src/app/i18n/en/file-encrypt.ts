export const fileEncryptEn = {
  'fileEncrypt.eyebrow': 'Encrypt',
  'fileEncrypt.titleLead': 'Encrypt files with',
  'fileEncrypt.titleTail': 'age',
  'fileEncrypt.sub':
    'Encrypt files locally with a passphrase or an age public key. Output is written as <name>.age and verified before it appears.',
  'fileEncrypt.localBadge': 'Local only',

  'fileEncrypt.intake.title': 'Files',
  'fileEncrypt.intake.sub':
    'Any file type can be encrypted. The original file is never modified.',
  'fileEncrypt.intake.dropTitle': 'Drop files to encrypt',
  'fileEncrypt.intake.dropHint': 'Any file type. Nothing is uploaded.',
  'fileEncrypt.intake.dropAria': 'Add files to encrypt',
  'fileEncrypt.intake.choose': 'Choose files',
  'fileEncrypt.intake.clear': 'Clear',

  'fileEncrypt.notice.rejectedOne': '{name} skipped.',
  'fileEncrypt.notice.rejectedMany': '{count} files skipped.',
  'fileEncrypt.notice.duplicateOne': '{name} is already in the list.',
  'fileEncrypt.notice.duplicateMany': '{count} files are already in the list.',

  'fileEncrypt.options.title': 'Encryption',
  'fileEncrypt.options.sub':
    'Choose passphrase encryption or encrypt to an age X25519 recipient.',
  'fileEncrypt.options.badge': 'age',
  'fileEncrypt.mode.label': 'Mode',
  'fileEncrypt.mode.passphrase.label': 'Passphrase',
  'fileEncrypt.mode.passphrase.hint': 'Anyone with the passphrase can decrypt',
  'fileEncrypt.mode.recipient.label': 'Recipient key',
  'fileEncrypt.mode.recipient.hint': 'Only the matching identity file can decrypt',

  'fileEncrypt.password.label': 'Passphrase',
  'fileEncrypt.password.confirm': 'Confirm passphrase',
  'fileEncrypt.password.help':
    'The passphrase is used for this run only and is never saved.',
  'fileEncrypt.password.required': 'Enter a passphrase to encrypt.',
  'fileEncrypt.password.mismatch': 'The passphrases do not match.',

  'fileEncrypt.recipient.label': 'Recipient public key',
  'fileEncrypt.recipient.placeholder': 'age1...',
  'fileEncrypt.recipient.help':
    'A valid age X25519 public key begins with age1. Only the matching secret key can decrypt.',
  'fileEncrypt.recipient.required': 'Enter a recipient public key to encrypt.',

  'fileEncrypt.warning.lostPassphrase':
    'There is no password recovery: if the passphrase is lost, the encrypted file cannot be opened.',
  'fileEncrypt.warning.lostIdentity':
    'Keep the matching age identity file safe: without it, the encrypted file cannot be opened.',
  'fileEncrypt.warning.metadata':
    'age encrypts file contents only. File names and sizes remain visible.',
  'fileEncrypt.warning.notRemembered':
    'Passphrases are never saved, remembered or written to presets or history.',

  'fileEncrypt.destination.original': 'Next to each original',
  'fileEncrypt.destination.default': 'Default',
  'fileEncrypt.plan.title': 'Encrypted files',
  'fileEncrypt.plan.sub':
    'Each file is encrypted to <name>.age and verified before publishing.',

  'fileEncrypt.helper.addFile': 'Add at least one file to encrypt.',
  'fileEncrypt.helper.passwordRequired': 'Enter a passphrase to encrypt.',
  'fileEncrypt.helper.passwordMismatch': 'The passphrases do not match.',
  'fileEncrypt.helper.recipientRequired': 'Enter a recipient public key (age1...).',

  'fileEncrypt.action.idle': 'Encrypt files',
  'fileEncrypt.action.one': 'Encrypt 1 file',
  'fileEncrypt.action.many': 'Encrypt {count} files',
  'fileEncrypt.action.busy': 'Encrypting…',
  'fileEncrypt.action.planning': 'Planning…',
  'fileEncrypt.action.cancel': 'Cancel',

  'fileEncrypt.status.waiting': 'Waiting to encrypt',
  'fileEncrypt.results.aria': 'Encrypt results',
  'fileEncrypt.error.start': 'The encryption job could not be started.',
  'fileEncrypt.error.plan': 'The encryption plan failed.',
  'fileEncrypt.error.inspect': 'The selected files could not be inspected.',
  'fileEncrypt.error.status': 'The job status could not be read.',
  'fileEncrypt.error.cancel': 'The job could not be cancelled.',
  'fileEncrypt.error.openFile': 'The encrypted file could not be opened.',
  'fileEncrypt.error.openFolder': 'The folder could not be opened.',
} as const;
