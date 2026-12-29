export const toolErrorEn = {
  'toolError.outputExists.title': 'A file with that name already exists.',
  'toolError.outputExists.description':
    "FileForge won't overwrite it. Choose another name or folder.",
  'toolError.outputDirUnusable.title': "That folder can't be used.",
  'toolError.outputDirUnusable.description':
    'Choose a folder you can write to.',
  'toolError.inputNotFound.title': "That file couldn't be found.",
  'toolError.inputNotFound.description':
    'It may have been moved or deleted. Add it again.',
  'toolError.formatUnsupported.title': "That format isn't supported.",
  'toolError.formatUnsupported.description':
    'Choose a supported format or a different file.',
  'toolError.offline.title': 'Offline mode blocked this action.',
  'toolError.offline.description': 'Turn off Offline mode in Settings → Privacy to allow the request.',
  'toolError.dependencyMissing.title': 'A required tool is missing.',
  'toolError.dependencyMissing.description':
    'Install the missing dependency and try again.',
  'toolError.protectedInput.title': 'This PDF is password-protected.',
  'toolError.protectedInput.description':
    'Open it once with the password, save an unlocked copy, and add that file instead.',
  'toolError.cancelled.title': 'Cancelled.',
  'toolError.cancelled.description': 'No files were changed.',
  'toolError.noBookmarks.title': 'This PDF has no bookmarks.',
  'toolError.noBookmarks.description':
    'Choose Every page, Page ranges, Selected pages or Pages per file instead.',
  'toolError.unclassified.title': 'This error was not classified.',
  'toolError.unclassified.description':
    'Open Details for the technical cause. FileForge will not retry it automatically.',
  'toolError.checksumMismatch.title': 'Checksum mismatch.',
  'toolError.checksumMismatch.description':
    'This file does not match the expected digest. It may have changed or be damaged.',
  'toolError.sidecarMissing.title': 'No checksum file was found.',
  'toolError.sidecarMissing.description':
    'Generate a sidecar first, or choose the checksum file that lists these files.',
  'toolError.sidecarInvalid.title': "That checksum file can't be used.",
  'toolError.sidecarInvalid.description':
    'It has no usable digest line for this file. Choose another checksum file.',
  'toolError.invalidPassword.title': 'The certificate password is incorrect.',
  'toolError.invalidPassword.description':
    'Enter the password for the PKCS#12 certificate and try again.',
  'toolError.invalidCertificate.title':
    'The certificate or key could not be used.',
  'toolError.invalidCertificate.description':
    'Choose a valid PKCS#12 file, or a PEM certificate with its matching private key.',
  'toolError.alreadySigned.title': 'This PDF already has a signature.',
  'toolError.alreadySigned.description':
    'PAdES B-B signing does not support countersigning. Use a PDF without existing signatures.',
  'toolError.trustBundleInvalid.title': "That trust bundle can't be used.",
  'toolError.trustBundleInvalid.description':
    'Choose a PEM file with root and intermediate certificates.',
  'toolError.redactionInvalidTarget.title': 'Check the redaction targets.',
  'toolError.redactionInvalidTarget.description':
    'Fix the terms, regular expressions, page filter or regions and try again.',
  'toolError.redactionNoMatches.title': 'No matching content was found.',
  'toolError.redactionNoMatches.description':
    'Adjust the terms, regexes, pages filter or regions and try again.',
  'toolError.redactionUnsupported.title':
    'This PDF has content that cannot be redacted safely.',
  'toolError.redactionUnsupported.description':
    'Type3 or vertical text, unsupported images and intersecting inline images fail closed. Enable the matching advanced removal option or flatten or convert the PDF first.',
  'toolError.redactionOptionalContent.title':
    'This PDF has hidden or undetermined layers.',
  'toolError.redactionOptionalContent.description':
    'Turn on Strip hidden layers for hidden layers, or remove the layers and undetermined visibility before redacting.',
  'toolError.invalidOptions.title': 'Check the inputs and options.',
  'toolError.invalidOptions.description':
    'Fix the highlighted values and try again.',
  'toolError.invalidInput.title': "That file can't be used.",
  'toolError.invalidInput.description':
    'Check that the file is valid and matches what the tool expects.',
  'toolError.wrongPassphrase.title': 'The passphrase is incorrect.',
  'toolError.wrongPassphrase.description':
    'This file was not encrypted with that passphrase. Enter the right passphrase and try again.',
  'toolError.wrongIdentity.title': 'The identity file does not match.',
  'toolError.wrongIdentity.description':
    'Choose the age identity file that matches the recipient of this file.',
  'toolError.invalidIdentity.title': "That identity file can't be used.",
  'toolError.invalidIdentity.description':
    'Choose a file containing an age secret key (AGE-SECRET-KEY-...).',
  'toolError.tamperedInput.title': 'The encrypted file is damaged or was modified.',
  'toolError.tamperedInput.description':
    'age authentication failed. Restore an intact copy and try again.',
  'toolError.shredConfirmRequired.title': 'Confirm before shredding.',
  'toolError.shredConfirmRequired.description':
    'Review the preview and confirm the irreversible overwrite before running.',
  'toolError.shredRefused.title': 'This file cannot be shredded safely.',
  'toolError.shredRefused.description':
    'Shred only accepts regular files; symbolic links and folders are refused untouched.',
  'toolError.generic.title': 'Something went wrong.',
} as const;
