import { describe, expect, it } from 'vitest';
import {
  describeToolError,
  localizeToolError,
  looksTechnicalMessage,
} from './tool-error';
import type { ToolErrorKind } from './tool-error';
import type { TranslationKey } from '../i18n';

describe('describeToolError', () => {
  it('maps new audio cleanup, trim and merge codes', () => {
    const filter = describeToolError({
      code: 'AUDIO_RUNTIME_DEP_MISSING',
      detail_code: 'AUDIO_CLEANUP_FILTER_UNAVAILABLE',
      message: 'missing filter',
    });
    expect(filter.kind).toBe('dependencyMissing');
    expect(filter.action).toBe('installDependency');

    const options = describeToolError({
      code: 'AUDIO_VALIDATION_ERROR',
      detail_code: 'AUDIO_TRIM_SILENCE_OPTION_INVALID',
      message: 'thresholdDb must be between -60 and -20',
    });
    expect(options.kind).toBe('invalidOptions');
    expect(options.action).toBe('none');

    const empty = describeToolError({
      code: 'AUDIO_VALIDATION_ERROR',
      detail_code: 'AUDIO_TRIM_SILENCE_NO_SPEECH',
      message: 'no audible section',
    });
    expect(empty.kind).toBe('invalidInput');

    const verify = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'AUDIO_MERGE_VERIFY_FAILED',
      message: 'duration mismatch',
    });
    expect(verify.kind).toBe('unclassified');
    expect(verify.action).toBe('none');
  });

  it('maps face restoration codes', () => {
    const runtime = describeToolError({
      code: 'RUNTIME_DEP_MISSING',
      detail_code: 'IMAGE_RESTORE_MODEL_UNAVAILABLE',
      message: 'model missing',
    });
    expect(runtime.kind).toBe('dependencyMissing');
    expect(runtime.action).toBe('installDependency');

    const detector = describeToolError({
      code: 'RUNTIME_DEP_MISSING',
      detail_code: 'IMAGE_RESTORE_DETECTOR_UNAVAILABLE',
      message: 'detector missing',
    });
    expect(detector.kind).toBe('dependencyMissing');

    const options = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'IMAGE_RESTORE_OPTION_INVALID',
      message: 'bad blend',
    });
    expect(options.kind).toBe('invalidOptions');
    expect(options.action).toBe('none');

    const input = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'IMAGE_RESTORE_INPUT_TOO_LARGE',
      message: 'too large',
    });
    expect(input.kind).toBe('invalidInput');

    const verify = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'IMAGE_RESTORE_VERIFY_FAILED',
      message: 'verify failed',
    });
    expect(verify.kind).toBe('unclassified');
    expect(verify.action).toBe('none');
  });

  it('maps object erase codes', () => {
    const runtime = describeToolError({
      code: 'RUNTIME_DEP_MISSING',
      detail_code: 'IMAGE_ERASE_RUNTIME_UNAVAILABLE',
      message: 'runtime missing',
    });
    expect(runtime.kind).toBe('dependencyMissing');
    expect(runtime.action).toBe('installDependency');

    const model = describeToolError({
      code: 'RUNTIME_DEP_MISSING',
      detail_code: 'IMAGE_ERASE_MODEL_UNAVAILABLE',
      message: 'model missing',
    });
    expect(model.kind).toBe('dependencyMissing');
    expect(model.action).toBe('installDependency');

    const regions = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'IMAGE_ERASE_REGIONS_INVALID',
      message: 'bad regions',
    });
    expect(regions.kind).toBe('invalidOptions');
    expect(regions.action).toBe('none');

    const input = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'IMAGE_ERASE_INPUT_TOO_LARGE',
      message: 'too large',
    });
    expect(input.kind).toBe('invalidInput');

    const verify = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'IMAGE_ERASE_VERIFY_FAILED',
      message: 'verify failed',
    });
    expect(verify.kind).toBe('unclassified');
    expect(verify.action).toBe('none');
  });

  it('maps video enhance codes', () => {
    const options = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'VIDEO_ENHANCE_OPTION_INVALID',
      message: 'bad options',
    });
    expect(options.kind).toBe('invalidOptions');
    expect(options.action).toBe('none');

    const limit = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'VIDEO_ENHANCE_DURATION_LIMIT',
      message: 'too long',
    });
    expect(limit.kind).toBe('invalidInput');

    const filter = describeToolError({
      code: 'RUNTIME_DEP_MISSING',
      detail_code: 'VIDEO_ENHANCE_FILTER_UNAVAILABLE',
      message: 'missing filter',
    });
    expect(filter.kind).toBe('dependencyMissing');

    const verify = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'VIDEO_ENHANCE_VERIFY_FAILED',
      message: 'duration mismatch',
    });
    expect(verify.kind).toBe('unclassified');
  });

  it('maps subtitle tool codes to deterministic copy', () => {
    const options = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'VIDEO_SUBTITLE_OPTION_INVALID',
      message: 'bad subtitles option',
    });
    expect(options.kind).toBe('invalidOptions');
    expect(options.action).toBe('none');

    const format = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'VIDEO_SUBTITLE_FORMAT_INVALID',
      message: 'bad format',
    });
    expect(format.kind).toBe('invalidOptions');

    const negative = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'VIDEO_SUBTITLE_RETIME_NEGATIVE',
      message: 'negative timestamp',
    });
    expect(negative.kind).toBe('invalidOptions');

    const parse = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'VIDEO_SUBTITLE_PARSE_FAILED',
      message: 'malformed subtitle',
    });
    expect(parse.kind).toBe('invalidInput');
    expect(parse.action).toBe('none');

    const input = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'VIDEO_SUBTITLE_INPUT_TOO_LARGE',
      message: 'too large',
    });
    expect(input.kind).toBe('invalidInput');

    const unsupported = describeToolError({
      code: 'UNSUPPORTED_FORMAT',
      detail_code: 'VIDEO_SUBTITLE_INPUT_UNSUPPORTED',
      message: 'unsupported input',
    });
    expect(unsupported.kind).toBe('formatUnsupported');

    const verify = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'VIDEO_SUBTITLE_VERIFY_FAILED',
      message: 'verify failed',
    });
    expect(verify.kind).toBe('unclassified');
    expect(verify.action).toBe('none');
  });

  it('maps video remux codes to deterministic copy', () => {
    const options = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'VIDEO_REMUX_TRACK_INDEX_INVALID',
      message: 'track index 9 does not exist',
    });
    expect(options.kind).toBe('invalidOptions');
    expect(options.action).toBe('none');

    const incompatible = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'VIDEO_REMUX_INCOMPATIBLE_CODEC',
      message: 'video codec vp9 cannot be copied into MP4',
    });
    expect(incompatible.kind).toBe('invalidOptions');

    const input = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'VIDEO_REMUX_PROBE_FAILED',
      message: 'ffprobe could not read the video',
    });
    expect(input.kind).toBe('invalidInput');

    const unsupported = describeToolError({
      code: 'UNSUPPORTED_FORMAT',
      detail_code: 'VIDEO_REMUX_INPUT_UNSUPPORTED',
      message: 'encrypted media is not supported',
    });
    expect(unsupported.kind).toBe('formatUnsupported');

    const dependency = describeToolError({
      code: 'RUNTIME_DEP_MISSING',
      detail_code: 'VIDEO_REMUX_FFMPEG_MISSING',
      message: 'ffmpeg binary was not found in PATH',
    });
    expect(dependency.kind).toBe('dependencyMissing');

    const verify = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'VIDEO_REMUX_VERIFY_FAILED',
      message: 'output duration mismatch',
    });
    expect(verify.kind).toBe('unclassified');
    expect(verify.action).toBe('none');
  });

  it('maps output collision detail codes to changeName', () => {
    const copy = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'IMAGE_OUTPUT_EXISTS',
      message: 'output exists',
    });

    expect(copy.title).toBe('A file with that name already exists.');
    expect(copy.description).toContain("won't overwrite");
    expect(copy.action).toBe('changeName');
    expect(copy.technical).toContain('IMAGE_OUTPUT_EXISTS');
  });

  it('maps output directory codes to chooseFolder', () => {
    const copy = describeToolError({
      code: 'EXEC_IO_TRANSIENT',
      detail_code: 'PDF_SPLIT_OUTPUT_DIR_NOT_WRITABLE',
      message: 'permission denied',
    });

    expect(copy.title).toBe("That folder can't be used.");
    expect(copy.action).toBe('chooseFolder');
  });

  it('maps missing inputs to a non-actionable message', () => {
    const copy = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'INPUT_NOT_FOUND',
      message: 'missing file',
    });

    expect(copy.title).toBe("That file couldn't be found.");
    expect(copy.action).toBe('none');
  });

  it('maps unsupported format codes that do not end with UNSUPPORTED', () => {
    const copy = describeToolError({
      code: 'UNSUPPORTED_FORMAT',
      message: 'unknown image format',
    });

    expect(copy.title).toBe("That format isn't supported.");
    expect(copy.action).toBe('changeFormat');
  });

  it('maps runtime dependency codes', () => {
    const copy = describeToolError({
      code: 'RUNTIME_DEP_MISSING',
      detail_code: 'VIDEO_FFMPEG_MISSING',
      message: 'ffmpeg not found',
    });

    expect(copy.title).toBe('A required tool is missing.');
    expect(copy.action).toBe('installDependency');
  });

  it('maps a PDF without bookmarks to actionable split guidance', () => {
    const copy = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_SPLIT_NO_BOOKMARKS',
      message: 'PDF has no bookmarks to split by',
    });

    expect(copy.title).toBe('This PDF has no bookmarks.');
    expect(copy.description).toContain('Choose Every page');
    expect(copy.action).toBe('none');
  });

  it('maps encrypted repair codes to the protected-input guidance', () => {
    const copy = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_REPAIR_ENCRYPTED',
      message: 'encrypted and cannot be repaired',
    });

    expect(copy.title).toBe('This PDF is password-protected.');
    expect(copy.action).toBe('none');
  });

  it('maps signing password, certificate, already-signed and trust-bundle codes', () => {
    const password = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_SIGN_INVALID_PASSWORD',
      message: 'wrong password',
    });
    expect(password.kind).toBe('invalidPassword');
    expect(password.action).toBe('none');
    expect(password.title).toContain('password');

    const certificate = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_SIGN_CERT_LOAD_FAILED',
      message: 'bad p12',
    });
    expect(certificate.kind).toBe('invalidCertificate');
    expect(certificate.action).toBe('none');

    const alreadySigned = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_SIGN_ALREADY_SIGNED',
      message: 'already signed',
    });
    expect(alreadySigned.kind).toBe('alreadySigned');
    expect(alreadySigned.action).toBe('none');

    const trust = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_VERIFY_TRUST_BUNDLE_INVALID',
      message: 'bad bundle',
    });
    expect(trust.kind).toBe('trustBundleInvalid');
    expect(trust.action).toBe('none');

    const encrypted = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_SIGN_ENCRYPTED',
      message: 'encrypted',
    });
    expect(encrypted.kind).toBe('protectedInput');
  });

  it('maps metadata scrub codes to encrypted, unsupported and unclassified copy', () => {
    const encrypted = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'METADATA_ENCRYPTED',
      message: 'encrypted PDF',
    });
    expect(encrypted.kind).toBe('protectedInput');
    expect(encrypted.action).toBe('none');

    const unsupported = describeToolError({
      code: 'UNSUPPORTED_FORMAT',
      detail_code: 'METADATA_SCRUB_UNSUPPORTED',
      message: 'format not supported',
    });
    expect(unsupported.kind).toBe('formatUnsupported');
    expect(unsupported.action).toBe('changeFormat');

    const format = describeToolError({
      code: 'UNSUPPORTED_FORMAT',
      detail_code: 'METADATA_UNSUPPORTED_FORMAT',
      message: 'unsupported extension',
    });
    expect(format.kind).toBe('formatUnsupported');

    const verify = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'METADATA_VERIFY_FAILED',
      message: 'residual metadata',
    });
    expect(verify.kind).toBe('unclassified');
    expect(verify.action).toBe('none');
  });

  it('maps PDF redact codes to actionable non-retry copy', () => {
    const invalidOptions = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_REDACT_INVALID_OPTIONS',
      message: 'invalid options',
    });
    expect(invalidOptions.kind).toBe('redactionInvalidTarget');
    expect(invalidOptions.action).toBe('none');

    const invalidTarget = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_REDACT_INVALID_TARGET',
      message: 'invalid target',
    });
    expect(invalidTarget.kind).toBe('redactionInvalidTarget');

    const limit = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_REDACT_LIMIT',
      message: 'limit exceeded',
    });
    expect(limit.kind).toBe('redactionInvalidTarget');

    const noMatches = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_REDACT_NO_MATCHES',
      message: 'no matches',
    });
    expect(noMatches.kind).toBe('redactionNoMatches');
    expect(noMatches.action).toBe('none');

    const unsupported = describeToolError({
      code: 'UNSUPPORTED_FORMAT',
      detail_code: 'PDF_REDACT_UNSUPPORTED',
      message: 'unsupported structure',
    });
    expect(unsupported.kind).toBe('redactionUnsupported');
    expect(unsupported.action).toBe('none');

    const optionalContent = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_REDACT_OPTIONAL_CONTENT',
      message: 'hidden layers',
    });
    expect(optionalContent.kind).toBe('redactionOptionalContent');
    expect(optionalContent.action).toBe('none');

    const encrypted = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_REDACT_ENCRYPTED',
      message: 'encrypted PDF',
    });
    expect(encrypted.kind).toBe('protectedInput');
    expect(encrypted.action).toBe('none');

    const verify = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'PDF_REDACT_VERIFY_FAILED',
      message: 'verification failed',
    });
    expect(verify.kind).toBe('unclassified');
    expect(verify.action).toBe('none');

    const failed = describeToolError({
      code: 'EXEC_IO_TRANSIENT',
      detail_code: 'PDF_REDACT_FAILED',
      message: 'write failed',
    });
    expect(failed.kind).toBe('generic');
    expect(failed.action).toBe('retry');
  });

  it('maps image compare and page labels codes to deterministic copy', () => {
    const options = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'IMAGE_COMPARE_THRESHOLD_INVALID',
      message: 'threshold must be between 0 and 255',
    });
    expect(options.kind).toBe('invalidOptions');
    expect(options.action).toBe('none');

    const ranges = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_PAGE_LABELS_INVALID_RANGES',
      message: 'ranges must be sorted',
    });
    expect(ranges.kind).toBe('invalidOptions');
    expect(ranges.action).toBe('none');

    const input = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'IMAGE_COMPARE_INPUT_INVALID',
      message: 'input image could not be decoded',
    });
    expect(input.kind).toBe('invalidInput');
    expect(input.action).toBe('none');

    const encrypted = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'PDF_PAGE_LABELS_ENCRYPTED',
      message: 'password-protected PDF',
    });
    expect(encrypted.kind).toBe('protectedInput');
    expect(encrypted.action).toBe('none');

    const verify = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'PDF_PAGE_LABELS_VERIFY_FAILED',
      message: 'labels did not match',
    });
    expect(verify.kind).toBe('unclassified');
    expect(verify.action).toBe('none');
  });

  it('maps shred and age codes to deterministic recovery copy', () => {
    const wrongPassphrase = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'FILES_DECRYPT_WRONG_PASSWORD',
      message: 'wrong passphrase',
    });
    expect(wrongPassphrase.kind).toBe('wrongPassphrase');
    expect(wrongPassphrase.action).toBe('none');

    const wrongIdentity = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'FILES_DECRYPT_WRONG_IDENTITY',
      message: 'wrong identity',
    });
    expect(wrongIdentity.kind).toBe('wrongIdentity');

    const invalidIdentity = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'FILES_DECRYPT_IDENTITY_NOT_FOUND',
      message: 'missing identity',
    });
    expect(invalidIdentity.kind).toBe('invalidIdentity');

    const tampered = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'FILES_DECRYPT_TAMPERED',
      message: 'corrupt payload',
    });
    expect(tampered.kind).toBe('tamperedInput');
    expect(tampered.action).toBe('none');

    const confirm = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'FILES_SHRED_CONFIRM_REQUIRED',
      message: 'confirm first',
    });
    expect(confirm.kind).toBe('shredConfirmRequired');

    const refused = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'FILES_SHRED_SYMLINK_REFUSED',
      message: 'symlink refused',
    });
    expect(refused.kind).toBe('shredRefused');

    const options = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'FILES_ENCRYPT_RECIPIENT_INVALID',
      message: 'bad recipient',
    });
    expect(options.kind).toBe('invalidOptions');

    const verify = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'FILES_ENCRYPT_VERIFY_FAILED',
      message: 'verify failed',
    });
    expect(verify.kind).toBe('unclassified');
  });

  it('maps split and join codes to deterministic recovery copy', () => {
    const splitOptions = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'FILES_SPLIT_TOO_MANY_PARTS',
      message: 'too many parts',
    });
    expect(splitOptions.kind).toBe('invalidOptions');
    expect(splitOptions.action).toBe('none');

    const splitInput = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'FILES_SPLIT_INPUT_SYMLINK',
      message: 'symlink refused',
    });
    expect(splitInput.kind).toBe('invalidInput');

    const splitVerify = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'FILES_SPLIT_VERIFY_FAILED',
      message: 'verify failed',
    });
    expect(splitVerify.kind).toBe('unclassified');

    const joinHash = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'FILES_JOIN_HASH_MISMATCH',
      message: 'hash mismatch',
    });
    expect(joinHash.kind).toBe('checksumMismatch');
    expect(joinHash.action).toBe('none');

    const joinManifest = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'FILES_JOIN_MANIFEST_INVALID',
      message: 'bad manifest',
    });
    expect(joinManifest.kind).toBe('invalidInput');

    const joinMissing = describeToolError({
      code: 'VALIDATION_INVALID_INPUT',
      detail_code: 'FILES_JOIN_PART_MISSING',
      message: 'missing part',
    });
    expect(joinMissing.kind).toBe('invalidInput');
  });

  it('maps cancellation codes', () => {
    const copy = describeToolError({
      code: 'CANCELLED_BY_USER',
      message: 'job cancelled',
    });

    expect(copy.title).toBe('Cancelled.');
    expect(copy.description).toBe('No files were changed.');
    expect(copy.action).toBe('none');
  });

  it('maps an unclassified canonical code without promising a retry', () => {
    const copy = describeToolError({
      code: 'ERROR_UNCLASSIFIED',
      detail_code: 'FUTURE_UNKNOWN_FAILURE',
      message: 'something the backend could not classify',
    });

    expect(copy.kind).toBe('unclassified');
    expect(copy.title).toBe('This error was not classified.');
    expect(copy.description).toContain('will not retry');
    expect(copy.action).toBe('none');
    expect(copy.technical).toContain('FUTURE_UNKNOWN_FAILURE');
  });

  it('falls back to message patterns when no code matches', () => {
    const copy = describeToolError({
      code: 'EXEC_IO_TRANSIENT',
      detail_code: 'SOMETHING_NEW',
      message: 'The output file already exists',
    });

    expect(copy.action).toBe('changeName');
  });

  it('hides technical messages behind the generic retry copy', () => {
    const copy = describeToolError({
      code: 'EXEC_IO_TRANSIENT',
      detail_code: 'EXEC_FAILED',
      message:
        'exec /usr/bin/ffmpeg: exit status 1: /tmp/out.webp: invalid argument',
    });

    expect(copy.title).toBe('Something went wrong.');
    expect(copy.description).toBe(
      'Try again. If it keeps happening, open Details.',
    );
    expect(copy.action).toBe('retry');
    expect(copy.technical).toContain('exit status');
  });

  it('uses a plain message directly and honours the fallback copy', () => {
    const plain = describeToolError({
      code: 'EXEC_IO_TRANSIENT',
      detail_code: 'SOMETHING_NEW',
      message: 'The encoder stopped early.',
    });
    expect(plain.description).toBe('The encoder stopped early.');

    const empty = describeToolError(null, 'Drop a file first.');
    expect(empty.title).toBe('Something went wrong.');
    expect(empty.description).toBe('Drop a file first.');
    expect(empty.action).toBe('retry');
  });
});

describe('localizeToolError', () => {
  const translations: Partial<Record<TranslationKey, string>> = {
    'toolError.outputExists.title': 'Ya existe un archivo con ese nombre.',
    'toolError.outputExists.description':
      'FileForge no lo sobrescribirá. Elige otro nombre o carpeta.',
    'toolError.generic.title': 'Algo salió mal.',
  };

  const translate = (key: TranslationKey): string => translations[key] ?? key;

  it('adds a kind to every seeded error', () => {
    const cases: [string, ToolErrorKind][] = [
      ['IMAGE_OUTPUT_EXISTS', 'outputExists'],
      ['OUTPUT_DIR_NOT_WRITABLE', 'outputDirUnusable'],
      ['INPUT_NOT_FOUND', 'inputNotFound'],
      ['UNSUPPORTED_FORMAT', 'formatUnsupported'],
      ['RUNTIME_DEP_MISSING', 'dependencyMissing'],
      ['CANCELLED_BY_USER', 'cancelled'],
      ['PDF_SPLIT_NO_BOOKMARKS', 'noBookmarks'],
      ['CHECKSUM_MISMATCH', 'checksumMismatch'],
      ['CHECKSUM_SIDECAR_MISSING', 'sidecarMissing'],
      ['CHECKSUM_SIDECAR_INVALID', 'sidecarInvalid'],
      ['CHECKSUM_SIDECAR_ENTRY_MISSING', 'sidecarInvalid'],
      ['ERROR_UNCLASSIFIED', 'unclassified'],
    ];

    for (const [detailCode, kind] of cases) {
      expect(
        describeToolError({
          code: 'EXEC_IO_TRANSIENT',
          detail_code: detailCode,
          message: '',
        }).kind,
      ).toBe(kind);
    }

    expect(describeToolError(null).kind).toBe('generic');
  });

  it('translates the title and description of a known kind', () => {
    const copy = localizeToolError(
      translate,
      describeToolError({
        code: 'VALIDATION_INVALID_INPUT',
        detail_code: 'IMAGE_OUTPUT_EXISTS',
        message: 'output exists',
      }),
    );

    expect(copy.title).toBe('Ya existe un archivo con ese nombre.');
    expect(copy.description).toBe(
      'FileForge no lo sobrescribirá. Elige otro nombre o carpeta.',
    );
    expect(copy.action).toBe('changeName');
    expect(copy.technical).toContain('IMAGE_OUTPUT_EXISTS');
  });

  it('keeps the generic description and technical trail', () => {
    const copy = describeToolError(null, 'Drop a file first.');
    const localized = localizeToolError(translate, copy);

    expect(localized.title).toBe('Algo salió mal.');
    expect(localized.description).toBe('Drop a file first.');
    expect(localized.action).toBe('retry');
  });
});

describe('looksTechnicalMessage', () => {
  it('detects paths and process output', () => {
    expect(looksTechnicalMessage('/home/ivan/photo.png is locked')).toBe(true);
    expect(looksTechnicalMessage('ffmpeg exited')).toBe(true);
    expect(looksTechnicalMessage('C:\\Users\\ivan\\out.pdf is locked')).toBe(
      true,
    );
  });

  it('keeps short human copy non-technical', () => {
    expect(looksTechnicalMessage('That file is not a PDF.')).toBe(false);
  });
});
