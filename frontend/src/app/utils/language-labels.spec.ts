import { describe, expect, it } from 'vitest';

import { languageDisplayName } from './language-labels';

describe('languageDisplayName', () => {
  it('returns localized human-readable names', () => {
    expect(languageDisplayName('fr', 'en')).toBe('French');
    expect(languageDisplayName('fr', 'es')).toBe('Francés');
    expect(languageDisplayName(' EN ', 'en')).toBe('English');
    expect(languageDisplayName('yue', 'en')).toBe('Cantonese');
  });

  it('falls back to the uppercased code for unknown or empty values', () => {
    expect(languageDisplayName('xx', 'en')).toBe('XX');
    expect(languageDisplayName('', 'en')).toBe('');
  });
});
