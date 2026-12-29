import { JobError } from './wails';
import type { TranslationKey } from '../i18n';

export type ToolErrorAction =
  | 'retry'
  | 'chooseFolder'
  | 'changeName'
  | 'changeFormat'
  | 'installDependency'
  | 'none';

export type ToolErrorKind =
  | 'outputExists'
  | 'outputDirUnusable'
  | 'inputNotFound'
  | 'formatUnsupported'
  | 'dependencyMissing'
  | 'cancelled'
  | 'noBookmarks'
  | 'protectedInput'
  | 'checksumMismatch'
  | 'offline'
  | 'sidecarMissing'
  | 'sidecarInvalid'
  | 'invalidPassword'
  | 'invalidCertificate'
  | 'alreadySigned'
  | 'trustBundleInvalid'
  | 'redactionInvalidTarget'
  | 'redactionNoMatches'
  | 'redactionUnsupported'
  | 'redactionOptionalContent'
  | 'wrongPassphrase'
  | 'wrongIdentity'
  | 'invalidIdentity'
  | 'tamperedInput'
  | 'shredConfirmRequired'
  | 'shredRefused'
  | 'invalidOptions'
  | 'invalidInput'
  | 'unclassified'
  | 'generic';

export interface ToolErrorCopy {
  kind: ToolErrorKind;
  title: string;
  description: string;
  action: ToolErrorAction;
  technical?: string;
}

type ToolErrorSeed = Omit<ToolErrorCopy, 'technical'>;

const OUTPUT_EXISTS: ToolErrorSeed = {
  kind: 'outputExists',
  title: 'A file with that name already exists.',
  description:
    "FileForge won't overwrite it. Choose another name or folder.",
  action: 'changeName',
};

const OUTPUT_DIR_UNUSABLE: ToolErrorSeed = {
  kind: 'outputDirUnusable',
  title: "That folder can't be used.",
  description: 'Choose a folder you can write to.',
  action: 'chooseFolder',
};

const INPUT_NOT_FOUND: ToolErrorSeed = {
  kind: 'inputNotFound',
  title: "That file couldn't be found.",
  description: 'It may have been moved or deleted. Add it again.',
  action: 'none',
};

const FORMAT_UNSUPPORTED: ToolErrorSeed = {
  kind: 'formatUnsupported',
  title: "That format isn't supported.",
  description: 'Choose a supported format or a different file.',
  action: 'changeFormat',
};

const DEPENDENCY_MISSING: ToolErrorSeed = {
  kind: 'dependencyMissing',
  title: 'A required tool is missing.',
  description: 'Install the missing dependency and try again.',
  action: 'installDependency',
};

const CANCELLED: ToolErrorSeed = {
  kind: 'cancelled',
  title: 'Cancelled.',
  description: 'No files were changed.',
  action: 'none',
};

const NO_BOOKMARKS: ToolErrorSeed = {
  kind: 'noBookmarks',
  title: 'This PDF has no bookmarks.',
  description:
    'Choose Every page, Page ranges, Selected pages or Pages per file instead.',
  action: 'none',
};

const PROTECTED_INPUT: ToolErrorSeed = {
  kind: 'protectedInput',
  title: 'This PDF is password-protected.',
  description:
    'Open it once with the password, save an unlocked copy, and add that file instead.',
  action: 'none',
};

/**
 * A digest that does not match is deterministic: the bytes on disk are not the
 * bytes the checksum file describes. Retrying the same input cannot fix it, so
 * the copy offers no retry action.
 */
const OFFLINE: ToolErrorSeed = {
  kind: 'offline',
  title: 'Offline mode blocked this action.',
  description: 'Turn off Offline mode in Settings → Privacy to allow the request.',
  action: 'none',
};

const CHECKSUM_MISMATCH: ToolErrorSeed = {
  kind: 'checksumMismatch',
  title: 'Checksum mismatch.',
  description:
    'This file does not match the expected digest. It may have changed or be damaged.',
  action: 'none',
};

const SIDECAR_MISSING: ToolErrorSeed = {
  kind: 'sidecarMissing',
  title: 'No checksum file was found.',
  description:
    'Generate a sidecar first, or choose the checksum file that lists these files.',
  action: 'none',
};

const SIDECAR_INVALID: ToolErrorSeed = {
  kind: 'sidecarInvalid',
  title: "That checksum file can't be used.",
  description:
    'It has no usable digest line for this file. Choose another checksum file.',
  action: 'none',
};

const INVALID_PASSWORD: ToolErrorSeed = {
  kind: 'invalidPassword',
  title: 'The certificate password is incorrect.',
  description: 'Enter the password for the PKCS#12 certificate and try again.',
  action: 'none',
};

const INVALID_CERTIFICATE: ToolErrorSeed = {
  kind: 'invalidCertificate',
  title: 'The certificate or key could not be used.',
  description:
    'Choose a valid PKCS#12 file, or a PEM certificate with its matching private key.',
  action: 'none',
};

const ALREADY_SIGNED: ToolErrorSeed = {
  kind: 'alreadySigned',
  title: 'This PDF already has a signature.',
  description:
    'PAdES B-B signing does not support countersigning. Use a PDF without existing signatures.',
  action: 'none',
};

const TRUST_BUNDLE_INVALID: ToolErrorSeed = {
  kind: 'trustBundleInvalid',
  title: "That trust bundle can't be used.",
  description: 'Choose a PEM file with root and intermediate certificates.',
  action: 'none',
};

const REDACTION_INVALID_TARGET: ToolErrorSeed = {
  kind: 'redactionInvalidTarget',
  title: 'Check the redaction targets.',
  description:
    'Fix the terms, regular expressions, page filter or regions and try again.',
  action: 'none',
};

const REDACTION_NO_MATCHES: ToolErrorSeed = {
  kind: 'redactionNoMatches',
  title: 'No matching content was found.',
  description:
    'Adjust the terms, regexes, pages filter or regions and try again.',
  action: 'none',
};

const REDACTION_UNSUPPORTED: ToolErrorSeed = {
  kind: 'redactionUnsupported',
  title: 'This PDF has content that cannot be redacted safely.',
  description:
    'Type3 or vertical text, unsupported images and intersecting inline images fail closed. Enable the matching advanced removal option or flatten or convert the PDF first.',
  action: 'none',
};

const REDACTION_OPTIONAL_CONTENT: ToolErrorSeed = {
  kind: 'redactionOptionalContent',
  title: 'This PDF has hidden or undetermined layers.',
  description:
    'Turn on Strip hidden layers for hidden layers, or remove the layers and undetermined visibility before redacting.',
  action: 'none',
};

const WRONG_PASSPHRASE: ToolErrorSeed = {
  kind: 'wrongPassphrase',
  title: 'The passphrase is incorrect.',
  description:
    'This file was not encrypted with that passphrase. Enter the right passphrase and try again.',
  action: 'none',
};

const WRONG_IDENTITY: ToolErrorSeed = {
  kind: 'wrongIdentity',
  title: 'The identity file does not match.',
  description:
    'Choose the age identity file that matches the recipient of this file.',
  action: 'none',
};

const INVALID_IDENTITY: ToolErrorSeed = {
  kind: 'invalidIdentity',
  title: "That identity file can't be used.",
  description: 'Choose a file containing an age secret key (AGE-SECRET-KEY-...).',
  action: 'none',
};

const TAMPERED_INPUT: ToolErrorSeed = {
  kind: 'tamperedInput',
  title: 'The encrypted file is damaged or was modified.',
  description: 'age authentication failed. Restore an intact copy and try again.',
  action: 'none',
};

const SHRED_CONFIRM_REQUIRED: ToolErrorSeed = {
  kind: 'shredConfirmRequired',
  title: 'Confirm before shredding.',
  description:
    'Review the preview and confirm the irreversible overwrite before running.',
  action: 'none',
};

const SHRED_REFUSED: ToolErrorSeed = {
  kind: 'shredRefused',
  title: 'This file cannot be shredded safely.',
  description:
    'Shred only accepts regular files; symbolic links and folders are refused untouched.',
  action: 'none',
};

const INVALID_OPTIONS: ToolErrorSeed = {
  kind: 'invalidOptions',
  title: 'Check the inputs and options.',
  description: 'Fix the highlighted values and try again.',
  action: 'none',
};

const INVALID_INPUT: ToolErrorSeed = {
  kind: 'invalidInput',
  title: "That file can't be used.",
  description: 'Check that the file is valid and matches what the tool expects.',
  action: 'none',
};

/**
 * The backend returns ERROR_UNCLASSIFIED when no canonical family applies. It is
 * explicitly deterministic: never promise a retry, because the job engine will
 * not try again automatically.
 */
const UNCLASSIFIED: ToolErrorSeed = {
  kind: 'unclassified',
  title: 'This error was not classified.',
  description:
    'Open Details for the technical cause. FileForge will not retry it automatically.',
  action: 'none',
};

const GENERIC_DESCRIPTION =
  'Try again. If it keeps happening, open Details.';

const OUTPUT_EXISTS_CODES = [
  '*OUTPUT_EXISTS',
  '*OUTPUT_ALREADY_EXISTS',
  '*OUTPUT_COLLIDES_INPUT',
  'IMAGE_OUTPUT_SAME_AS_INPUT',
  '*OUTPUT_SAME_AS_INPUT',
];

const OUTPUT_DIR_CODES = [
  '*OUTPUT_DIR_NOT_FOUND',
  '*OUTPUT_DIR_NOT_DIRECTORY',
  '*OUTPUT_DIR_NOT_WRITABLE',
  '*OUTPUT_DIR_INVALID',
];

const INPUT_NOT_FOUND_CODES = ['*INPUT_NOT_FOUND', '*NOT_FOUND'];

const FORMAT_CODES = [
  '*UNSUPPORTED',
  '*UNSUPPORTED_FORMAT',
  '*FORMAT_INVALID',
  '*FORMAT_MISMATCH',
];

const DEPENDENCY_CODES = [
  'RUNTIME_DEP_MISSING',
  'PDF_COMPARE_PDFTOTEXT_MISSING',
  'PDF_COMPARE_PDFTOPPM_MISSING',
  'VIDEO_REMUX_FFMPEG_MISSING',
  'VIDEO_REMUX_PROBE_MISSING',
  'IMAGE_RESTORE_MODEL_UNAVAILABLE',
  'IMAGE_RESTORE_DETECTOR_UNAVAILABLE',
  'IMAGE_ERASE_MODEL_UNAVAILABLE',
  'IMAGE_ERASE_RUNTIME_UNAVAILABLE',
  '*RUNTIME*',
  '*DEPENDENCY*',
  '*ENCODER_UNAVAILABLE',
  '*FILTER_UNAVAILABLE',
];

const CANCELLED_CODES = [
  'CANCELLED_BY_USER',
  '*CANCELLED*',
  '*CANCELED*',
];

const UNCLASSIFIED_CODES = ['ERROR_UNCLASSIFIED'];

/**
 * Checksum failures are resolved by detail code before the generic patterns:
 * `*MISSING` and `*INVALID` are handled by other seeds, but these three carry
 * specific recovery copy.
 */
const CHECKSUM_MISMATCH_CODES = ['CHECKSUM_MISMATCH', 'FILES_JOIN_HASH_MISMATCH'];
const SIDECAR_MISSING_CODES = ['CHECKSUM_SIDECAR_MISSING'];
const SIDECAR_INVALID_CODES = [
  'CHECKSUM_SIDECAR_INVALID',
  'CHECKSUM_SIDECAR_ENTRY_MISSING',
  'CHECKSUM_SIDECAR_PATH_INVALID',
];
const INVALID_PASSWORD_CODES = ['PDF_SIGN_INVALID_PASSWORD'];
const INVALID_CERTIFICATE_CODES = [
  'PDF_SIGN_INVALID_CERTIFICATE',
  'PDF_SIGN_CERT_LOAD_FAILED',
  'PDF_SIGN_KEY_LOAD_FAILED',
  'PDF_SIGN_CERTIFICATE_MISSING',
  'PDF_SIGN_PRIVATE_KEY_MISSING',
  'PDF_SIGN_SIGNATURE_TOO_LARGE',
  'PDF_SIGN_UNSUPPORTED_DIGEST',
];
const ALREADY_SIGNED_CODES = ['PDF_SIGN_ALREADY_SIGNED'];
const TRUST_BUNDLE_INVALID_CODES = [
  'PDF_VERIFY_TRUST_BUNDLE_INVALID',
  'PDF_VERIFY_TRUST_BUNDLE_LOAD_FAILED',
];
const METADATA_ENCRYPTED_CODES = ['METADATA_ENCRYPTED'];
const METADATA_UNSUPPORTED_CODES = [
  'METADATA_UNSUPPORTED_FORMAT',
  'METADATA_SCRUB_UNSUPPORTED',
];
const METADATA_VERIFY_FAILED_CODES = ['METADATA_VERIFY_FAILED'];
const REDACTION_TARGET_CODES = [
  'PDF_REDACT_INVALID_OPTIONS',
  'PDF_REDACT_INVALID_TARGET',
  'PDF_REDACT_LIMIT',
];
const REDACTION_NO_MATCHES_CODES = ['PDF_REDACT_NO_MATCHES'];
const REDACTION_UNSUPPORTED_CODES = ['PDF_REDACT_UNSUPPORTED'];
const REDACTION_OPTIONAL_CONTENT_CODES = ['PDF_REDACT_OPTIONAL_CONTENT'];
const REDACTION_VERIFY_FAILED_CODES = ['PDF_REDACT_VERIFY_FAILED'];
const WRONG_PASSPHRASE_CODES = ['FILES_DECRYPT_WRONG_PASSWORD'];
const WRONG_IDENTITY_CODES = ['FILES_DECRYPT_WRONG_IDENTITY'];
const INVALID_IDENTITY_CODES = [
  'FILES_DECRYPT_IDENTITY_INVALID',
  'FILES_DECRYPT_IDENTITY_NOT_FOUND',
  'FILES_DECRYPT_IDENTITY_REQUIRED',
];
const TAMPERED_INPUT_CODES = ['FILES_DECRYPT_TAMPERED'];
const SHRED_CONFIRM_REQUIRED_CODES = ['FILES_SHRED_CONFIRM_REQUIRED'];
const SHRED_REFUSED_CODES = [
  'FILES_SHRED_SYMLINK_REFUSED',
  'FILES_SHRED_DIRECTORY_REFUSED',
  'FILES_SHRED_NOT_REGULAR',
];
const INVALID_OPTIONS_CODES = [
  'VIDEO_ENHANCE_OPTION_INVALID',
  'VIDEO_ENHANCE_PRESET_INVALID',
  'VIDEO_REMUX_CONTAINER_INVALID',
  'VIDEO_REMUX_INCOMPATIBLE_CODEC',
  'VIDEO_REMUX_INCOMPATIBLE_STREAM',
  'VIDEO_REMUX_NO_VIDEO_SELECTED',
  'VIDEO_REMUX_OPTIONS_INVALID',
  'VIDEO_REMUX_OUTPUT_FORMAT_MISMATCH',
  'VIDEO_REMUX_SUBTITLE_INVALID',
  'VIDEO_REMUX_SUBTITLE_LIMIT',
  'VIDEO_REMUX_TRACKS_INVALID',
  'VIDEO_REMUX_TRACK_DUPLICATE',
  'VIDEO_REMUX_TRACK_INDEX_INVALID',
  'VIDEO_REMUX_TRACK_LIMIT',
  'VIDEO_REMUX_TRACK_OVERRIDE_INVALID',
  'VIDEO_REMUX_TRACK_TYPE_UNSUPPORTED',
  'VIDEO_SUBTITLE_MODE_INVALID',
  'VIDEO_SUBTITLE_OPTION_INVALID',
  'VIDEO_SUBTITLE_FORMAT_INVALID',
  'VIDEO_SUBTITLE_RETIME_NEGATIVE',
  'AUDIO_CLEANUP_OPTION_INVALID',
  'AUDIO_CLEANUP_STRENGTH_INVALID',
  'AUDIO_TRIM_SILENCE_OPTION_INVALID',
  'AUDIO_MERGE_OPTION_INVALID',
  'AUDIO_MERGE_INPUT_REQUIRED',
  'AUDIO_MERGE_INPUT_LIMIT',
  'IMAGE_COMPARE_INPUT_COUNT',
  'IMAGE_COMPARE_THRESHOLD_INVALID',
  'IMAGE_COMPARE_OPTION_INVALID',
  'IMAGE_RESTORE_MODE_INVALID',
  'IMAGE_RESTORE_OPTION_INVALID',
  'IMAGE_RESTORE_SINGLE_INPUT_INVALID',
  'IMAGE_ERASE_MODE_INVALID',
  'IMAGE_ERASE_OPTION_INVALID',
  'IMAGE_ERASE_REGIONS_INVALID',
  'IMAGE_ERASE_SINGLE_INPUT_INVALID',
  'PDF_PAGE_LABELS_INVALID_OPTIONS',
  'PDF_PAGE_LABELS_INVALID_RANGES',
  'PDF_PAGE_LABELS_PAGE_OUT_OF_BOUNDS',
  'FILES_SHRED_OPTION_INVALID',
  'FILES_SHRED_PASSES_INVALID',
  'FILES_ENCRYPT_MODE_INVALID',
  'FILES_ENCRYPT_OPTION_INVALID',
  'FILES_ENCRYPT_PASSWORD_REQUIRED',
  'FILES_ENCRYPT_RECIPIENT_REQUIRED',
  'FILES_ENCRYPT_RECIPIENT_INVALID',
  'FILES_DECRYPT_MODE_INVALID',
  'FILES_DECRYPT_OPTION_INVALID',
  'FILES_DECRYPT_PASSWORD_REQUIRED',
  'FILES_SPLIT_OPTION_INVALID',
  'FILES_SPLIT_PART_SIZE_INVALID',
  'FILES_SPLIT_PART_SIZE_TOO_SMALL',
  'FILES_SPLIT_PART_SIZE_TOO_LARGE',
  'FILES_SPLIT_TOO_MANY_PARTS',
  'FILES_JOIN_OPTION_INVALID',
];
const INVALID_INPUT_CODES = [
  'VIDEO_ENHANCE_DURATION_UNAVAILABLE',
  'VIDEO_ENHANCE_DURATION_LIMIT',
  'VIDEO_ENHANCE_RESOLUTION_LIMIT',
  'VIDEO_REMUX_INPUT_NO_VIDEO',
  'VIDEO_REMUX_PROBE_FAILED',
  'VIDEO_REMUX_STREAM_LIMIT',
  'VIDEO_REMUX_VALIDATION_ERROR',
  'VIDEO_SUBTITLE_INPUT_REQUIRED',
  'VIDEO_SUBTITLE_INPUT_TOO_LARGE',
  'VIDEO_SUBTITLE_PARSE_FAILED',
  'VIDEO_SUBTITLE_CUE_INVALID',
  'AUDIO_CLEANUP_DURATION_UNAVAILABLE',
  'AUDIO_CLEANUP_DURATION_LIMIT',
  'AUDIO_TRIM_SILENCE_DURATION_UNAVAILABLE',
  'AUDIO_TRIM_SILENCE_DURATION_LIMIT',
  'AUDIO_TRIM_SILENCE_LIMIT',
  'AUDIO_TRIM_SILENCE_NO_SPEECH',
  'AUDIO_MERGE_DURATION_UNAVAILABLE',
  'AUDIO_MERGE_DURATION_LIMIT',
  'IMAGE_COMPARE_INPUT_INVALID',
  'IMAGE_RESTORE_INPUT_INVALID',
  'IMAGE_RESTORE_INPUT_TOO_LARGE',
  'IMAGE_ERASE_INPUT_INVALID',
  'IMAGE_ERASE_INPUT_TOO_LARGE',
  'PDF_PAGE_LABELS_INVALID_INPUT',
  'FILES_SHRED_INPUT_REQUIRED',
  'FILES_SHRED_DUPLICATE_INPUT',
  'FILES_SHRED_PLAN_STALE',
  'FILES_SHRED_PLAN_MISMATCH',
  'FILES_SHRED_SOURCE_CHANGED',
  'FILES_ENCRYPT_INPUT_REQUIRED',
  'FILES_ENCRYPT_INPUT_INVALID',
  'FILES_DECRYPT_INPUT_REQUIRED',
  'FILES_DECRYPT_INPUT_INVALID',
  'FILES_SPLIT_INPUT_REQUIRED',
  'FILES_SPLIT_INPUT_SYMLINK',
  'FILES_SPLIT_INPUT_DIRECTORY',
  'FILES_SPLIT_INPUT_INVALID',
  'FILES_SPLIT_INPUT_LIMIT',
  'FILES_SPLIT_SOURCE_CHANGED',
  'FILES_JOIN_INPUT_REQUIRED',
  'FILES_JOIN_INPUT_SYMLINK',
  'FILES_JOIN_INPUT_DIRECTORY',
  'FILES_JOIN_INPUT_NOT_REGULAR',
  'FILES_JOIN_INPUT_INVALID',
  'FILES_JOIN_PART_MISSING',
  'FILES_JOIN_PARTS_NON_CONTIGUOUS',
  'FILES_JOIN_PARTS_LIMIT',
  'FILES_JOIN_MANIFEST_INVALID',
  'FILES_JOIN_MANIFEST_MISMATCH',
  'FILES_JOIN_SIZE_MISMATCH',
];
const NEW_TOOL_VERIFY_FAILED_CODES = [
  'VIDEO_ENHANCE_VERIFY_FAILED',
  'VIDEO_REMUX_VERIFY_FAILED',
  'VIDEO_SUBTITLE_VERIFY_FAILED',
  'AUDIO_CLEANUP_VERIFY_FAILED',
  'AUDIO_TRIM_SILENCE_VERIFY_FAILED',
  'AUDIO_MERGE_VERIFY_FAILED',
  'IMAGE_COMPARE_VERIFY_FAILED',
  'IMAGE_RESTORE_VERIFY_FAILED',
  'IMAGE_ERASE_VERIFY_FAILED',
  'PDF_PAGE_LABELS_VERIFY_FAILED',
  'FILES_SHRED_VERIFY_FAILED',
  'FILES_ENCRYPT_VERIFY_FAILED',
  'FILES_DECRYPT_VERIFY_FAILED',
  'FILES_SPLIT_VERIFY_FAILED',
  'FILES_JOIN_VERIFY_FAILED',
];

function globMatch(value: string, pattern: string): boolean {
  if (pattern.startsWith('*') && pattern.endsWith('*') && pattern.length > 2) {
    return value.includes(pattern.slice(1, -1));
  }
  if (pattern.startsWith('*')) {
    return value.endsWith(pattern.slice(1));
  }
  if (pattern.endsWith('*')) {
    return value.startsWith(pattern.slice(0, -1));
  }
  return value === pattern;
}

function matchesAny(value: string, patterns: string[]): boolean {
  return patterns.some((pattern) => globMatch(value, pattern));
}

function seedForCode(code: string): ToolErrorSeed | null {
  if (matchesAny(code, ['NETWORK_OFFLINE'])) {
    return OFFLINE;
  }
  if (matchesAny(code, CHECKSUM_MISMATCH_CODES)) {
    return CHECKSUM_MISMATCH;
  }
  if (matchesAny(code, SIDECAR_MISSING_CODES)) {
    return SIDECAR_MISSING;
  }
  if (matchesAny(code, SIDECAR_INVALID_CODES)) {
    return SIDECAR_INVALID;
  }
  if (matchesAny(code, INVALID_PASSWORD_CODES)) {
    return INVALID_PASSWORD;
  }
  if (matchesAny(code, INVALID_CERTIFICATE_CODES)) {
    return INVALID_CERTIFICATE;
  }
  if (matchesAny(code, ALREADY_SIGNED_CODES)) {
    return ALREADY_SIGNED;
  }
  if (matchesAny(code, TRUST_BUNDLE_INVALID_CODES)) {
    return TRUST_BUNDLE_INVALID;
  }
  if (matchesAny(code, METADATA_ENCRYPTED_CODES)) {
    return PROTECTED_INPUT;
  }
  if (matchesAny(code, METADATA_UNSUPPORTED_CODES)) {
    return FORMAT_UNSUPPORTED;
  }
  if (matchesAny(code, METADATA_VERIFY_FAILED_CODES)) {
    return UNCLASSIFIED;
  }
  if (matchesAny(code, REDACTION_TARGET_CODES)) {
    return REDACTION_INVALID_TARGET;
  }
  if (matchesAny(code, REDACTION_NO_MATCHES_CODES)) {
    return REDACTION_NO_MATCHES;
  }
  if (matchesAny(code, REDACTION_UNSUPPORTED_CODES)) {
    return REDACTION_UNSUPPORTED;
  }
  if (matchesAny(code, REDACTION_OPTIONAL_CONTENT_CODES)) {
    return REDACTION_OPTIONAL_CONTENT;
  }
  if (matchesAny(code, REDACTION_VERIFY_FAILED_CODES)) {
    return UNCLASSIFIED;
  }
  if (matchesAny(code, INVALID_OPTIONS_CODES)) {
    return INVALID_OPTIONS;
  }
  if (matchesAny(code, INVALID_INPUT_CODES)) {
    return INVALID_INPUT;
  }
  if (matchesAny(code, WRONG_PASSPHRASE_CODES)) {
    return WRONG_PASSPHRASE;
  }
  if (matchesAny(code, WRONG_IDENTITY_CODES)) {
    return WRONG_IDENTITY;
  }
  if (matchesAny(code, INVALID_IDENTITY_CODES)) {
    return INVALID_IDENTITY;
  }
  if (matchesAny(code, TAMPERED_INPUT_CODES)) {
    return TAMPERED_INPUT;
  }
  if (matchesAny(code, SHRED_CONFIRM_REQUIRED_CODES)) {
    return SHRED_CONFIRM_REQUIRED;
  }
  if (matchesAny(code, SHRED_REFUSED_CODES)) {
    return SHRED_REFUSED;
  }
  if (matchesAny(code, NEW_TOOL_VERIFY_FAILED_CODES)) {
    return UNCLASSIFIED;
  }
  if (matchesAny(code, UNCLASSIFIED_CODES)) {
    return UNCLASSIFIED;
  }
  if (matchesAny(code, ['*PROTECTED*', '*ENCRYPTED*'])) {
    return PROTECTED_INPUT;
  }
  if (matchesAny(code, OUTPUT_EXISTS_CODES)) {
    return OUTPUT_EXISTS;
  }
  if (matchesAny(code, OUTPUT_DIR_CODES)) {
    return OUTPUT_DIR_UNUSABLE;
  }
  if (matchesAny(code, INPUT_NOT_FOUND_CODES)) {
    return INPUT_NOT_FOUND;
  }
  if (matchesAny(code, ['*NO_BOOKMARKS*'])) {
    return NO_BOOKMARKS;
  }
  if (matchesAny(code, FORMAT_CODES)) {
    return FORMAT_UNSUPPORTED;
  }
  if (matchesAny(code, DEPENDENCY_CODES)) {
    return DEPENDENCY_MISSING;
  }
  if (matchesAny(code, CANCELLED_CODES)) {
    return CANCELLED;
  }
  return null;
}

function seedForMessage(message: string): ToolErrorSeed | null {
  if (/already exists|overwrite|same as (the )?input/i.test(message)) {
    return OUTPUT_EXISTS;
  }
  if (
    /output (directory|folder)|not a directory|permission denied|access denied|read-only file system|not writable|no such directory/i.test(
      message,
    )
  ) {
    return OUTPUT_DIR_UNUSABLE;
  }
  if (/no such file|not found|does not exist|missing input/i.test(message)) {
    return INPUT_NOT_FOUND;
  }
  if (
    /unsupported|invalid format|format (mismatch|not supported)|unknown format/i.test(
      message,
    )
  ) {
    return FORMAT_UNSUPPORTED;
  }
  if (/cancell?ed|aborted by user/i.test(message)) {
    return CANCELLED;
  }
  if (
    /runtime|dependenc|not installed|ffmpeg not found/i.test(
      message,
    )
  ) {
    return DEPENDENCY_MISSING;
  }
  return null;
}

/**
 * Raw OS/ffmpeg/Go messages contain paths, exec output or stack traces. Those
 * should never be the primary explanation; the Details disclosure keeps them.
 */
export function looksTechnicalMessage(message: string): boolean {
  if (!message) {
    return false;
  }
  if (/\b(exec|execve|exit status|ffmpeg|ghostscript|panic|goroutine)\b/i.test(message)) {
    return true;
  }
  if (/(^|[\s("'`])(?:\/(?:[^\s/]+\/)+|[a-zA-Z]:\\[^\s]*)/.test(message)) {
    return true;
  }
  return message.length > 220;
}

/**
 * Turns a backend JobError into plain-language copy with a recovery action.
 * Resolution order: detail_code, canonical code, then message patterns.
 */
export function describeToolError(
  error?: JobError | null,
  fallback?: string,
): ToolErrorCopy {
  const message =
    typeof error?.message === 'string' ? error.message.trim() : '';
  const codes = [error?.detail_code, error?.code].filter(
    (code): code is string =>
      typeof code === 'string' && code.trim().length > 0,
  );

  const technical = [
    ...new Set(
      [...codes, message].filter((part): part is string => !!part),
    ),
  ].join(' · ');

  for (const code of codes) {
    const seed = seedForCode(code.trim().toUpperCase());
    if (seed) {
      return { ...seed, technical: technical || undefined };
    }
  }

  if (message) {
    const seed = seedForMessage(message);
    if (seed) {
      return { ...seed, technical: technical || undefined };
    }
  }

  const fallbackText = typeof fallback === 'string' ? fallback.trim() : '';
  const description =
    message && !looksTechnicalMessage(message)
      ? message
      : fallbackText || GENERIC_DESCRIPTION;

  return {
    kind: 'generic',
    title: 'Something went wrong.',
    description,
    action: 'retry',
    technical: technical || fallbackText || undefined,
  };
}

/**
 * Swaps the plain-language title and description for translated copy.
 *
 * Generic errors keep their description: it is either a backend message or a
 * caller fallback and is treated as technical detail. Recovery actions and the
 * technical trail are locale-independent and pass through untouched.
 */
export function localizeToolError(
  translate: (key: TranslationKey) => string,
  copy: ToolErrorCopy,
): ToolErrorCopy {
  const title = translate(`toolError.${copy.kind}.title` as TranslationKey);
  const description =
    copy.kind === 'generic'
      ? copy.description
      : translate(`toolError.${copy.kind}.description` as TranslationKey);

  return { ...copy, title, description };
}
