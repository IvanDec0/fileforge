/**
 * Image compare page: two-image pixel comparison with metrics and diff image.
 */
export const imageCompareEn = {
  'imageCompare.page.eyebrow': 'Image · Compare',
  'imageCompare.page.titleLead': 'Compare',
  'imageCompare.page.titleTail': 'images',
  'imageCompare.page.sub':
    'Compare a base image and a revised image pixel by pixel with MAE, RMSE, PSNR and SSIM metrics, a size-mismatch report and a red-on-white diff image. Everything runs on this machine.',
  'imageCompare.page.localBadge': 'Local only',

  'imageCompare.intake.title': 'Images',
  'imageCompare.intake.sub':
    'Add exactly two images: the base image first and the revised image second.',
  'imageCompare.intake.dropTitle': 'Drop images here',
  'imageCompare.intake.dropHint': 'Two image files: base, then revised',
  'imageCompare.intake.dropAria': 'Drop or choose two images to compare',
  'imageCompare.intake.actionsAria': 'Image selection actions',
  'imageCompare.intake.choose': 'Choose images',
  'imageCompare.intake.clear': 'Clear',
  'imageCompare.intake.orderHint':
    'The first image is the base (original); the second is the revised copy. Drag or use the arrows to swap them.',
  'imageCompare.role.base': 'Base',
  'imageCompare.role.revised': 'Revised',
  'imageCompare.notice.rejectedOne':
    "{name} wasn't added because it isn't a supported image.",
  'imageCompare.notice.rejectedMany':
    "{names} weren't added because they aren't supported images.",
  'imageCompare.notice.duplicateOne': '{name} is already in the queue.',
  'imageCompare.notice.duplicateMany': '{count} images are already in the queue.',

  'imageCompare.output.title': 'Comparison',
  'imageCompare.output.sub':
    'Set the pixel threshold and check where the report folder will go.',
  'imageCompare.output.useOriginalFolder': "Use base image's folder",
  'imageCompare.destination.default': 'Next to the base image',
  'imageCompare.field.threshold': 'Pixel threshold',
  'imageCompare.field.thresholdHelp':
    'Per-channel difference ignored by the diff (0–255). Default: 24.',
  'imageCompare.error.threshold':
    'Pixel threshold must be a whole number between 0 and 255.',
  'imageCompare.note.policy':
    'The base and revised images must have the same dimensions to be compared pixel by pixel. A dimension mismatch is reported as sizeMismatch with no metrics or diff image. A diff PNG is written only when pixels exceed the threshold.',
  'imageCompare.badge': 'Threshold {threshold}',
  'imageCompare.action.compare': 'Compare images',
  'imageCompare.action.busy': 'Comparing…',
  'imageCompare.action.cancel': 'Cancel',
  'imageCompare.helper.addTwo': 'Add the base image and the revised image.',
  'imageCompare.helper.addOneMore': 'Add the revised image to compare.',
  'imageCompare.helper.tooMany':
    'Remove extra images: comparison takes exactly two.',
  'imageCompare.progress.aria': 'Image comparison progress',
  'imageCompare.status.waiting': 'Waiting to start',
  'imageCompare.error.start': 'The comparison could not start.',
  'imageCompare.error.plan': 'The comparison could not be planned.',
  'imageCompare.error.cancel': 'The job could not be cancelled.',
  'imageCompare.error.openFile': 'The file could not be opened.',
  'imageCompare.error.openFolder': 'The folder could not be opened.',
  'imageCompare.error.status': 'The job status could not be read.',
  'imageCompare.error.inspect': 'File sizes could not be read.',

  'imageCompare.results.title': 'Comparison report',
  'imageCompare.results.sub':
    'Metrics, dimensions and diff path from the generated report.json.',
  'imageCompare.results.meta':
    'Threshold {threshold} · base {baseWidth}×{baseHeight} · revised {revisedWidth}×{revisedHeight}',
  'imageCompare.results.baseFallback': 'Base image',
  'imageCompare.results.revisedFallback': 'Revised image',
  'imageCompare.results.verdict.identical': 'Identical',
  'imageCompare.results.verdict.different': 'Differences found',
  'imageCompare.results.verdict.mismatch': 'Size mismatch',
  'imageCompare.results.reportPath': 'Report: {path}',
  'imageCompare.results.originalSizes':
    'Base {baseWidth}×{baseHeight} px · revised {revisedWidth}×{revisedHeight} px',
  'imageCompare.results.warnings': 'Warnings',
  'imageCompare.results.identicalNote':
    'No pixels exceed the threshold; no diff image was written.',

  'imageCompare.metrics.mae': 'MAE',
  'imageCompare.metrics.rmse': 'RMSE',
  'imageCompare.metrics.psnr': 'PSNR',
  'imageCompare.metrics.ssim': 'SSIM',
  'imageCompare.metrics.diffPixels': 'Diff pixels',
  'imageCompare.metrics.diffRatio': 'Diff ratio',
  'imageCompare.metrics.bounds': 'Diff bounds',
  'imageCompare.metrics.boundsValue': 'x {x}, y {y}, {width}×{height} px',
  'imageCompare.metrics.infinite': '∞ (identical)',
  'imageCompare.metrics.diffImage': 'Diff image: {path}',
} as const;
