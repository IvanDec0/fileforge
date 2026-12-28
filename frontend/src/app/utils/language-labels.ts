const displayNameCache = new Map<string, Intl.DisplayNames | null>();

function displayNames(locale: string): Intl.DisplayNames | null {
  const cached = displayNameCache.get(locale);
  if (cached !== undefined) {
    return cached;
  }

  try {
    const formatter = new Intl.DisplayNames([locale], { type: 'language' });
    displayNameCache.set(locale, formatter);
    return formatter;
  } catch {
    displayNameCache.set(locale, null);
    return null;
  }
}

/**
 * Human-readable name for an ISO/Whisper language code in the active locale.
 * Falls back to the uppercased code when the browser has no display name.
 */
export function languageDisplayName(code: string, locale: string): string {
  const normalized = code.trim().toLowerCase();
  if (!normalized) {
    return '';
  }

  const name = displayNames(locale)?.of(normalized)?.trim() ?? '';
  if (name && name.toLowerCase() !== normalized) {
    return name.charAt(0).toUpperCase() + name.slice(1);
  }

  return normalized.toUpperCase();
}
