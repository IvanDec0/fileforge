export const imageEraseEn = {
  'imageErase.page.eyebrow': 'IMAGE',
  'imageErase.page.titleLead': 'Erase',
  'imageErase.page.titleTail': 'Objects',
  'imageErase.page.sub':
    'Erase objects from a photo locally with the pinned LaMa inpainting model. Draw rectangles over what you want removed; everything stays on this machine.',
  'imageErase.page.localBadge': 'Local only',
  'imageErase.pack.engineFallback': 'Object erase engine',
  'imageErase.pack.modelFallback': 'Object erase model',
  'imageErase.pack.checkErrorTitle':
    'The object erase pack could not be checked.',
  'imageErase.pack.checkErrorDetail':
    'Recheck the pack, or run Install / repair in Settings.',
  'imageErase.pack.needsRepairTitle': 'The object erase pack needs repair.',
  'imageErase.pack.missingTitle': 'The object erase pack is not installed.',
  'imageErase.pack.detail':
    'It downloads the LaMa inpainting model once ({size}) and reuses the shared ONNX engine; everything runs on this machine.',
  'imageErase.pack.size': 'about 208 MB',
  'imageErase.pack.install': 'Install erase pack ({size} model)',
  'imageErase.pack.installFailed':
    'The object erase pack install could not start. Try again or use Settings.',
  'imageErase.pack.cancel': 'Cancel install',
  'imageErase.pack.cancelling': 'Cancelling…',
  'imageErase.pack.progressAria': 'Object erase pack install progress',
  'imageErase.pack.badge.checking': 'Checking pack…',
  'imageErase.pack.badge.ready': 'Pack ready',
  'imageErase.pack.badge.missing': 'Pack missing',
  'imageErase.pack.openSettings': 'Open Settings',
  'imageErase.pack.recheck': 'Recheck',
  'imageErase.pack.rechecking': 'Rechecking…',
  'imageErase.intake.title': 'Photo',
  'imageErase.intake.sub': 'Drop one photo or choose it from your computer.',
  'imageErase.intake.dropTitle': 'Drop a photo here',
  'imageErase.intake.dropAria': 'Drop or choose a photo to erase objects from',
  'imageErase.intake.actionsAria': 'Photo selection actions',
  'imageErase.intake.choose': 'Choose image',
  'imageErase.intake.clear': 'Clear',
  'imageErase.notice.onlyOne': 'Only one image can be erased at a time.',
  'imageErase.notice.unsupported':
    'Only PNG, JPG and WebP images are supported.',
  'imageErase.canvas.title': 'Mask regions',
  'imageErase.canvas.sub':
    'Drag on the photo to draw rectangles over the objects to erase. Rectangular regions only; brush and freehand masks are not available yet.',
  'imageErase.canvas.overlayAria': 'Erase mask regions over the photo',
  'imageErase.canvas.sourceAlt': 'Photo to erase objects from',
  'imageErase.canvas.loadingTitle': 'Loading preview…',
  'imageErase.canvas.loadingBody': 'Reading the photo locally.',
  'imageErase.canvas.emptyTitle': 'No photo selected',
  'imageErase.canvas.emptyBody':
    'Add a PNG, JPG or WebP photo to draw erase regions.',
  'imageErase.canvas.unavailableTitle': 'Preview unavailable',
  'imageErase.canvas.error.preview': 'The photo preview could not be loaded.',
  'imageErase.regions.title': 'Regions',
  'imageErase.regions.sub':
    'Up to 20 rectangles. Pixels outside them stay exactly as they were.',
  'imageErase.regions.listAria': 'Erase regions',
  'imageErase.regions.emptyTitle': 'No regions yet',
  'imageErase.regions.emptyBody':
    'Drag on the photo to draw a rectangle around the object.',
  'imageErase.regions.detail': '{x}%, {y}% · {width}% × {height}%',
  'imageErase.regions.remove': 'Remove region {index}',
  'imageErase.regions.undo': 'Undo last',
  'imageErase.regions.undoAria': 'Remove the last erase region',
  'imageErase.regions.clear': 'Clear all',
  'imageErase.regions.clearAria': 'Remove every erase region',
  'imageErase.regions.limit':
    'At most 20 regions are supported. Remove one before drawing another.',
  'imageErase.output.title': 'Output',
  'imageErase.output.sub':
    'Review the regions and where the new file goes.',
  'imageErase.cause.title': 'Generative fill',
  'imageErase.cause.body':
    'Erasing reconstructs the selected area and can alter nearby texture or invent detail. Check the result and keep the original photo.',
  'imageErase.note.title': 'One download, then offline',
  'imageErase.note.body':
    'The LaMa model (about 208 MB) is downloaded once by the setup or from Settings → Tools & Models and verified with its checksum; the shared ONNX engine is reused. Inference runs locally with ONNX Runtime; nothing is uploaded. Outputs are named <name>_erased.<ext>.',
  'imageErase.note.limit':
    'This version erases rectangular regions on a single PNG, JPG or WebP photo (up to 64 MP): brush or freehand masks and video erase are not available yet.',
  'imageErase.note.license':
    'LaMa is Apache-2.0 and was trained on Places2, whose dataset terms are academic; the pinned checksum fixes exactly which export is fetched.',
  'imageErase.helper.addImage': 'Add one photo.',
  'imageErase.helper.drawRegion':
    'Draw at least one rectangle on the photo to erase.',
  'imageErase.helper.checking': 'Checking the object erase pack…',
  'imageErase.helper.notReady':
    'The object erase engine or model is not installed. Use Install erase pack above.',
  'imageErase.action.erase': 'Erase objects',
  'imageErase.action.erasing': 'Erasing…',
  'imageErase.action.cancel': 'Cancel',
  'imageErase.destination.original': 'Next to the photo',
  'imageErase.progress.aria': 'Object erase progress',
  'imageErase.status.waiting': 'Waiting to start',
  'imageErase.error.start': 'The object erase could not start.',
  'imageErase.error.plan': 'The output could not be planned.',
  'imageErase.error.cancel': 'The job could not be cancelled.',
  'imageErase.error.openFile': 'The file could not be opened.',
  'imageErase.error.openFolder': 'The folder could not be opened.',
  'imageErase.error.status': 'The job status could not be read.',
  'imageErase.error.inspect': 'File sizes could not be read.',
} as const;
