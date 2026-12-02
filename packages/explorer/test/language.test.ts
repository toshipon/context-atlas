import { describe, expect, it } from 'vitest';
import { keepLanguage, keptLanguage } from '../client/language.ts';

/** A storage of a browser, in memory. */
function memory(): () => {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
} {
  const kept = new Map<string, string>();
  const store = {
    getItem: (key: string) => kept.get(key) ?? null,
    setItem: (key: string, value: string) => {
      kept.set(key, value);
    },
  };
  return () => store;
}

describe('the language a browser keeps', () => {
  // `/p/<id>/` opened in English after the same project was read in Japanese (the interviews of
  // 2026-11-30).
  it('is kept for each project and for every explorer file', () => {
    const store = memory();
    keepLanguage('ja', 'alpha', store);
    expect(keptLanguage('alpha', store)).toBe('ja');
    expect(keptLanguage(undefined, store)).toBe('ja');
    keepLanguage('en', 'beta', store);
    expect(keptLanguage('beta', store)).toBe('en');
    // The project read in Japanese stays in Japanese.
    expect(keptLanguage('alpha', store)).toBe('ja');
    // A project never opened follows the last choice.
    expect(keptLanguage('gamma', store)).toBe('en');
  });

  it('is nothing when the browser refuses storage', () => {
    const refused = () => {
      throw new Error('refused');
    };
    expect(keptLanguage('alpha', refused)).toBeUndefined();
    expect(() => {
      keepLanguage('ja', 'alpha', refused);
    }).not.toThrow();
  });
});
