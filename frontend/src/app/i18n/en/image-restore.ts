export const imageRestoreEn = {
  'imageRestore.page.eyebrow': 'IMAGE',
  'imageRestore.page.titleLead': 'Restore',
  'imageRestore.page.titleTail': 'Faces',
  'imageRestore.page.sub':
    'Restore faces in photos locally with pinned ONNX models. Detection and restoration stay on this machine.',
  'imageRestore.page.localBadge': 'Local only',
  'imageRestore.pack.engineFallback': 'Face restoration engine',
  'imageRestore.pack.modelFallback': 'Face restoration model',
  'imageRestore.pack.detectorFallback': 'Face detection model',
  'imageRestore.pack.checkErrorTitle':
    'The face restoration pack could not be checked.',
  'imageRestore.pack.checkErrorDetail':
    'Recheck the pack, or run Install / repair in Settings.',
  'imageRestore.pack.needsRepairTitle':
    'The face restoration pack needs repair.',
  'imageRestore.pack.missingTitle':
    'The face restoration pack is not installed.',
  'imageRestore.pack.detail':
    'It downloads the face restoration model and reuses the face detection model once ({size}) and runs entirely on this machine.',
  'imageRestore.pack.size': 'about 148 MB',
  'imageRestore.pack.install': 'Install restoration pack ({size} model)',
  'imageRestore.pack.installFailed':
    'The face restoration pack install could not start. Try again or use Settings.',
  'imageRestore.pack.cancel': 'Cancel install',
  'imageRestore.pack.cancelling': 'Cancelling…',
  'imageRestore.pack.progressAria': 'Face restoration pack install progress',
  'imageRestore.pack.badge.checking': 'Checking pack…',
  'imageRestore.pack.badge.ready': 'Pack ready',
  'imageRestore.pack.badge.missing': 'Pack missing',
  'imageRestore.pack.openSettings': 'Open Settings',
  'imageRestore.pack.recheck': 'Recheck',
  'imageRestore.pack.rechecking': 'Rechecking…',
  'imageRestore.intake.title': 'Photos',
  'imageRestore.intake.sub': 'Drop photos or choose them from your computer.',
  'imageRestore.intake.dropTitle': 'Drop photos here',
  'imageRestore.intake.dropAria': 'Drop or choose photos to restore',
  'imageRestore.intake.actionsAria': 'Photo selection actions',
  'imageRestore.intake.choose': 'Choose files',
  'imageRestore.intake.clear': 'Clear',
  'imageRestore.intake.batchNote':
    'The same blend strength applies to every photo.',
  'imageRestore.notice.filesOne': "1 file wasn't added.",
  'imageRestore.notice.filesMany': "{count} files weren't added.",
  'imageRestore.notice.extensionOne': "{extension} isn't supported.",
  'imageRestore.notice.extensionsMany':
    "{head} and {tail} aren't supported.",
  'imageRestore.output.title': 'Output',
  'imageRestore.output.sub':
    'Choose how strongly restored faces are blended and where the new files go.',
  'imageRestore.field.blend': 'Blend',
  'imageRestore.field.blendAria': 'Face restoration blend strength',
  'imageRestore.field.blendHelp':
    'How much of the restored face is blended over the original, from 0% (original pixels) to 100% (fully restored). 70% keeps some original texture.',
  'imageRestore.cause.title': 'Generative reconstruction',
  'imageRestore.cause.body':
    "Restoration reconstructs facial detail and can change a person's identity or invent detail. Check every result and keep the original photo. Blend 70% is a conservative default.",
  'imageRestore.note.title': 'One download, then offline',
  'imageRestore.note.body':
    'The RestoreFormer++ model (about 148 MB) is downloaded once by the setup or from Settings → Tools & Models and verified with its checksum; the shared ONNX engine and face detection model are reused. Inference runs locally with ONNX Runtime; nothing is uploaded. Outputs are named <name>_restored.<ext>.',
  'imageRestore.note.limit':
    'Only faces are restored in this version: there is no denoising, scratch removal, object erase or colorization yet. Only PNG, JPG and WebP photos (up to 64 MP) are supported.',
  'imageRestore.helper.addImage': 'Add at least one photo.',
  'imageRestore.helper.checking': 'Checking the face restoration pack…',
  'imageRestore.helper.notReady':
    'The face restoration engine or models are not installed. Use Install restoration pack above.',
  'imageRestore.action.restore': 'Restore faces',
  'imageRestore.action.restoreOne': 'Restore 1 photo',
  'imageRestore.action.restoreMany': 'Restore {count} photos',
  'imageRestore.action.restoring': 'Restoring…',
  'imageRestore.action.cancel': 'Cancel',
  'imageRestore.destination.original': 'Next to each photo',
  'imageRestore.progress.aria': 'Face restoration progress',
  'imageRestore.status.waiting': 'Waiting to start',
  'imageRestore.error.start': 'The face restoration could not start.',
  'imageRestore.error.plan': 'The output could not be planned.',
  'imageRestore.error.cancel': 'The job could not be cancelled.',
  'imageRestore.error.openFile': 'The file could not be opened.',
  'imageRestore.error.openFolder': 'The folder could not be opened.',
  'imageRestore.error.status': 'The job status could not be read.',
  'imageRestore.error.inspect': 'File sizes could not be read.',
} as const;
